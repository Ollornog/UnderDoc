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

// began tells whether a row of read_since holds for the account on the object with a moment: it began to read it
// without the history (T-67).
func began(t *testing.T, db *DB, ctx context.Context, objectID, accountID string) bool {
	t.Helper()
	found, since := sinceOf(t, db, ctx, objectID, accountID)
	return found && since != nil
}

// forgetReads takes every row of read_since away, as if every reader read from the start.
func forgetReads(t *testing.T, db *DB, ctx context.Context) {
	t.Helper()
	if _, err := db.pool.Exec(ctx, "DELETE FROM read_since"); err != nil {
		t.Fatal(err)
	}
}

// T-48, T-67: a person joining a group reads what the group reads from now on, and begins to read it now: the old
// versions stay with whoever read them before, the owner and the managers, unless one who sees them all gives them
// along.
func TestJoiningAGroupSetsTheHorizonOfTheJoiner(t *testing.T) {
	db, ctx := setup(t)
	team, err := db.CreateGroup(ctx, admin, "Team", "", "")
	if err != nil {
		t.Fatal(err)
	}
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	page, _ := db.CreatePage(ctx, anna, "Offer", space.ID)
	if err := db.SetEntries(ctx, space.ID, admin, ToGroup, team.ID, entries(ActRead, Allow, ActWrite, Allow), true); err != nil {
		t.Fatal(err)
	}
	// bob is in Team from before the price was taken out.
	if err := db.SetMember(ctx, admin, team.ID, bob.ID, true); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	b, _ := db.AddBlock(ctx, page.ID, anna.ID, "", "Our lowest price is 7000.")
	if _, err := db.EditBlock(ctx, page.ID, b.ID, anna.ID, "Price on request."); err != nil {
		t.Fatal(err)
	}
	versions := func(who string) int {
		t.Helper()
		v, err := db.Versions(ctx, page.ID, who, 50)
		if err != nil {
			t.Fatalf("versions of %s: %v", who, err)
		}
		return len(v)
	}
	// carl joins: the price taken out stays with anna and bob, who read it before.
	if err := db.SetMember(ctx, admin, team.ID, carl.ID, true); err != nil {
		t.Fatal(err)
	}
	if !began(t, db, ctx, space.ID, carl.ID) {
		t.Fatal("carl joined a group that reads the space and began to read it with the whole history")
	}
	if n := versions(carl.ID); n != 0 {
		t.Errorf("carl, who joined after the price was taken out, reads %d old versions", n)
	}
	if versions(anna.ID) != 2 || versions(bob.ID) != 2 {
		t.Errorf("the owner reads %d versions, bob who read before %d; want 2 and 2", versions(anna.ID), versions(bob.ID))
	}
	// Joining again changes nothing.
	forgetReads(t, db, ctx)
	if err := db.SetMember(ctx, admin, team.ID, carl.ID, true); err != nil {
		t.Fatal(err)
	}
	if began(t, db, ctx, space.ID, carl.ID) {
		t.Error("a person already in the group began to read again")
	}
	// The owner gives the history along: dora reads it all.
	if err := db.SetMember(WithHistory(ctx, anna.ID), admin, team.ID, dora.ID, true); err != nil {
		t.Fatal(err)
	}
	if began(t, db, ctx, space.ID, dora.ID) || versions(dora.ID) != 2 {
		t.Errorf("with the history given along by the owner dora reads %d versions", versions(dora.ID))
	}
	// A group admin who does not see the whole history of the space cannot give it along: the wish is ignored.
	if err := db.SetGroupAdmin(ctx, admin, team.ID, carl.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMember(ctx, admin, team.ID, carl.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMember(ctx, admin, team.ID, carl.ID, true); err != nil {
		t.Fatal(err)
	}
	eve := "t48-eve"
	if _, err := db.pool.Exec(ctx, "INSERT INTO accounts (id, login, name) VALUES ($1, $1, $1)", eve); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMember(WithHistory(ctx, carl.ID), Actor{ID: carl.ID}, team.ID, eve, true); err != nil {
		t.Fatal(err)
	}
	if !began(t, db, ctx, space.ID, eve) || versions(eve) != 0 {
		t.Errorf("a group admin who does not see the whole history gave it along: eve reads %d versions", versions(eve))
	}
	// Those who read before still do (T-67).
	if versions(bob.ID) != 2 || versions(dora.ID) != 2 {
		t.Errorf("new members took the history from bob (%d) and dora (%d)", versions(bob.ID), versions(dora.ID))
	}
}

// T-48, T-67: what a join lets read. A person in a group begins to read the group's own entries and those of the groups
// it is inside that hold for subgroups; the persons of a group put inside another only entries that hold for subgroups;
// the persons of a group back from the archive its own again. A deny or an entry of another action opens nothing.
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
	// bob is in Inner and in Archived; carl reads the page Team denies by an entry of his own, which the deny of Team
	// overrides while he is in it.
	for _, g := range []string{inner.ID, archived.ID} {
		if err := db.SetMember(ctx, admin, g, bob.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SetEntries(ctx, object["team denied"], admin, ToPerson, carl.ID, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	if err := db.ArchiveGroup(ctx, admin, archived.ID); err != nil {
		t.Fatal(err)
	}
	check := func(step, who string, widened ...string) {
		t.Helper()
		for name, id := range object {
			want := false
			for _, w := range widened {
				want = want || w == name
			}
			if got := began(t, db, ctx, id, who); got != want {
				t.Errorf("%s: %s began to read %q %v, want %v", step, who, name, got, want)
			}
		}
		forgetReads(t, db, ctx)
	}
	forgetReads(t, db, ctx)
	if err := db.SetMember(ctx, admin, team.ID, carl.ID, true); err != nil {
		t.Fatal(err)
	}
	check("carl joins Team", carl.ID, "team reads", "team reads, no subgroups", "outer reads")
	if err := db.SetSubgroup(ctx, admin, team.ID, inner.ID, true); err != nil {
		t.Fatal(err)
	}
	check("Inner is put inside Team", bob.ID, "team reads", "outer reads")
	if err := db.InviteMember(ctx, admin, inner.ID, dora.ID); err != nil {
		t.Fatal(err)
	}
	check("dora is invited into Inner", dora.ID, "inner reads", "team reads", "outer reads")
	if err := db.RestoreGroup(ctx, admin, archived.ID); err != nil {
		t.Fatal(err)
	}
	check("Archived comes back", bob.ID, "archived reads")
	if err := db.SetMember(ctx, admin, team.ID, carl.ID, false); err != nil {
		t.Fatal(err)
	}
	check("carl leaves Team: Team no longer denies him (M7)", carl.ID, "team denied")
}

// T-48 with parallel transactions: a join waits for a change of rights that runs at the same moment and settles the
// entries that hold when it is made, also one given meanwhile; joins of several groups over the same objects at once
// neither deadlock nor lose a row of read_since.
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
	if !began(t, db, ctx, space.ID, carl.ID) {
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
		for _, person := range people {
			if !began(t, db, ctx, p, person) {
				t.Errorf("%s lost the moment it began to read page %s among the joins", person, p)
			}
		}
	}
}

// Review of T-48 by the team server, M7: leaving a group that denies reading is a widening too. A person taken out of a
// group whose deny kept them from a space everyone else reads reads it from now on, and so does whoever is in a group
// taken out of such a group; their old versions stay held back (T-67: for them alone). Leaving a group that only allows
// widens nothing.
func TestLeavingAGroupThatDeniesSetsTheHorizon(t *testing.T) {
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
	forgetReads(t, db, ctx)
	if err := db.SetMember(ctx, admin, extern.ID, carl.ID, false); err != nil {
		t.Fatal(err)
	}
	if !began(t, db, ctx, denied, carl.ID) {
		t.Error("carl, out of the group that denied him the space, reads its old versions")
	}
	if began(t, db, ctx, deniedAbove, carl.ID) {
		t.Error("carl leaving Extern began to read a space he read before")
	}
	if err := db.SetSubgroup(ctx, admin, outer.ID, inner.ID, false); err != nil {
		t.Fatal(err)
	}
	if !began(t, db, ctx, deniedAbove, dora.ID) {
		t.Error("Inner taken out of Outer, which denied its persons the space: dora reads its old versions")
	}
	if err := db.SetMember(ctx, admin, readers.ID, bob.ID, false); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM read_since WHERE account = $1", bob.ID).Scan(&n); err != nil || n != 0 {
		t.Errorf("leaving a group that only allows wrote %d rows: %v", n, err)
	}
	// Taking out who is not in it changes nothing.
	forgetReads(t, db, ctx)
	if err := db.SetMember(ctx, admin, extern.ID, carl.ID, false); err != nil {
		t.Fatal(err)
	}
	if began(t, db, ctx, denied, carl.ID) {
		t.Error("taking out a person not in the group wrote a row")
	}
}

// Review of T-48 by the team server: with single sign-on a group the sign-in names is the most common way to more
// readers, also at the first sign-in of a new account. The account begins to read what a group named newly allows, and
// what a group no longer named denied it; a service account, for which such an allow does not hold, begins to read
// nothing by joining. A sign-in that names the same groups as before writes nothing.
func TestGroupsOfTheSignInSetTheHorizon(t *testing.T) {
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
	reset := func() { forgetReads(t, db, ctx) }
	moved := func(who string) (bool, bool) {
		return began(t, db, ctx, sales.ID, who), began(t, db, ctx, open.ID, who)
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
		a, err := db.BindGate(ctx, lena)
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if s, o := moved(a.ID); s != step.sales || o != step.opens {
			t.Errorf("%s: lena began to read Sales %v, Open %v; want %v, %v", step.name, s, o, step.sales, step.opens)
		}
	}
	// A service account joining Sales: an allow through a group of the sign-in does not hold for it.
	reset()
	bot, err := db.BindGate(ctx, account.User{RemoteID: "4802", Login: "bot", Name: "Bot", Kind: account.KindService,
		AuthKind: account.AuthSession, Groups: []string{"Sales"}})
	if err != nil {
		t.Fatal(err)
	}
	if may(t, db, ctx, sales.ID, bot.ID, ActRead) || may(t, db, ctx, open.ID, bot.ID, ActRead) {
		t.Error("a service account reads through a group of the sign-in or the tenant")
	}
	// The older way in (SeeAccount) widens the same, at the first sign-in too.
	reset()
	if err := db.SeeAccount(ctx, account.User{ID: "4803", Login: "mia", Name: "Mia", Groups: []string{"Sales"}}); err != nil {
		t.Fatal(err)
	}
	if s, _ := moved("4803"); !s {
		t.Error("the first sign-in through SeeAccount in Sales began to read it with the whole history")
	}
}

// A sign-in that brings a new group while a change of rights holds the lock widens all the same, without waiting and
// without failing as busy (review of T-48 by the team server).
func TestASignInSettlesWhileTheRightsAreLocked(t *testing.T) {
	db, ctx := setup(t)
	readers, err := db.groupNamedForTest(ctx, "Sales")
	if err != nil {
		t.Fatal(err)
	}
	sales, _ := db.CreateCollection(ctx, anna, "Sales", "")
	if err := db.SetEntries(ctx, sales.ID, admin, ToGroup, readers, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op once rolled back
	if err := lockRights(ctx, tx); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	var lena Account
	go func() {
		var err error
		lena, err = db.BindGate(ctx, account.User{RemoteID: "4811", Login: "lena", Name: "Lena", Kind: account.KindPerson,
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
	if !began(t, db, ctx, sales.ID, lena.ID) {
		t.Error("the sign-in into Sales while the rights were locked began to read it with the whole history")
	}
}

// Review of T-48 by the team server, N19: a sign-in that settles new groups writes rows and updates objects and may lose
// a deadlock to a deletion, a move or a change of rights at the same moment. It is made again, up to three times, so the
// sign-in does not fail on it; a fourth lost deadlock is told. The deadlocks are made by a trigger that fails the writing
// of read_since as PostgreSQL does.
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
	owner, err := pgx.Connect(ctx, url.Migrate)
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
		for _, sql := range []string{
			"DROP TRIGGER IF EXISTS t48_deadlock ON read_since",
			"DROP SEQUENCE IF EXISTS t48_deadlocks",
			"CREATE SEQUENCE t48_deadlocks",
			fmt.Sprintf(`CREATE OR REPLACE FUNCTION t48_deadlock() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
				IF nextval('t48_deadlocks') <= %d THEN RAISE EXCEPTION 'deadlock detected' USING ERRCODE = '40P01'; END IF;
				RETURN NULL; END $$`, n),
			"CREATE TRIGGER t48_deadlock BEFORE INSERT ON read_since FOR EACH STATEMENT EXECUTE FUNCTION t48_deadlock()",
			"GRANT USAGE ON SEQUENCE t48_deadlocks TO " + pgtest.App,
		} {
			if _, err := owner.Exec(ctx, sql); err != nil {
				t.Fatalf("%s: %v", sql, err)
			}
		}
	}
	deadlocks(3)
	lena, err := db.BindGate(ctx, account.User{RemoteID: "4821", Login: "lena", Name: "Lena", Kind: account.KindPerson,
		AuthKind: account.AuthSession, Groups: []string{"Sales"}})
	if err != nil {
		t.Fatalf("a sign-in that lost three deadlocks: %v", err)
	}
	if !began(t, db, ctx, sales.ID, lena.ID) {
		t.Error("the sign-in made again wrote no row")
	}
	deadlocks(3)
	if err := db.SeeAccount(ctx, account.User{ID: "4822", Login: "mia", Name: "Mia", Groups: []string{"Sales"}}); err != nil {
		t.Fatalf("SeeAccount after three lost deadlocks: %v", err)
	}
	if !began(t, db, ctx, sales.ID, "4822") {
		t.Error("SeeAccount made again wrote no row")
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
