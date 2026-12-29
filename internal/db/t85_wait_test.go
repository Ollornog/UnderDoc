// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// A sign-in never waits for a change of rights (T-48), also not for one that makes its account a reader (review of
// T-85): signInReads read the account FOR UPDATE, which conflicts with the FOR KEY SHARE every insert of a row naming
// the account takes (read_since, group_members, blocks, ...), so the sign-in of a reader of a large change waited for
// the whole change, holding a connection of the pool. Here: an entry for the whole tenant, held at its commit after it
// wrote the account's row of read_since, and a sign-in of the same account (no new groups) beside it.
func TestASignInDoesNotWaitForAChangeOfRightsThatMakesItAReader(t *testing.T) {
	db, ctx, owner, _ := t85Setup(t)
	u := account.User{RemoteID: "8591", Login: "rita", Name: "Rita", Kind: account.KindPerson, AuthKind: account.AuthSession}
	a, err := db.BindGate(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	space, err := db.CreateCollection(ctx, anna, "Space rita", "")
	if err != nil {
		t.Fatal(err)
	}
	release := pausedRights(t, db, ctx, owner, func() error { return db.SetGrant(ctx, space.ID, admin, ToTenant, "", RoleRead) })
	defer func() {
		if err := release(); err != nil {
			t.Error(err)
		}
	}()
	// pausedRights holds the change at its commit, after it wrote her row of read_since (FOR KEY SHARE on her account).
	done := make(chan error, 1)
	go func() { _, err := db.BindGate(ctx, u); done <- err }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("the sign-in of %s waited for the change of rights that reads her (FOR UPDATE on accounts)", a.Login)
	}
}

// Nor does a sign-in that names a new group (review of T-85, second case): where the lock of the rights was taken,
// signInReads settled what it saw and wrote read_since. A change of rights that made the same account a reader of the
// same object wrote that row uncommitted, so the insert of the sign-in waited at its primary key until the change
// committed, whatever lock the row of the account takes. It only marks the account now (TestASignInBesideAChangeOfRightsIsSettled
// holds that the next sign-in settles it right). Sales allows the space already; an entry for the whole tenant is held
// at its commit; the account signs in naming Sales newly.
func TestASignInWithANewGroupDoesNotWaitForAChangeOfRights(t *testing.T) {
	db, ctx, owner, _ := t85Setup(t)
	sales, err := db.groupNamedForTest(ctx, "Sales")
	if err != nil {
		t.Fatal(err)
	}
	u := account.User{RemoteID: "8592", Login: "sven", Name: "Sven", Kind: account.KindPerson, AuthKind: account.AuthSession}
	if _, err := db.BindGate(ctx, u); err != nil {
		t.Fatal(err)
	}
	space, err := db.CreateCollection(ctx, anna, "Space sven", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, space.ID, admin, ToGroup, sales, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	release := pausedRights(t, db, ctx, owner, func() error { return db.SetGrant(ctx, space.ID, admin, ToTenant, "", RoleRead) })
	defer func() {
		if err := release(); err != nil {
			t.Error(err)
		}
	}()
	u.Groups = []string{"Sales"}
	done := make(chan error, 1)
	go func() { _, err := db.BindGate(ctx, u); done <- err }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the sign-in naming a new group waited for the change of rights (insert into read_since)")
	}
}

