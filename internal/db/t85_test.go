// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// t85Pause is the key of the advisory lock a test holds to keep a change of rights from committing (T-85).
const t85Pause = 85085

// pausedRights runs change, a change of rights through the API, in the background and holds it at its commit, after it
// worked out every reader it settles and still holding the lock of the rights: a deferred trigger on a change of grants or of the members of a group waits for a
// lock of the test there. It returns once the change waits, and a release that lets it commit and returns its error.
func pausedRights(t *testing.T, db *DB, ctx context.Context, owner *pgx.Conn, change func() error) func() error {
	t.Helper()
	if _, err := owner.Exec(ctx, "SELECT pg_advisory_lock($1)", t85Pause); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- change() }()
	waiting := false
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline) && !waiting; {
		select {
		case err := <-done:
			t.Fatalf("the change of rights did not wait at its commit: %v", err)
		default:
		}
		if err := db.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks l JOIN pg_database d ON d.oid = l.database
			WHERE l.locktype = 'advisory' AND NOT l.granted AND l.objid = $1 AND d.datname = current_database())`, t85Pause).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("the change of rights never reached its commit")
	}
	return func() error {
		if _, err := owner.Exec(ctx, "SELECT pg_advisory_unlock($1)", t85Pause); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			return err
		case <-time.After(30 * time.Second):
			t.Fatal("the change of rights did not commit")
			return nil
		}
	}
}

// t85Setup opens a database with the trigger that holds a change of rights at its commit, made as the owner of the
// tables, and the accounts of the tests. It returns a second instance of UnderDoc on the same database as well, which
// shares no lock of this process with the first.
func t85Setup(t *testing.T) (*DB, context.Context, *pgx.Conn, *DB) {
	t.Helper()
	url := pgtest.URL(t)
	ctx := inMain()
	db, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	for _, u := range []account.User{anna, bob, carl} {
		if err := db.SeeAccount(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	owner, err := pgx.Connect(ctx, url.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close(context.Background()) })
	for _, sql := range []string{
		`CREATE FUNCTION t85_pause() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			PERFORM pg_advisory_xact_lock(85085); RETURN NULL; END $$`,
		`CREATE CONSTRAINT TRIGGER t85_pause AFTER INSERT OR UPDATE OR DELETE ON grants DEFERRABLE INITIALLY DEFERRED
			FOR EACH ROW EXECUTE FUNCTION t85_pause()`,
		`CREATE CONSTRAINT TRIGGER t85_pause AFTER INSERT OR DELETE ON group_members DEFERRABLE INITIALLY DEFERRED
			FOR EACH ROW EXECUTE FUNCTION t85_pause()`,
	} {
		if _, err := owner.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	other, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(other.Close)
	return db, ctx, owner, other
}

// heldBack tells whether the account sees the versions of the object only from some moment on, not all of them.
func heldBack(t *testing.T, db *DB, ctx context.Context, objectID, accountID string) bool {
	t.Helper()
	h, err := db.Horizon(ctx, objectID, accountID)
	if err != nil {
		t.Fatal(err)
	}
	return !h.IsZero()
}

// unsettled tells whether a sign-in of the account is still to be settled (T-85).
func unsettled(t *testing.T, db *DB, ctx context.Context, accountID string) bool {
	t.Helper()
	var out bool
	if err := db.pool.QueryRow(ctx, "SELECT unsettled IS NOT NULL FROM accounts WHERE id = $1", accountID).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

// T-85 (G14, from T-67): a sign-in takes the lock of the rights only where it is free, so a change of rights that holds
// it and the sign-in do not see each other. An entry given at that moment to a group the sign-in names newly, or to the
// whole tenant at the first sign-in, made the account a reader that neither of them settled: it read the whole history.
// Each case here is a real change of rights through the API, held at its commit after it settled its readers, and a
// real sign-in beside it. The account is held back from then on (no old versions anywhere, as it is unsettled), and the
// next sign-in that finds the lock free settles it with the moment it was settled.
func TestASignInBesideAChangeOfRightsIsSettled(t *testing.T) {
	db, ctx, owner, _ := t85Setup(t)
	salesGroup, err := db.groupNamedForTest(ctx, "Sales")
	if err != nil {
		t.Fatal(err)
	}
	externGroup, err := db.groupNamedForTest(ctx, "Extern")
	if err != nil {
		t.Fatal(err)
	}
	person := func(remote, login string, groups ...string) account.User {
		return account.User{RemoteID: remote, Login: login, Name: login, Kind: account.KindPerson, AuthKind: account.AuthSession, Groups: groups}
	}
	bind := func(u account.User) Account {
		t.Helper()
		done := make(chan struct{})
		var a Account
		var err error
		go func() { a, err = db.BindGate(ctx, u); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("the sign-in of %s waited for the lock of the rights", u.Login)
		}
		if err != nil {
			t.Fatalf("the sign-in of %s: %v", u.Login, err)
		}
		return a
	}
	for _, c := range []struct {
		name string
		// before signs the account in before the change, if it exists before; nil for a first sign-in.
		before *account.User
		// prepare sets what holds on the space before the change.
		prepare func(space string)
		// change is the change of rights beside the sign-in.
		change func(space string) error
		signIn account.User
	}{
		{
			name:    "a group the sign-in names newly",
			before:  &account.User{RemoteID: "8501", Login: "lena", Kind: account.KindPerson, AuthKind: account.AuthSession},
			prepare: func(string) {},
			change: func(space string) error {
				return db.SetEntries(ctx, space, admin, ToGroup, salesGroup, entries(ActRead, Allow), true)
			},
			signIn: person("8501", "lena", "Sales"),
		},
		{
			name:    "the first sign-in of a new account",
			prepare: func(string) {},
			change:  func(space string) error { return db.SetGrant(ctx, space, admin, ToTenant, "", RoleRead) },
			signIn:  person("8502", "mia"),
		},
		{
			name:   "a group that denied it, no longer named",
			before: &account.User{RemoteID: "8503", Login: "noa", Kind: account.KindPerson, AuthKind: account.AuthSession, Groups: []string{"Extern"}},
			prepare: func(space string) {
				if err := db.SetEntries(ctx, space, admin, ToGroup, externGroup, entries(ActRead, Deny), true); err != nil {
					t.Fatal(err)
				}
			},
			change: func(space string) error { return db.SetGrant(ctx, space, admin, ToTenant, "", RoleRead) },
			signIn: person("8503", "noa"),
		},
		{
			name:    "a service account turned into a person",
			before:  &account.User{RemoteID: "8504", Login: "ole", Kind: account.KindService, AuthKind: account.AuthSession},
			prepare: func(string) {},
			change:  func(space string) error { return db.SetGrant(ctx, space, admin, ToTenant, "", RoleRead) },
			signIn:  person("8504", "ole"),
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			space, err := db.CreateCollection(ctx, anna, "Space "+c.signIn.Login, "")
			if err != nil {
				t.Fatal(err)
			}
			// A page the account read for long, from a moment of its own, keeps that moment through all of it.
			old, err := db.CreateCollection(ctx, anna, "Old "+c.signIn.Login, "")
			if err != nil {
				t.Fatal(err)
			}
			var oldSince *time.Time
			if c.before != nil {
				a := bind(*c.before)
				if err := db.SetEntries(ctx, old.ID, admin, ToPerson, a.ID, entries(ActRead, Allow), true); err != nil {
					t.Fatal(err)
				}
				_, oldSince = sinceOf(t, db, ctx, old.ID, a.ID)
				if oldSince == nil {
					t.Fatal("the entry for the person wrote no moment")
				}
			}
			c.prepare(space.ID)
			release := pausedRights(t, db, ctx, owner, func() error { return c.change(space.ID) })
			a := bind(c.signIn)
			if err := release(); err != nil {
				t.Fatal(err)
			}
			if !may(t, db, ctx, space.ID, a.ID, ActRead) {
				t.Fatal("the account does not read the space after both")
			}
			if !heldBack(t, db, ctx, space.ID, a.ID) {
				t.Error("the account read the whole history of the space: neither the sign-in nor the change of rights settled it")
			}
			if !unsettled(t, db, ctx, a.ID) {
				t.Error("the sign-in that found the lock of the rights taken left no mark to settle it")
			}
			if c.before != nil && !heldBack(t, db, ctx, old.ID, a.ID) {
				t.Error("an unsettled account read old versions of what it read before")
			}
			// The next sign-in finds the lock free and settles, a request of an agent as well as a session.
			again := c.signIn
			again.AuthKind = account.AuthAPIKey
			a = bind(again)
			if unsettled(t, db, ctx, a.ID) {
				t.Fatal("the next sign-in with the lock free left the account unsettled")
			}
			if !began(t, db, ctx, space.ID, a.ID) {
				t.Error("settled, the account reads the space with the whole history")
			}
			if c.before != nil {
				if _, since := sinceOf(t, db, ctx, old.ID, a.ID); !sameSince(since, oldSince) {
					t.Errorf("what it read before moved from %v to %v", oldSince, since)
				}
			}
		})
	}
}

// T-85: while a sign-in of an account is unsettled, the account sees the versions of nothing from before now, and so
// does whoever took one of its links (it lends what its maker reads). Owners and managers see them all, as ever; nobody
// else is held, in this tenant or another. A second sign-in while the lock is still taken keeps the state of the first,
// and the hourly job settles an account that does not come back, which frees the takers of its links too.
func TestAnUnsettledAccountIsHeldBack(t *testing.T) {
	db, ctx := setup(t)
	if _, err := db.groupNamedForTest(ctx, "Sales"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	lenaUser := account.User{RemoteID: "8511", Login: "lena", Name: "Lena", Kind: account.KindPerson, AuthKind: account.AuthSession}
	lena, err := db.BindGate(ctx, lenaUser)
	if err != nil {
		t.Fatal(err)
	}
	open, _ := db.CreateCollection(ctx, anna, "Open", "")
	if err := db.SetGrant(ctx, open.ID, admin, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	forgetReads(t, db, ctx)
	own, _ := db.CreateCollection(ctx, account.User{ID: lena.ID}, "Lena's", "")
	link, _, err := db.CreateLink(ctx, own.ID, Actor{ID: lena.ID}, NewLink{Mode: LinkEdit})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UseLink(ctx, link.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	_, bobSince := sinceOf(t, db, ctx, own.ID, bob.ID)
	if bobSince == nil {
		t.Fatal("taking the link wrote no moment")
	}
	// The same account ID in another tenant, reading there with the whole history.
	if err := db.SeeAccount(acme, account.User{ID: lena.ID, Login: "lena", Name: "Lena"}); err != nil {
		t.Fatal(err)
	}
	other := account.User{ID: "u-acme", Login: "x", Name: "X"}
	if err := db.SeeAccount(acme, other); err != nil {
		t.Fatal(err)
	}
	elsewhere, err := db.CreateCollection(acme, other, "Elsewhere", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(acme, elsewhere.ID, Actor{ID: "u-acme", Admin: true}, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(acme, "DELETE FROM read_since"); err != nil {
		t.Fatal(err)
	}
	// A change of rights holds the lock; Lena signs in twice beside it.
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op once rolled back
	if err := lockRights(ctx, tx); err != nil {
		t.Fatal(err)
	}
	for _, groups := range [][]string{{"Sales"}, {"Sales", "Extern"}} {
		u := lenaUser
		u.Groups = groups
		if _, err := db.BindGate(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	var kept []string
	if err := db.pool.QueryRow(ctx, "SELECT unsettled_groups FROM accounts WHERE id = $1", lena.ID).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if len(kept) != 0 {
		t.Errorf("the second sign-in replaced the state of the first: %v", kept)
	}
	if a, err := db.AccountByID(ctx, lena.ID); err != nil || !a.Unsettled {
		t.Errorf("the account does not say it is unsettled: %+v %v", a, err)
	}
	for _, c := range []struct {
		name, object, account string
		ctx                   context.Context
		held                  bool
	}{
		{"Lena on what everyone reads", open.ID, lena.ID, ctx, true},
		{"Lena on what she owns", own.ID, lena.ID, ctx, false},
		{"who took a link of hers, on its object", own.ID, bob.ID, ctx, true},
		{"who took a link of hers, elsewhere", open.ID, bob.ID, ctx, true},
		{"someone else", open.ID, carl.ID, ctx, false},
		{"the owner", open.ID, anna.ID, ctx, false},
		{"the same ID in another tenant", elsewhere.ID, lena.ID, acme, false},
	} {
		if got := heldBack(t, db, c.ctx, c.object, c.account); got != c.held {
			t.Errorf("%s: held back %v, want %v", c.name, got, c.held)
		}
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	// The hourly job settles her, without another sign-in.
	jobCtx, stop := context.WithCancel(ctx)
	defer stop()
	ran := make(chan struct{})
	go func() {
		db.KeepTrash(jobCtx, time.Hour, nil, func(err error) { t.Errorf("the hourly job: %v", err) })
		close(ran)
	}()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline) && unsettled(t, db, ctx, lena.ID); {
		time.Sleep(50 * time.Millisecond)
	}
	stop()
	<-ran
	if unsettled(t, db, ctx, lena.ID) {
		t.Fatal("the hourly job left the account unsettled")
	}
	if heldBack(t, db, ctx, open.ID, lena.ID) {
		t.Error("settled, Lena is still held back on what she read before with the whole history")
	}
	if _, since := sinceOf(t, db, ctx, own.ID, bob.ID); !sameSince(since, bobSince) {
		t.Errorf("who took her link reads from %v, want %v", since, bobSince)
	}
}
