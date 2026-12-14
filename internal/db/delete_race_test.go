// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// A deletion against what comes in below at the same moment (a follow-up of B-12). A deletion read what lay below the
// object as its statement began and locked only the object: a page made below it, or moved into it, at that moment
// stayed alive below something in the trash. No tree shows it there, and since the parent is ON DELETE RESTRICT, the
// trash of the tenant could no longer go by itself.

// settled waits until the operation is done or waits for a lock in the database of the test, and tells whether it is
// done; what it answered stays in done.
func settled(t *testing.T, db *DB, done chan error) bool {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if len(done) > 0 {
			return true
		}
		var waiting bool
		// pg_locks and the database of a session show to the application's role, what a session waits for does not.
		if err := db.pool.QueryRow(inMain(), `SELECT EXISTS (SELECT 1 FROM pg_locks l JOIN pg_stat_activity a ON a.pid = l.pid
			WHERE NOT l.granted AND a.datname = current_database())`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the operation neither ends nor waits for a lock")
	return false
}

// whileHeld starts an operation, lets it run until it is done or waits for the transaction held, commits that, and
// returns what the operation answered.
func whileHeld(t *testing.T, db *DB, held pgx.Tx, op func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- op() }()
	settled(t, db, done)
	if err := held.Commit(inMain()); err != nil {
		t.Fatal(err)
	}
	return <-done
}

// begin opens a transaction the test holds, rolled back at its end unless committed.
func begin(t *testing.T, db *DB) pgx.Tx {
	t.Helper()
	tx, err := db.pool.Begin(inMain())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(inMain()) })
	return tx
}

// aliveBelow lists what lies alive directly below an object.
func aliveBelow(t *testing.T, db *DB, objectID string) []string {
	t.Helper()
	rows, err := db.pool.Query(inMain(), "SELECT id FROM objects WHERE parent = $1 AND deleted_at IS NULL ORDER BY id", objectID)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

// deletionTree is a shared space with the folder A and the folder P in it.
func deletionTree(t *testing.T, db *DB) (space, a, p Object) {
	t.Helper()
	ctx := inMain()
	var err error
	if space, err = db.createShared(ctx, anna, "Space"); err != nil {
		t.Fatal(err)
	}
	if a, err = db.CreateFolder(ctx, anna, "A", space.ID); err != nil {
		t.Fatal(err)
	}
	if p, err = db.CreateFolder(ctx, anna, "P", a.ID); err != nil {
		t.Fatal(err)
	}
	return space, a, p
}

// bob makes a page in P, as CreatePage makes it, and holds it uncommitted while anna deletes A. Her deletion read the
// tree below A without the page and did not wait for it. Now the page holds P FOR SHARE, the deletion locks the tree
// below A round by round as lockTree does, waits for the page and takes it with it.
func TestADeletionTakesAPageMadeBelowMeanwhile(t *testing.T) {
	db, ctx := setup(t)
	_, a, p := deletionTree(t, db)
	held := begin(t, db)
	if _, err := insertObject(ctx, held, Object{Kind: KindPage, Title: "Y", Owner: bob.ID, Parent: p.ID}); err != nil {
		t.Fatal(err)
	}
	if err := whileHeld(t, db, held, func() error { return db.Delete(asPerson(anna), a.ID, anna.ID) }); err != nil {
		t.Fatalf("anna's deletion of A: %v", err)
	}
	if alive := aliveBelow(t, db, p.ID); len(alive) > 0 {
		t.Errorf("%v lies alive below P in the trash", alive)
	}
}

// The other way: anna's deletion of A has the tree locked and marked, uncommitted, as bob makes a page in P. bob saw P
// alive before; the page went in beside the deletion. Now it waits for P and finds it deleted.
func TestAPageMadeBelowAPlaceBeingDeletedFindsNothing(t *testing.T) {
	db, ctx := setup(t)
	_, a, p := deletionTree(t, db)
	held := begin(t, db)
	if _, err := held.Exec(ctx, "UPDATE objects SET deleted_at = now(), deleted_by = $2 WHERE id = ANY ($1::text[])",
		[]string{a.ID, p.ID}, anna.ID); err != nil {
		t.Fatal(err)
	}
	err := whileHeld(t, db, held, func() error {
		_, err := db.CreatePage(asPerson(bob), bob, "Y", p.ID)
		return err
	})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("bob's page in P, deleted meanwhile = %v", err)
	}
	if alive := aliveBelow(t, db, p.ID); len(alive) > 0 {
		t.Errorf("%v lies alive below P in the trash", alive)
	}
}

