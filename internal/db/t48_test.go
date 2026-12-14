// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
)

// groupNamedForTest takes a group of the sign-in over by its name, as a sign-in does, and returns it.
func (db *DB) groupNamedForTest(ctx context.Context, name string) (string, error) {
	var id string
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if err := syncGroups(ctx, tx, []string{name}); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT id FROM groups WHERE source = 'synced' AND name = $1", name).Scan(&id)
	})
	return id, err
}

// horizonOf returns the horizon kept on an object itself, nil for none.
func horizonOf(t *testing.T, db *DB, ctx context.Context, id string) *time.Time {
	t.Helper()
	var h *time.Time
	if err := db.pool.QueryRow(ctx, "SELECT horizon FROM objects WHERE id = $1", id).Scan(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

// clearHorizon takes the horizon of an object away, as if nothing ever widened it.
func clearHorizon(t *testing.T, db *DB, ctx context.Context, id string) {
	t.Helper()
	if _, err := db.pool.Exec(ctx, "UPDATE objects SET horizon = NULL, widened = NULL WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
}

// T-48: a person joining a group reads what the group reads from now on, so the join moves the horizon of every object
// with an entry that allows reading to the group (or to a group it is inside, for its subgroups). The old versions stay
// with the owner and the managers unless one of them gives them along.
func TestJoiningAGroupMovesTheHorizon(t *testing.T) {
	db, ctx := setup(t)
	team, err := db.CreateGroup(ctx, admin, "Team", "", "")
	if err != nil {
		t.Fatal(err)
	}
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	page, _ := db.CreatePage(ctx, anna, "Offer", space.ID)
	b, _ := db.AddBlock(ctx, page.ID, anna.ID, "", "Our lowest price is 7000.")
	if _, err := db.EditBlock(ctx, page.ID, b.ID, anna.ID, "Price on request."); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, space.ID, admin, ToGroup, team.ID, entries(ActRead, Allow, ActWrite, Allow), true); err != nil {
		t.Fatal(err)
	}
	clearHorizon(t, db, ctx, space.ID)
	versions := func(who string) int {
		t.Helper()
		v, err := db.Versions(ctx, page.ID, who, 50)
		if err != nil {
			t.Fatalf("versions of %s: %v", who, err)
		}
		return len(v)
	}
	// carl joins: the price taken out stays with anna.
	if err := db.SetMember(ctx, admin, team.ID, carl.ID, true); err != nil {
		t.Fatal(err)
	}
	if horizonOf(t, db, ctx, space.ID) == nil {
		t.Fatal("joining a group that reads the space moves no horizon")
	}
	if n := versions(carl.ID); n != 0 {
		t.Errorf("carl, who joined after the price was taken out, reads %d old versions", n)
	}
	if n := versions(anna.ID); n != 2 {
		t.Errorf("the owner reads %d versions, want 2", n)
	}
	// Joining again changes nothing.
	clearHorizon(t, db, ctx, space.ID)
	if err := db.SetMember(ctx, admin, team.ID, carl.ID, true); err != nil {
		t.Fatal(err)
	}
	if horizonOf(t, db, ctx, space.ID) != nil {
		t.Error("a person already in the group moved the horizon again")
	}
	// The owner gives the history along: dora reads it all.
	if err := db.SetMember(WithHistory(ctx, anna.ID), admin, team.ID, dora.ID, true); err != nil {
		t.Fatal(err)
	}
	if horizonOf(t, db, ctx, space.ID) != nil || versions(dora.ID) != 2 {
		t.Errorf("with the history given along by the owner dora reads %d versions", versions(dora.ID))
	}
	// A group admin who does not manage the space cannot give it along: the wish is ignored.
	if err := db.SetGroupAdmin(ctx, admin, team.ID, bob.ID, true); err != nil {
		t.Fatal(err)
	}
	eve := "t48-eve"
	if _, err := db.pool.Exec(ctx, "INSERT INTO accounts (id, login, name) VALUES ($1, $1, $1)", eve); err != nil {
		t.Fatal(err)
	}
	// The space was widened before, at a time before the versions: they are every reader's, as long as nobody moves it.
	if _, err := db.pool.Exec(ctx, "UPDATE objects SET horizon = now() - interval '1 day' WHERE id = $1", space.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMember(WithHistory(ctx, bob.ID), Actor{ID: bob.ID}, team.ID, eve, true); err != nil {
		t.Fatal(err)
	}
	if horizonOf(t, db, ctx, space.ID) == nil || versions(eve) != 0 {
		t.Errorf("a group admin who does not manage the space gave the history along: eve reads %d versions", versions(eve))
	}
}

// T-48: which entries a join widens. A person in a group gets the group's own entries and those of the groups it is
// inside that hold for subgroups; a group put inside another only entries that hold for subgroups; a group back from the
// archive its own again. A deny or an entry of another action opens nothing.
func TestWhatAJoinWidens(t *testing.T) {
	db, ctx := setup(t)
	group := func(name string) Group {
		t.Helper()
		g, err := db.CreateGroup(ctx, admin, name, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	outer, team, inner, archived := group("Outer"), group("Team"), group("Inner"), group("Archived")
	if err := db.SetSubgroup(ctx, admin, outer.ID, team.ID, true); err != nil {
		t.Fatal(err)
	}
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	object := map[string]string{}
	for name, entry := range map[string]func(id string) error{
		"team reads": func(id string) error {
			return db.SetEntries(ctx, id, admin, ToGroup, team.ID, entries(ActRead, Allow), true)
		},
		"team reads, no subgroups": func(id string) error {
			return db.SetEntries(ctx, id, admin, ToGroup, team.ID, entries(ActRead, Allow), false)
		},
		"outer reads": func(id string) error {
			return db.SetEntries(ctx, id, admin, ToGroup, outer.ID, entries(ActRead, Allow), true)
		},
		"outer reads, no subgroups": func(id string) error {
			return db.SetEntries(ctx, id, admin, ToGroup, outer.ID, entries(ActRead, Allow), false)
		},
		"team denied": func(id string) error {
			return db.SetEntries(ctx, id, admin, ToGroup, team.ID, entries(ActRead, Deny), true)
		},
		"team writes only": func(id string) error {
			return db.SetEntries(ctx, id, admin, ToGroup, team.ID, entries(ActWrite, Allow), true)
		},
		"archived reads": func(id string) error {
			return db.SetEntries(ctx, id, admin, ToGroup, archived.ID, entries(ActRead, Allow), false)
		},
		"inner reads": func(id string) error {
			return db.SetEntries(ctx, id, admin, ToGroup, inner.ID, entries(ActRead, Allow), true)
		},
		"someone else's group reads": func(id string) error {
			return db.SetEntries(ctx, id, admin, ToGroup, group("Other").ID, entries(ActRead, Allow), true)
		},
	} {
		p, err := db.CreatePage(ctx, anna, name, space.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := entry(p.ID); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		object[name] = p.ID
	}
	if err := db.ArchiveGroup(ctx, admin, archived.ID); err != nil {
		t.Fatal(err)
	}
	check := func(step string, widened ...string) {
		t.Helper()
		for name, id := range object {
			want := false
			for _, w := range widened {
				want = want || w == name
			}
			if got := horizonOf(t, db, ctx, id) != nil; got != want {
				t.Errorf("%s: horizon on %q %v, want %v", step, name, got, want)
			}
			clearHorizon(t, db, ctx, id)
		}
	}
	// Giving the entries moved horizons of its own (T-40); only the joins count here.
	for _, id := range object {
		clearHorizon(t, db, ctx, id)
	}
	if err := db.SetMember(ctx, admin, team.ID, carl.ID, true); err != nil {
		t.Fatal(err)
	}
	check("carl joins Team", "team reads", "team reads, no subgroups", "outer reads")
	if err := db.SetSubgroup(ctx, admin, team.ID, inner.ID, true); err != nil {
		t.Fatal(err)
	}
	check("Inner is put inside Team", "team reads", "outer reads")
	if err := db.InviteMember(ctx, admin, inner.ID, dora.ID); err != nil {
		t.Fatal(err)
	}
	check("dora is invited into Inner", "inner reads", "team reads", "outer reads")
	if err := db.RestoreGroup(ctx, admin, archived.ID); err != nil {
		t.Fatal(err)
	}
	check("Archived comes back", "archived reads")
	if err := db.SetMember(ctx, admin, team.ID, carl.ID, false); err != nil {
		t.Fatal(err)
	}
	check("carl leaves Team: Team no longer denies him (M7)", "team denied")
}

// T-48 with parallel transactions: a join waits for a change of rights that runs at the same moment and widens the
// entries that hold when it is made, also one given meanwhile; joins of several groups over the same objects at once
// neither deadlock nor lose a horizon.
func TestJoinsBesideChangesOfRights(t *testing.T) {
	db, ctx := setup(t)
	team, err := db.CreateGroup(ctx, admin, "Team", "", "")
	if err != nil {
		t.Fatal(err)
	}
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	// A change of rights holds the lock and gives Team reading on the space, without its own widening.
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op once committed
	if err := lockRights(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'group', $2, 'read', 'allow')", space.ID, team.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- db.SetMember(ctx, admin, team.ID, carl.ID, true) }()
	waiting := false
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline) && !waiting; {
		select {
		case err := <-done:
			t.Fatalf("the join did not wait for the change of rights running beside it: %v", err)
		default:
		}
		if err := db.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks l JOIN pg_database d ON d.oid = l.database
			WHERE l.locktype = 'advisory' AND NOT l.granted AND d.datname = current_database())`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("the join never waited for the lock of the rights")
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if horizonOf(t, db, ctx, space.ID) == nil {
		t.Error("the join missed the entry given while it waited")
	}
	// Joins of two groups that read the same objects, at once.
	other, err := db.CreateGroup(ctx, admin, "Other", "", "")
	if err != nil {
		t.Fatal(err)
	}
	var pages []string
	for i := range 10 {
		p, _ := db.CreatePage(ctx, anna, fmt.Sprintf("Page %d", i), space.ID)
		for _, g := range []string{team.ID, other.ID} {
			if err := db.SetEntries(ctx, p.ID, admin, ToGroup, g, entries(ActRead, Allow), true); err != nil {
				t.Fatal(err)
			}
		}
		pages = append(pages, p.ID)
	}
	var people []string
	for i := range 8 {
		id := fmt.Sprintf("t48-%d", i)
		if _, err := db.pool.Exec(ctx, "INSERT INTO accounts (id, login, name) VALUES ($1, $1, $1)", id); err != nil {
			t.Fatal(err)
		}
		people = append(people, id)
	}
	for _, p := range pages {
		clearHorizon(t, db, ctx, p)
	}
	var wg sync.WaitGroup
	errs := make(chan error, len(people))
	for i, person := range people {
		wg.Add(1)
		go func() {
			defer wg.Done()
			g := team.ID
			if i%2 == 1 {
				g = other.ID
			}
			errs <- db.SetMember(ctx, admin, g, person, true)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("a join beside others: %v", err)
		}
	}
	for _, p := range pages {
		if horizonOf(t, db, ctx, p) == nil {
			t.Errorf("page %s lost its horizon among the joins", p)
		}
	}
}

// Review of T-48 by the team server, M7: leaving a group that denies reading is a widening too. A person taken out of a
// group whose deny kept them from a space everyone else reads reads it from now on, and so does whoever is in a group
// taken out of such a group; their old versions stay held back. Leaving a group that only allows widens nothing.
func TestLeavingAGroupThatDeniesMovesTheHorizon(t *testing.T) {
	db, ctx := setup(t)
	group := func(name string) Group {
		t.Helper()
		g, err := db.CreateGroup(ctx, admin, name, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	extern, outer, inner, readers := group("Extern"), group("Outer"), group("Inner"), group("Readers")
	space := func(title string, deny Group) string {
		t.Helper()
		s, _ := db.CreateCollection(ctx, anna, title, "")
		if err := db.SetGrant(ctx, s.ID, admin, ToTenant, "", RoleRead); err != nil {
			t.Fatal(err)
		}
		if err := db.SetEntries(ctx, s.ID, admin, ToGroup, deny.ID, entries(ActRead, Deny), true); err != nil {
			t.Fatal(err)
		}
		return s.ID
	}
	denied, deniedAbove := space("Denied", extern), space("Denied above", outer)
	allowed, _ := db.CreateCollection(ctx, anna, "Allowed", "")
	if err := db.SetEntries(ctx, allowed.ID, admin, ToGroup, readers.ID, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	for _, step := range []error{
		db.SetMember(ctx, admin, extern.ID, carl.ID, true),
		db.SetMember(ctx, admin, inner.ID, dora.ID, true),
		db.SetSubgroup(ctx, admin, outer.ID, inner.ID, true),
		db.SetMember(ctx, admin, readers.ID, bob.ID, true),
	} {
		if step != nil {
			t.Fatal(step)
		}
	}
	for _, id := range []string{denied, deniedAbove, allowed.ID} {
		clearHorizon(t, db, ctx, id)
	}
	if err := db.SetMember(ctx, admin, extern.ID, carl.ID, false); err != nil {
		t.Fatal(err)
	}
	if horizonOf(t, db, ctx, denied) == nil {
		t.Error("carl, out of the group that denied him the space, reads its old versions")
	}
	if horizonOf(t, db, ctx, deniedAbove) != nil {
		t.Error("carl leaving Extern moved the horizon of a space Outer denies")
	}
	if err := db.SetSubgroup(ctx, admin, outer.ID, inner.ID, false); err != nil {
		t.Fatal(err)
	}
	if horizonOf(t, db, ctx, deniedAbove) == nil {
		t.Error("Inner taken out of Outer, which denied its persons the space: no horizon")
	}
	if err := db.SetMember(ctx, admin, readers.ID, bob.ID, false); err != nil {
		t.Fatal(err)
	}
	if horizonOf(t, db, ctx, allowed.ID) != nil {
		t.Error("leaving a group that only allows moved the horizon")
	}
	// Taking out who is not in it changes nothing.
	clearHorizon(t, db, ctx, denied)
	if err := db.SetMember(ctx, admin, extern.ID, carl.ID, false); err != nil {
		t.Fatal(err)
	}
	if horizonOf(t, db, ctx, denied) != nil {
		t.Error("taking out a person not in the group moved the horizon")
	}
}

// Review of T-48 by the team server: with single sign-on a group the sign-in names is the most common way to more
// readers, also at the first sign-in of a new account. A group named newly widens what it allows reading, one no longer
// named what it denied; a service account, for which such an allow does not hold, widens nothing by joining. A sign-in
// that names the same groups as before moves nothing.
func TestGroupsOfTheSignInMoveTheHorizon(t *testing.T) {
	db, ctx := setup(t)
	readers, err := db.groupNamedForTest(ctx, "Sales")
	if err != nil {
		t.Fatal(err)
	}
	blocked, err := db.groupNamedForTest(ctx, "Extern")
	if err != nil {
		t.Fatal(err)
	}
	sales, _ := db.CreateCollection(ctx, anna, "Sales", "")
	if err := db.SetEntries(ctx, sales.ID, admin, ToGroup, readers, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	open, _ := db.CreateCollection(ctx, anna, "Open", "")
	if err := db.SetGrant(ctx, open.ID, admin, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, open.ID, admin, ToGroup, blocked, entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	reset := func() {
		clearHorizon(t, db, ctx, sales.ID)
		clearHorizon(t, db, ctx, open.ID)
	}
	moved := func() (bool, bool) {
		return horizonOf(t, db, ctx, sales.ID) != nil, horizonOf(t, db, ctx, open.ID) != nil
	}
	lena := account.User{RemoteID: "4801", Login: "lena", Name: "Lena", Kind: account.KindPerson, AuthKind: account.AuthSession}
	for _, step := range []struct {
		name         string
		groups       []string
		auth         string
		sales, opens bool
	}{
		{"first sign-in, in Sales and Extern", []string{"Sales", "Extern"}, account.AuthSession, true, false},
		{"an API key without groups changes none", nil, account.AuthAPIKey, false, false},
		{"the same groups again", []string{"Extern", "Sales"}, account.AuthSession, false, false},
		{"out of Extern", []string{"Sales"}, account.AuthSession, false, true},
		{"out of Sales, which only allowed", nil, account.AuthSession, false, false},
		{"into Sales again", []string{"Sales"}, account.AuthSession, true, false},
	} {
		reset()
		lena.Groups, lena.AuthKind = step.groups, step.auth
		if _, err := db.BindGate(ctx, lena); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if s, o := moved(); s != step.sales || o != step.opens {
			t.Errorf("%s: horizon on Sales %v, on Open %v; want %v, %v", step.name, s, o, step.sales, step.opens)
		}
	}
	// A service account joining Sales: an allow through a group of the sign-in does not hold for it.
	reset()
	if _, err := db.BindGate(ctx, account.User{RemoteID: "4802", Login: "bot", Name: "Bot", Kind: account.KindService,
		AuthKind: account.AuthSession, Groups: []string{"Sales"}}); err != nil {
		t.Fatal(err)
	}
	if s, _ := moved(); s {
		t.Error("a service account joining a group of the sign-in moved the horizon")
	}
	// The older way in (SeeAccount) widens the same, at the first sign-in too.
	reset()
	if err := db.SeeAccount(ctx, account.User{ID: "4803", Login: "mia", Name: "Mia", Groups: []string{"Sales"}}); err != nil {
		t.Fatal(err)
	}
	if s, _ := moved(); !s {
		t.Error("the first sign-in through SeeAccount in Sales moved no horizon")
	}
}

// A sign-in that brings a new group while a change of rights holds the lock widens all the same, without waiting and
// without failing as busy (review of T-48 by the team server).
func TestASignInWidensWhileTheRightsAreLocked(t *testing.T) {
	db, ctx := setup(t)
	readers, err := db.groupNamedForTest(ctx, "Sales")
	if err != nil {
		t.Fatal(err)
	}
	sales, _ := db.CreateCollection(ctx, anna, "Sales", "")
	if err := db.SetEntries(ctx, sales.ID, admin, ToGroup, readers, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	clearHorizon(t, db, ctx, sales.ID)
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op once rolled back
	if err := lockRights(ctx, tx); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := db.BindGate(ctx, account.User{RemoteID: "4811", Login: "lena", Name: "Lena", Kind: account.KindPerson,
			AuthKind: account.AuthSession, Groups: []string{"Sales"}})
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the sign-in while the rights are locked: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the sign-in waited for the lock of the rights")
	}
	if horizonOf(t, db, ctx, sales.ID) == nil {
		t.Error("the sign-in into Sales while the rights were locked moved no horizon")
	}
}

// Review of T-48 by the team server, N19: a sign-in that widens for new groups updates objects and may lose a deadlock to
// a deletion or a move at the same moment. It is made again, up to three times, so the sign-in does not fail on it; a
// fourth lost deadlock is told. The deadlocks are made by a trigger that fails the update of objects as PostgreSQL does.
func TestASignInLosingADeadlockIsMadeAgain(t *testing.T) {
	url := pgtest.URL(t)
	ctx := inMain()
	db, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := db.SeeAccount(ctx, anna); err != nil {
		t.Fatal(err)
	}
	// The trigger is made as the owner of the tables; the application's role may not.
	owner, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close(context.Background()) })
	readers, err := db.groupNamedForTest(ctx, "Sales")
	if err != nil {
		t.Fatal(err)
	}
	sales, _ := db.CreateCollection(ctx, anna, "Sales", "")
	if err := db.SetEntries(ctx, sales.ID, admin, ToGroup, readers, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	deadlocks := func(n int) {
		t.Helper()
		if _, err := owner.Exec(ctx, "DROP TRIGGER IF EXISTS t48_deadlock ON objects"); err != nil {
			t.Fatal(err)
		}
		clearHorizon(t, db, ctx, sales.ID)
		for _, sql := range []string{
			"DROP TRIGGER IF EXISTS t48_deadlock ON objects",
			"DROP SEQUENCE IF EXISTS t48_deadlocks",
			"CREATE SEQUENCE t48_deadlocks",
			fmt.Sprintf(`CREATE OR REPLACE FUNCTION t48_deadlock() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
				IF nextval('t48_deadlocks') <= %d THEN RAISE EXCEPTION 'deadlock detected' USING ERRCODE = '40P01'; END IF;
				RETURN NULL; END $$`, n),
			"CREATE TRIGGER t48_deadlock BEFORE UPDATE OF horizon ON objects FOR EACH STATEMENT EXECUTE FUNCTION t48_deadlock()",
			"GRANT USAGE ON SEQUENCE t48_deadlocks TO " + AppRole,
		} {
			if _, err := owner.Exec(ctx, sql); err != nil {
				t.Fatalf("%s: %v", sql, err)
			}
		}
	}
	deadlocks(3)
	if _, err := db.BindGate(ctx, account.User{RemoteID: "4821", Login: "lena", Name: "Lena", Kind: account.KindPerson,
		AuthKind: account.AuthSession, Groups: []string{"Sales"}}); err != nil {
		t.Fatalf("a sign-in that lost three deadlocks: %v", err)
	}
	if horizonOf(t, db, ctx, sales.ID) == nil {
		t.Error("the sign-in made again moved no horizon")
	}
	deadlocks(3)
	if err := db.SeeAccount(ctx, account.User{ID: "4822", Login: "mia", Name: "Mia", Groups: []string{"Sales"}}); err != nil {
		t.Fatalf("SeeAccount after three lost deadlocks: %v", err)
	}
	if horizonOf(t, db, ctx, sales.ID) == nil {
		t.Error("SeeAccount made again moved no horizon")
	}
	deadlocks(4)
	if _, err := db.BindGate(ctx, account.User{RemoteID: "4823", Login: "noa", Name: "Noa", Kind: account.KindPerson,
		AuthKind: account.AuthSession, Groups: []string{"Sales"}}); !isDeadlock(err) {
		t.Errorf("a fourth lost deadlock is told: %v", err)
	}
	deadlocks(4)
	if err := db.SeeAccount(ctx, account.User{ID: "4824", Login: "ole", Name: "Ole", Groups: []string{"Sales"}}); !isDeadlock(err) {
		t.Errorf("a fourth lost deadlock of SeeAccount is told: %v", err)
	}
}
