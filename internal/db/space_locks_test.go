// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
)

// The lock of moves per space (T-54). A deletion held the lock of moves of the whole tenant through every round of
// holdTree: while a space of 10,000 objects was deleted (13 s), every move of the tenant waited as long. A move or a
// deletion takes the lock of the spaces it touches now, and the lock of the tenant shared.

// twoSpaces makes the spaces S1 and S2, each with a folder, and a page in the folder of S1, in an order of IDs that the
// tests name: lo is the space with the smaller ID.
func twoSpaces(t *testing.T, db *DB) (lo, hi, loFolder, hiFolder, page Object) {
	t.Helper()
	ctx := inMain()
	a, err := db.createShared(ctx, anna, "S1")
	if err != nil {
		t.Fatal(err)
	}
	b, err := db.createShared(ctx, anna, "S2")
	if err != nil {
		t.Fatal(err)
	}
	lo, hi = a, b
	if hi.ID < lo.ID {
		lo, hi = hi, lo
	}
	if loFolder, err = db.CreateFolder(ctx, anna, "F", lo.ID); err != nil {
		t.Fatal(err)
	}
	if hiFolder, err = db.CreateFolder(ctx, anna, "G", hi.ID); err != nil {
		t.Fatal(err)
	}
	if page, err = db.CreatePage(ctx, anna, "Page", loFolder.ID); err != nil {
		t.Fatal(err)
	}
	return lo, hi, loFolder, hiFolder, page
}

// holdSpaces opens a transaction that holds the lock of moves of the given spaces, as a deletion in them holds it.
func holdSpaces(t *testing.T, db *DB, spaces ...string) pgx.Tx {
	t.Helper()
	held := begin(t, db)
	if err := lockSpaces(inMain(), held, spaces...); err != nil {
		t.Fatal(err)
	}
	return held
}

// spaceLocked tells whether some session holds the lock of moves of the space in the tenant main.
func spaceLocked(t *testing.T, db *DB, space string) bool {
	t.Helper()
	var held bool
	if err := db.pool.QueryRow(inMain(), `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND granted AND objsubid = 2
		AND classid = hashtext('underdoc moves main')::oid AND objid = hashtext($1)::oid)`, space).Scan(&held); err != nil {
		t.Fatal(err)
	}
	return held
}

// While a deletion holds its space, a move in another space goes through without waiting; a move out of it or into it
// waits until the deletion is done.
func TestAMoveElsewhereDoesNotWaitForADeletion(t *testing.T) {
	db, ctx := setup(t)
	lo, hi, loFolder, hiFolder, page := twoSpaces(t, db)
	other, err := db.CreateFolder(ctx, anna, "H", hi.ID)
	if err != nil {
		t.Fatal(err)
	}
	moving, err := db.CreatePage(ctx, anna, "Moving", hiFolder.ID)
	if err != nil {
		t.Fatal(err)
	}
	held := holdSpaces(t, db, lo.ID)
	done := make(chan error, 1)
	go func() {
		_, err := db.Move(asPerson(anna), moving.ID, anna.ID, other.ID, "")
		done <- err
	}()
	if !settled(t, db, done) {
		t.Fatal("a move in another space waits for the deletion of a space")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// Out of the space being deleted, and into it: both wait for it.
	for _, m := range []struct{ what, to string }{{page.ID, hiFolder.ID}, {moving.ID, loFolder.ID}} {
		done := make(chan error, 1)
		go func() {
			_, err := db.Move(asPerson(anna), m.what, anna.ID, m.to, "")
			done <- err
		}()
		if settled(t, db, done) {
			t.Errorf("a move of %s into %s does not wait for the deletion of its space: %v", m.what, m.to, <-done)
			continue
		}
		if err := held.Commit(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Errorf("the move of %s after the deletion: %v", m.what, err)
		}
		held = holdSpaces(t, db, lo.ID)
	}
}

// Moves between the same spaces in opposite directions take the locks of both in the order of their IDs. Here a
// deletion holds the space with the smaller ID while a page of the other space moves into it, and then wants the other
// space too. Taken in the order of the move (where it lies first), the move held the larger space and waited for the
// smaller, the deletion held the smaller and waited for the larger: a deadlock, which the database ends by refusing one.
// In the order of the IDs the move waits at the smaller space, holding nothing.
func TestMovesBetweenSpacesTakeTheirLocksInOrder(t *testing.T) {
	db, ctx := setup(t)
	lo, hi, loFolder, hiFolder, _ := twoSpaces(t, db)
	page, err := db.CreatePage(ctx, anna, "Back", hiFolder.ID)
	if err != nil {
		t.Fatal(err)
	}
	held := holdSpaces(t, db, lo.ID)
	done := make(chan error, 1)
	go func() {
		_, err := db.Move(asPerson(anna), page.ID, anna.ID, loFolder.ID, "")
		done <- err
	}()
	if settled(t, db, done) {
		t.Fatalf("the move does not wait for the space being deleted: %v", <-done)
	}
	if err := lockSpaces(ctx, held, hi.ID); err != nil {
		t.Fatalf("the deletion, taking the second space: %v", err)
	}
	if err := held.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Errorf("the move after the deletion: %v", err)
	}
	if got := parentOf(t, db, page.ID); got != loFolder.ID {
		t.Errorf("the page lies in %q", got)
	}
}