// bob moves his page Y into P and holds the move uncommitted while anna deletes A. Her deletion read the tree below A
// without Y and waited for the row of P only to mark it: Y stayed alive below P, and whether anna may delete Y was
// never asked. Now the deletion waits for the move and takes Y, after asking.
func TestADeletionTakesAPageMovedInMeanwhile(t *testing.T) {
	db, ctx := setup(t)
	space, a, p := deletionTree(t, db)
	y, err := db.CreatePage(ctx, bob, "Y", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	held := holdMove(t, db, y.ID, p.ID, bob.ID, false)
	if err := whileHeld(t, db, held, func() error { return db.Delete(asPerson(anna), a.ID, anna.ID) }); err != nil {
		t.Fatalf("anna's deletion of A: %v", err)
	}
	if alive := aliveBelow(t, db, p.ID); len(alive) > 0 {
		t.Errorf("%v lies alive below P in the trash", alive)
	}
}

// A move of Y, which lies in P, up into A locks Y and then A (in the order of their IDs, here Y first) while anna deletes
// A, which locked A and then waited for Y: each waited for the other, and the database refused one of them. The
// deletion takes the lock of moves first now, as a move does, so the two go one after the other.
func TestADeletionAndAMoveInsideItGoOneAfterTheOther(t *testing.T) {
	db, ctx := setup(t)
	_, a, p := deletionTree(t, db)
	y, err := db.CreatePage(ctx, anna, "Y", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	held := begin(t, db)
	if err := lockMoves(ctx, held); err != nil {
		t.Fatal(err)
	}
	if _, err := held.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE", y.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- db.Delete(asPerson(anna), a.ID, anna.ID) }()
	settled(t, db, done)
	if _, err := held.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE", a.ID); err != nil {
		t.Fatalf("the move, locking A: %v", err)
	}
	if _, err := held.Exec(ctx, "UPDATE objects SET parent = $2 WHERE id = $1", y.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := held.Commit(ctx); err != nil {
		t.Fatalf("the move: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("anna's deletion of A: %v", err)
	}
	if alive := aliveBelow(t, db, a.ID); len(alive) > 0 {
		t.Errorf("%v lies alive below A in the trash", alive)
	}
}

// An upload into P locks P and then a file of the same name in it, as a copy into P locks P and then the places beside
// it. A deletion that locked what lies below A in the order of the IDs held that file already (its ID before P's) and
// waited for P: each waited for the other. It locks from the top down now and waits at P, holding nothing below it.
func TestADeletionWaitsAtAPlaceBeforeWhatIsInIt(t *testing.T) {
	db, ctx := setup(t)
	_, a, p := deletionTree(t, db)
	// IDs are drawn at random. The file needs an ID below P's, which is hard to find for a P at the very start of the
	// alphabet: a P in its upper half is drawn first, and then a file below it is found in a few tries.
	for i := 0; p.ID <= "h"; i++ {
		if i == 200 {
			t.Fatal("no ID above \"h\" in 200 folders")
		}
		var err error
		if p, err = db.CreateFolder(ctx, anna, "P", a.ID); err != nil {
			t.Fatal(err)
		}
	}
	var f Object
	for i := 0; f.ID == "" || f.ID > p.ID; i++ {
		if i == 100 {
			t.Fatal("no ID below P's in 100 pages")
		}
		var err error
		if f, err = db.CreatePage(ctx, anna, "F", p.ID); err != nil {
			t.Fatal(err)
		}
	}
	held := begin(t, db)
	if _, err := held.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE", p.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- db.Delete(asPerson(anna), a.ID, anna.ID) }()
	settled(t, db, done)
	if _, err := held.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE", f.ID); err != nil {
		t.Fatalf("the upload, locking the file in P: %v", err)
	}
	if err := held.Commit(ctx); err != nil {
		t.Fatalf("the upload: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("anna's deletion of A: %v", err)
	}
	if alive := aliveBelow(t, db, p.ID); len(alive) > 0 {
		t.Errorf("%v lies alive below P in the trash", alive)
	}
}

// A deletion that still meets a deadlock (here with a change that locks something deep in the tree and then the top)
// kept nothing and answers ErrTryAgain, as a move does, not the error of the database. The deletion waited first, so
// the database refuses it.
func TestADeadlockOfADeletionIsTryAgain(t *testing.T) {
	db, ctx := setup(t)
	// The database refuses whichever of the two finds the deadlock: the deletion when it has waited for F less than a
	// second (deadlock_timeout) when the change asks for A. On a slow machine the change finds it first and is refused
	// itself: then the deletion has gone through, and the scene is set up again in a tree of its own.
	var deleted error
	var p Object
	for round := 0; ; round++ {
		if round == 5 {
			t.Fatal("the deletion was never the one refused")
		}
		var a Object
		_, a, p = deletionTree(t, db)
		f, err := db.CreatePage(ctx, anna, "F", p.ID)
		if err != nil {
			t.Fatal(err)
		}
		held := begin(t, db)
		if _, err := held.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE", f.ID); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- db.Delete(asPerson(anna), a.ID, anna.ID) }()
		settled(t, db, done)
		_, lockErr := held.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE", a.ID)
		deleted = <-done
		if lockErr != nil {
			var pgErr *pgconn.PgError
			if !errors.As(lockErr, &pgErr) || pgErr.Code != "40P01" {
				t.Fatalf("the change, locking A: %v", lockErr)
			}
			// The change was the one refused and the deletion went through: another tree, and again.
			if deleted != nil {
				t.Fatalf("a deletion beside a refused change = %v", deleted)
			}
			_ = held.Rollback(ctx)
			continue
		}
		if err := held.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if alive := aliveBelow(t, db, p.ID); len(alive) != 1 {
			t.Errorf("alive below P: %v, F stays", alive)
		}
		break
	}
	if !errors.Is(deleted, ErrTryAgain) {
		t.Errorf("a deletion in a deadlock = %v", deleted)
	}
}

// Something alive below something in the trash, as such a deletion left it before, holds what lies above it in the
// trash, which cannot go before it (its parent is ON DELETE RESTRICT). It stopped the whole run: nothing of the trash of
// the tenant went any more. Now the rest goes, what holds stays, and the run tells which objects lie alive there.
func TestTheTrashGoesBesideSomethingAliveBelowIt(t *testing.T) {
	db, ctx := setup(t)
	space, a, p := deletionTree(t, db)
	y, err := db.CreatePage(ctx, bob, "Y", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.CreatePage(ctx, anna, "Other", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{a.ID, other.ID} {
		if err := db.Delete(asPerson(anna), id, anna.ID); err != nil {
			t.Fatal(err)
		}
	}
	// What a deletion beside the making of Y left before: Y alive below P in the trash.
	if _, err := db.pool.Exec(ctx, "UPDATE objects SET deleted_at = NULL, deleted_by = NULL WHERE id = $1", y.ID); err != nil {
		t.Fatal(err)
	}
	n, err := db.ExpireTrash(ctx, time.Now().Add(time.Minute))
	var held *AliveInTrash
	if !errors.As(err, &held) || len(held.IDs) != 1 || held.IDs[0] != y.ID {
		t.Fatalf("emptying the trash beside Y alive below P = %v", err)
	}
	if n != 1 {
		t.Errorf("%d objects went, not the page deleted on its own", n)
	}
	var left []string
	rows, err := db.pool.Query(ctx, "SELECT id FROM objects WHERE id = ANY ($1::text[]) ORDER BY id", []string{a.ID, p.ID, y.ID, other.ID})
	if err != nil {
		t.Fatal(err)
	}
	if left, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		t.Fatal(err)
	}
	if len(left) != 3 || slices.Contains(left, other.ID) {
		t.Errorf("left after the run: %v; A, P and Y stay, the page deleted on its own goes", left)
	}
	// The run of every tenant tells it with the tenant.
	if _, err := db.ExpireAllTrash(ctx, time.Now().Add(time.Minute), nil); !errors.As(err, &held) || !strings.Contains(err.Error(), "tenant main: ") {
		t.Errorf("emptying the trash of every tenant = %v", err)
	}
}

// Deleting for good took everything below what goes, alive or not: a page alive below something in the trash went for
// good unseen with it. Now the purge stops and says which, and emptying the trash leaves it with what holds it.
func TestDeletingForGoodTakesNothingAlive(t *testing.T) {
	db, ctx := setup(t)
	space, a, p := deletionTree(t, db)
	y, err := db.CreatePage(ctx, bob, "Y", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.CreatePage(ctx, anna, "Other", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{a.ID, other.ID} {
		if err := db.Delete(asPerson(anna), id, anna.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.pool.Exec(ctx, "UPDATE objects SET deleted_at = NULL, deleted_by = NULL WHERE id = $1", y.ID); err != nil {
		t.Fatal(err)
	}
	var held *AliveInTrash
	if err := purgeAs(ctx, db, anna.ID, a.ID); !errors.As(err, &held) || len(held.IDs) != 1 || held.IDs[0] != y.ID {
		t.Errorf("deleting A for good with Y alive below = %v", err)
	}
	if n, err := db.EmptyTrash(asPerson(anna), Actor{ID: anna.ID}, TrashName); err != nil || n != 1 {
		t.Errorf("emptying the trash beside Y alive: %d went, %v", n, err)
	}
	if alive := aliveBelow(t, db, p.ID); len(alive) != 1 || alive[0] != y.ID {
		t.Errorf("alive below P: %v, not Y", alive)
	}
}
