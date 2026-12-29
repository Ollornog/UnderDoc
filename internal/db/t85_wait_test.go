// SPDX-License-Identifier: MIT

package db

import (
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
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
