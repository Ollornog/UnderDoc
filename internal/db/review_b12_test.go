// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
)

// holdMove runs a move of an object to another place by a person, as Move runs it, until just before its commit: into
// something private it locks the tree and ends the shares, as Move does there.
func holdMove(t *testing.T, db *DB, objectID, to, by string, private bool) pgx.Tx {
	t.Helper()
	ctx := inMain()
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if err := lockMoves(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = ANY ($1::text[]) ORDER BY id FOR NO KEY UPDATE", []string{objectID, to}); err != nil {
		t.Fatal(err)
	}
	if private {
		if err := lockTree(ctx, tx, objectID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, "UPDATE objects SET parent = $2 WHERE id = $1", objectID, to); err != nil {
		t.Fatal(err)
	}
	if private {
		if err := endShares(ctx, tx, objectID, by); err != nil {
			t.Fatal(err)
		}
	}
	return tx
}

// moveWhileHeld starts a move, waits until it waits for the transaction held, commits that, and returns what the move
// answered.
func moveWhileHeld(t *testing.T, db *DB, held pgx.Tx, move func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- move() }()
	waitForLock(t, db)
	if err := held.Commit(inMain()); err != nil {
		t.Fatal(err)
	}
	return <-done
}

// grantsOn counts the grants on an object.
func grantsOn(t *testing.T, db *DB, objectID string) int {
	t.Helper()
	var n int
	if err := db.pool.QueryRow(inMain(), "SELECT count(*) FROM grants WHERE object = $1", objectID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Finding M6 of B-12: a move decided create where it goes, whether that is private, and whether an agent widens the
// readers on the way up from there as it read it before its transaction, and did not read it again. anna moves her
// folder C from the space into her private notes; at the same moment bob moves his page Y, which he shares with carl,
// into C. bob saw C in the space, where he creates; his move waited for anna's and then put Y into her private notes,
// with carl's grant, which whatever anna wrote below Y would have inherited. Now the move reads the way up again under
// the lock of moves and decides again: C lies where bob creates nothing.
func TestAMoveIntoAPlaceGonePrivateMeanwhileDecidesAgain(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.createShared(ctx, anna, "Space")
	c, _ := db.CreateFolder(ctx, anna, "C", space.ID)
	y, _ := db.CreatePage(ctx, bob, "Y", space.ID)
	if err := db.SetGrant(ctx, y.ID, Actor{ID: bob.ID}, ToPerson, carl.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	held := holdMove(t, db, c.ID, myNotes(t, db, anna.ID).ID, anna.ID, true)
	err := moveWhileHeld(t, db, held, func() error {
		_, err := db.Move(asPerson(bob), y.ID, bob.ID, c.ID, "")
		return err
	})
	if err == nil {
		t.Error("bob's page went into anna's private notes")
	}
	if got := parentOf(t, db, y.ID); got != space.ID {
		t.Errorf("bob's page lies in %q, not in the space", got)
	}
	if grantsOn(t, db, y.ID) != 1 {
		t.Error("carl's grant on bob's page is gone, though the page stayed")
	}
}

// The same for the owner: anna moves her page Y, with bob's page below it, into C while C goes into her private notes.
// It goes into something private now, which takes only what is all hers (ADR-29).
func TestAMoveIntoAPlaceGonePrivateMeanwhileTakesOnlyWhatIsAllYours(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.createShared(ctx, anna, "Space")
	c, _ := db.CreateFolder(ctx, anna, "C", space.ID)
	y, _ := db.CreatePage(ctx, anna, "Y", space.ID)
	if _, err := db.CreatePage(ctx, bob, "Z", y.ID); err != nil {
		t.Fatal(err)
	}
	held := holdMove(t, db, c.ID, myNotes(t, db, anna.ID).ID, anna.ID, true)
	err := moveWhileHeld(t, db, held, func() error {
		_, err := db.Move(asPerson(anna), y.ID, anna.ID, c.ID, "")
		return err
	})
	if !errors.Is(err, ErrForeignBelow) {
		t.Errorf("anna's page with bob's below it went into her private notes: %v", err)
	}
	if got := parentOf(t, db, y.ID); got != space.ID {
		t.Errorf("anna's page lies in %q, not in the space", got)
	}
}

// And a page all hers goes, with its shares ended as anything that goes into something private.
func TestAMoveIntoAPlaceGonePrivateMeanwhileEndsTheShares(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.createShared(ctx, anna, "Space")
	c, _ := db.CreateFolder(ctx, anna, "C", space.ID)
	w, _ := db.CreatePage(ctx, anna, "W", space.ID)
	if err := db.SetGrant(ctx, w.ID, Actor{ID: anna.ID}, ToPerson, carl.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	held := holdMove(t, db, c.ID, myNotes(t, db, anna.ID).ID, anna.ID, true)
	err := moveWhileHeld(t, db, held, func() error {
		_, err := db.Move(asPerson(anna), w.ID, anna.ID, c.ID, "")
		return err
	})
	if err != nil {
		t.Fatalf("anna's own page did not go into C: %v", err)
	}
	if got := parentOf(t, db, w.ID); got != c.ID {
		t.Errorf("anna's page lies in %q, not in C", got)
	}
	if n := grantsOn(t, db, w.ID); n != 0 {
		t.Errorf("anna's page in her private notes keeps %d grants", n)
	}
}

// The other way: C goes from anna's private notes into a space the tenant reads, while an agent of anna moves her
// private page into C. The agent saw C private, where nobody reads more than the page has; it went on into the space and
// published the page (B-5). Now it decides again on C in the space.
func TestAnAgentsMoveIntoAPlaceGoneWideMeanwhileDecidesAgain(t *testing.T) {
	db, ctx := setup(t)
	notes := myNotes(t, db, anna.ID)
	c, _ := db.CreateFolder(ctx, anna, "C", notes.ID)
	y, _ := db.CreatePage(ctx, anna, "Y", notes.ID)
	space, _ := db.createShared(ctx, anna, "Space")
	held := holdMove(t, db, c.ID, space.ID, anna.ID, false)
	err := moveWhileHeld(t, db, held, func() error {
		_, err := db.Move(asAgent(anna), y.ID, anna.ID, c.ID, "")
		return err
	})
	if !errors.Is(err, ErrPublish) {
		t.Errorf("an agent moved a private page into a space the tenant reads: %v", err)
	}
	if got := parentOf(t, db, y.ID); got != notes.ID {
		t.Errorf("the private page lies in %q, not in the private notes", got)
	}
}

// Nothing goes into a place deleted meanwhile: bob's page would lie, alive, below something in the trash, where no tree
// shows it.
func TestAMoveIntoAPlaceDeletedMeanwhileFindsNothing(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.createShared(ctx, anna, "Space")
	c, _ := db.CreateFolder(ctx, anna, "C", space.ID)
	y, _ := db.CreatePage(ctx, bob, "Y", space.ID)
	// anna's deletion of C, as Delete runs it, until just before its commit.
	held, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Rollback(ctx) })
	if _, err := held.Exec(ctx, "UPDATE objects SET deleted_at = now(), deleted_by = $2 WHERE id = $1", c.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	err = moveWhileHeld(t, db, held, func() error {
		_, err := db.Move(asPerson(bob), y.ID, bob.ID, c.ID, "")
		return err
	})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("bob's page went into a folder in the trash: %v", err)
	}
	if got := parentOf(t, db, y.ID); got != space.ID {
		t.Errorf("bob's page lies in %q, not in the space", got)
	}
}

// Finding N10 of B-12: bob reorders a page in P while anna moves it into Q, and bob edits in both. Done again, his
// reordering was a move back into P that nobody asked for, and it undid anna's. Now it says the page lies elsewhere.
func TestAReorderingOfAPageMovedAwayIsNoMoveBack(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	p, _ := db.CreateFolder(ctx, anna, "P", space.ID)
	q, _ := db.CreateFolder(ctx, anna, "Q", space.ID)
	page, _ := db.CreatePage(ctx, anna, "Plan", p.ID)
	other, _ := db.CreatePage(ctx, anna, "Other", p.ID)
	for _, f := range []Object{p, q} {
		if err := db.SetGrant(ctx, f.ID, admin, ToPerson, bob.ID, RoleEdit); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	// bob may move it back from Q himself: that is not what failing here is about.
	held := holdMove(t, db, page.ID, q.ID, anna.ID, false)
	err := moveWhileHeld(t, db, held, func() error {
		_, err := db.Move(asPerson(bob), page.ID, bob.ID, p.ID, other.ID)
		return err
	})
	if !errors.Is(err, ErrMovedElsewhere) {
		t.Errorf("bob's reordering in P = %v", err)
	}
	if got := parentOf(t, db, page.ID); got != q.ID {
		t.Errorf("the page lies in %q, not in Q where anna moved it", got)
	}
	if _, err := db.Move(asPerson(bob), page.ID, bob.ID, p.ID, other.ID); err != nil {
		t.Errorf("bob, who edits in P and Q, does not move it back on purpose: %v", err)
	}
}