// Two sign-ins of one account go one after the other (review of T-85): signInReads reads the row of the account FOR NO
// KEY UPDATE, so the second reads what the first committed. Here the account is marked; a first sign-in with the lock
// free settles it and is held at its commit; a second, the same, comes beside it. Read before the first commits, the
// second would still see the mark, find the lock taken by the first and mark the account again once the first took the
// mark away: unsettled, with nothing beside it.
func TestTwoSignInsOfOneAccountGoOneAfterTheOther(t *testing.T) {
	db, ctx, owner, _ := t85Setup(t)
	sales, err := db.groupNamedForTest(ctx, "Sales")
	if err != nil {
		t.Fatal(err)
	}
	u := account.User{RemoteID: "8594", Login: "uma", Name: "Uma", Kind: account.KindPerson, AuthKind: account.AuthSession}
	a, err := db.BindGate(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	space, err := db.CreateCollection(ctx, anna, "Space uma", "")
	if err != nil {
		t.Fatal(err)
	}
	release := pausedRights(t, db, ctx, owner, func() error {
		return db.SetEntries(ctx, space.ID, admin, ToGroup, sales, entries(ActRead, Allow), true)
	})
	u.Groups = []string{"Sales"}
	if _, err := db.BindGate(ctx, u); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if !unsettled(t, db, ctx, a.ID) {
		t.Fatal("the sign-in beside the change left no mark")
	}
	// From here a change of the row of an account waits at its commit while the test holds its lock.
	if _, err := owner.Exec(ctx, `CREATE CONSTRAINT TRIGGER t85_pause AFTER UPDATE ON accounts DEFERRABLE INITIALLY DEFERRED
		FOR EACH ROW EXECUTE FUNCTION t85_pause()`); err != nil {
		t.Fatal(err)
	}
	first := pausedRights(t, db, ctx, owner, func() error { _, err := db.BindGate(ctx, u); return err })
	done := make(chan error, 1)
	go func() { _, err := db.BindGate(ctx, u); done <- err }()
	// The second waits for the row of the first, at its reading or, read before, at its change.
	waiting := false
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline) && !waiting; {
		// A lock of a transaction names no database: the waiting session does.
		if err := db.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks l JOIN pg_stat_activity s ON s.pid = l.pid
			WHERE l.locktype IN ('transactionid', 'tuple') AND NOT l.granted AND s.datname = current_database())`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("the second sign-in did not wait for the first")
	}
	if err := first(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the second sign-in did not end")
	}
	if unsettled(t, db, ctx, a.ID) {
		t.Error("two sign-ins of uma, one after the other, left her unsettled: the second read the row before the first committed")
	}
	if !began(t, db, ctx, space.ID, a.ID) {
		t.Error("settled, uma reads the space with the whole history")
	}
}

// A service account turned into a person beside a change of rights keeps its groups in the mark (review of T-85): the
// settling goes from them. Kept as none, the account seemed to read before what a group of it denied, and a folder it
// begins to read only when it leaves that group kept the moment of the space above instead of the moment of settling.
func TestAServiceAccountTurnedIntoAPersonKeepsItsGroupsInTheMark(t *testing.T) {
	db, ctx, owner, _ := t85Setup(t)
	extern, err := db.groupNamedForTest(ctx, "Extern")
	if err != nil {
		t.Fatal(err)
	}
	u := account.User{RemoteID: "8595", Login: "vic", Name: "Vic", Kind: account.KindService, AuthKind: account.AuthSession, Groups: []string{"Extern"}}
	a, err := db.BindGate(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	space, err := db.CreateCollection(ctx, anna, "Space vic", "")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := db.CreateFolder(ctx, anna, "Folder vic", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, folder.ID, admin, ToGroup, extern, entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, space.ID, admin, ToPerson, a.ID, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	_, spaceSince := sinceOf(t, db, ctx, space.ID, a.ID)
	if spaceSince == nil || may(t, db, ctx, folder.ID, a.ID, ActRead) {
		t.Fatalf("vic reads the space from %v, and the folder Extern denies: %v", spaceSince, may(t, db, ctx, folder.ID, a.ID, ActRead))
	}
	elsewhere, err := db.CreateCollection(ctx, anna, "Elsewhere vic", "")
	if err != nil {
		t.Fatal(err)
	}
	release := pausedRights(t, db, ctx, owner, func() error { return db.SetGrant(ctx, elsewhere.ID, admin, ToTenant, "", RoleRead) })
	if err := db.SetServiceAccounts(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if !unsettled(t, db, ctx, a.ID) {
		t.Fatal("turned into a person beside the change, vic was not marked")
	}
	// The next sign-in, as a person who left Extern, finds the lock free and settles.
	settling := clock(t, db, ctx)
	u.Kind, u.Groups = account.KindPerson, nil
	if _, err := db.BindGate(ctx, u); err != nil {
		t.Fatal(err)
	}
	if unsettled(t, db, ctx, a.ID) || !may(t, db, ctx, folder.ID, a.ID, ActRead) {
		t.Fatal("settled, vic does not read the folder")
	}
	if _, since := sinceOf(t, db, ctx, folder.ID, a.ID); since == nil || since.Before(settling) {
		t.Errorf("vic reads the folder Extern denied her from %v, want from the settling at %v (the space from %v)", since, settling, spaceSince)
	}
}

// The hourly job settles every marked account of every tenant though one of them fails (review of T-85): each account
// in a transaction of its own, each tenant and each job of it on its own; what fails is told and tried again next time.
// Here the settling of bob fails; carl after him in the same tenant, and an account of another tenant, are settled.
func TestTheHourlyJobSettlesTheOthersWhenOneFails(t *testing.T) {
	db, ctx, owner, _ := t85Setup(t)
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	other := account.User{ID: "u-acme", Login: "x", Name: "X"}
	if err := db.SeeAccount(acme, other); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`UPDATE accounts SET unsettled = now() WHERE id IN ('u-bob', 'u-carl', 'u-acme')`,
		`CREATE FUNCTION t85_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'bob fails'; END $$`,
		`CREATE TRIGGER t85_fail BEFORE UPDATE ON accounts FOR EACH ROW
			WHEN (OLD.id = 'u-bob' AND OLD.unsettled IS NOT NULL AND NEW.unsettled IS NULL) EXECUTE FUNCTION t85_fail()`,
		// The log of the tenant fails to expire as well: the settling runs all the same. A change of versions, which
		// expires by its own time (the class audit counts from when it joined its chain, M12).
		`INSERT INTO audit_log (tenant, actor, action, at) VALUES ('main', 'u-bob', 'change', now() - interval '20 years')`,
		`CREATE FUNCTION t85_log_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'the log fails'; END $$`,
		`CREATE TRIGGER t85_log_fail BEFORE DELETE ON audit_log FOR EACH ROW EXECUTE FUNCTION t85_log_fail()`,
	} {
		if _, err := owner.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	marked := func(ctx context.Context, id string) bool {
		t.Helper()
		var out bool
		if err := db.pool.QueryRow(ctx, "SELECT unsettled IS NOT NULL FROM accounts WHERE id = $1", id).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	jobCtx, stop := context.WithCancel(ctx)
	defer stop()
	told := make(chan error, 10)
	ran := make(chan struct{})
	go func() {
		db.KeepTrash(jobCtx, time.Hour, nil, func(err error) { told <- err })
		close(ran)
	}()
	var got error
	select {
	case got = <-told:
	case <-time.After(20 * time.Second):
		t.Fatal("the failing settling of bob was not told")
	}
	stop()
	<-ran
	if !strings.Contains(got.Error(), "bob fails") || !strings.Contains(got.Error(), "the log fails") {
		t.Errorf("told: %v", got)
	}
	if !marked(ctx, "u-bob") {
		t.Error("bob, whose settling failed, lost his mark")
	}
	if marked(ctx, "u-carl") {
		t.Error("carl, after bob in the same tenant, was not settled")
	}
	if marked(acme, "u-acme") {
		t.Error("the account of the other tenant was not settled")
	}
}
