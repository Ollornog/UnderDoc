// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"testing"
)

// B-15, from the team server's look at B-12 (N12): anna moved Plan from P into Q, and bob's browser, which still shows
// Plan in P, reorders it there afterwards. The request named P as where it goes, and so it was a move back into P that
// nobody asked for. Now the browser names where it saw Plan (from): it lies elsewhere, nothing changes.
func TestAReorderFromAStaleViewIsNoMoveBack(t *testing.T) {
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
	if _, err := db.Move(asPerson(anna), page.ID, anna.ID, q.ID, ""); err != nil {
		t.Fatal(err)
	}
	// bob's stale view: he saw Plan in P and reorders it after Other there.
	if _, err := db.MoveSeen(asPerson(bob), page.ID, bob.ID, p.ID, p.ID, other.ID); !errors.Is(err, ErrMovedElsewhere) {
		t.Errorf("a reordering from a stale view = %v", err)
	}
	if got := parentOf(t, db, page.ID); got != q.ID {
		t.Errorf("the page lies in %q, not in Q where anna moved it", got)
	}
	// A move to another place from a stale view is refused the same way.
	if _, err := db.MoveSeen(asPerson(bob), page.ID, bob.ID, p.ID, space.ID, ""); !errors.Is(err, ErrMovedElsewhere) {
		t.Errorf("a move from a stale view = %v", err)
	}
	// Where he sees it now, it is reordered and moved as before.
	if _, err := db.MoveSeen(asPerson(bob), page.ID, bob.ID, q.ID, q.ID, ""); err != nil {
		t.Errorf("a reordering where it lies: %v", err)
	}
	if _, err := db.MoveSeen(asPerson(bob), page.ID, bob.ID, q.ID, p.ID, other.ID); err != nil {
		t.Errorf("a move from where it lies: %v", err)
	}
	if got := parentOf(t, db, page.ID); got != p.ID {
		t.Errorf("the page lies in %q, not in P", got)
	}
	// Without from, as API clients before B-15 send it, the request names where it goes and nothing more: it moves.
	if _, err := db.Move(asPerson(anna), page.ID, anna.ID, q.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Move(asPerson(bob), page.ID, bob.ID, p.ID, other.ID); err != nil {
		t.Errorf("a move without from: %v", err)
	}
	if got := parentOf(t, db, page.ID); got != p.ID {
		t.Errorf("without from the page lies in %q, not in P", got)
	}
}

// The place seen is checked again under the lock of the row: a move away that commits while bob's reordering waits for
// it is found there, as in TestAReorderingOfAPageMovedAwayIsNoMoveBack, also when bob names where he saw it.
func TestAReorderFromAViewMadeStaleMeanwhileIsNoMoveBack(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	p, _ := db.CreateFolder(ctx, anna, "P", space.ID)
	q, _ := db.CreateFolder(ctx, anna, "Q", space.ID)
	page, _ := db.CreatePage(ctx, anna, "Plan", p.ID)
	held := holdMove(t, db, page.ID, q.ID, anna.ID, false)
	err := moveWhileHeld(t, db, held, func() error {
		_, err := db.MoveSeen(asPerson(anna), page.ID, anna.ID, p.ID, space.ID, "")
		return err
	})
	if !errors.Is(err, ErrMovedElsewhere) {
		t.Errorf("a move from P while it went to Q = %v", err)
	}
	if got := parentOf(t, db, page.ID); got != q.ID {
		t.Errorf("the page lies in %q, not in Q", got)
	}
}

// N15 of the team server's look at B-15: the place seen was compared before the right to move. bob reads only the page,
// nothing of P: with from P he was refused (403), with from Q he heard 409, and so learned that the page lies in P, a
// place he may not read. He is refused either way now.
func TestAReaderLearnsNothingFromWhereHeSawIt(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	p, _ := db.CreateFolder(ctx, anna, "P", space.ID)
	q, _ := db.CreateFolder(ctx, anna, "Q", space.ID)
	page, _ := db.CreatePage(ctx, anna, "Plan", p.ID)
	if err := db.SetGrant(ctx, page.ID, admin, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	for _, seen := range []string{p.ID, q.ID} {
		if _, err := db.MoveSeen(asPerson(bob), page.ID, bob.ID, seen, p.ID, ""); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("a reader's move from %s = %v", seen, err)
		}
	}
}