// A move of a folder into another space commits while a move of a page in it, and a deletion of a folder in it, wait
// for the space they read: they find it moved and take the space where it lies now (T-54).
func TestAMoveAndADeletionFollowTheirObjectIntoAnotherSpace(t *testing.T) {
	db, ctx := setup(t)
	lo, hi, loFolder, hiFolder, page := twoSpaces(t, db)
	sub, err := db.CreateFolder(ctx, anna, "Sub", loFolder.ID)
	if err != nil {
		t.Fatal(err)
	}
	third, err := db.createShared(ctx, anna, "S3")
	if err != nil {
		t.Fatal(err)
	}
	target, err := db.CreateFolder(ctx, anna, "T", third.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		run  func() error
		what string
	}{
		{"the move of the page", func() error { _, err := db.Move(asPerson(anna), page.ID, anna.ID, target.ID, ""); return err }, page.ID},
		{"the deletion of Sub", func() error { return db.Delete(asPerson(anna), sub.ID, anna.ID) }, sub.ID},
	} {
		// The folder goes from S1 into S2 (and back for the second case), held before its commit.
		from, to := lo, hi
		if parentOf(t, db, loFolder.ID) == hi.ID {
			from, to = hi, lo
		}
		held := holdSpaces(t, db, from.ID, to.ID)
		if _, err := held.Exec(ctx, "UPDATE objects SET parent = $2 WHERE id = $1", loFolder.ID, to.ID); err != nil {
			t.Fatal(err)
		}
		// Someone else holds the row of what moves or goes: once past the locks of the spaces, it waits there.
		row := begin(t, db)
		if _, err := row.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE", c.what); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- c.run() }()
		if settled(t, db, done) {
			t.Fatalf("%s does not wait: %v", c.name, <-done)
		}
		if err := held.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if settled(t, db, done) {
			t.Fatalf("%s does not wait for the row: %v", c.name, <-done)
		}
		if !spaceLocked(t, db, to.ID) {
			t.Errorf("%s does not hold the space its object lies in now", c.name)
		}
		if err := row.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	_ = hiFolder
	if got := parentOf(t, db, page.ID); got != target.ID {
		t.Errorf("the page lies in %q, not in T", got)
	}
	if at, _ := deletedState(t, db, sub.ID); at == nil {
		t.Error("Sub is alive")
	}
}

// Repairing the trash takes the lock of moves of the whole tenant: every move and deletion waits for it, and it for
// them.
func TestARepairWaitsForEveryMove(t *testing.T) {
	db, ctx := setup(t)
	lo, _, _, _, _ := twoSpaces(t, db)
	held := holdSpaces(t, db, lo.ID)
	done := make(chan error, 1)
	go func() {
		_, err := db.RepairOrphans(ctx, "")
		done <- err
	}()
	if settled(t, db, done) {
		t.Fatalf("a repair does not wait for a deletion: %v", <-done)
	}
	if err := held.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
}
