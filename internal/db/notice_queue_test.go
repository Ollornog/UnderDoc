// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db/dburl"
)

// lockWaiters are the statements of the database of the test that wait for a lock.
func lockWaiters(t *testing.T, c *pgx.Conn) int {
	t.Helper()
	var n int
	if err := c.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()
		AND wait_event_type = 'Lock'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// waitFor waits until so many statements wait for a lock, or done has its result.
func waitFor(t *testing.T, c *pgx.Conn, waiters int, done chan error) {
	t.Helper()
	for range 500 {
		if len(done) > 0 || lockWaiters(t, c) >= waiters {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%d statements never waited", waiters)
}

// TestNoticesAreWrittenLast (B-77): the notices of a change are written after everything else it writes. A trigger
// refuses one that comes while what the change takes away is still there.
func TestNoticesAreWrittenLast(t *testing.T) {
	db, ctx := setup(t)
	_, src, first, second := source(t, db, ctx)
	ref := src.ID + "#" + second.ID
	embedding(t, db, ctx, bob, ref, src.ID+"#"+first.ID)
	owner := asOwner(t, db)
	exec := func(sql string) {
		t.Helper()
		if _, err := owner.Exec(context.Background(), sql); err != nil {
			t.Fatal(err)
		}
	}
	written := func(what, still string, change func() error) {
		t.Helper()
		exec(`CREATE OR REPLACE FUNCTION notice_early() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF EXISTS (` + still + `) THEN RAISE EXCEPTION 'a notice before the change is done'; END IF; RETURN NEW; END $$`)
		exec("CREATE TRIGGER notice_early BEFORE INSERT ON notices FOR EACH ROW EXECUTE FUNCTION notice_early()")
		exec("DELETE FROM notices")
		if err := change(); err != nil {
			t.Errorf("%s: %v", what, err)
		}
		var n int
		if err := owner.QueryRow(context.Background(), "SELECT count(*) FROM notices").Scan(&n); err != nil || n == 0 {
			t.Errorf("%s: no notice at all (%d, %v)", what, n, err)
		}
		exec("DROP TRIGGER notice_early ON notices")
	}
	every := map[string]Way{"*": {Way: WayEverywhere}}

	to, err := db.CreatePage(ctx, anna, "Network", src.Parent)
	if err != nil {
		t.Fatal(err)
	}
	written("move", "SELECT 1 FROM refs WHERE target = '"+src.ID+"' AND target_block = '"+second.ID+"'", func() error {
		_, err := db.MoveBlockTo(ctx, src.ID, second.ID, anna.ID, to.ID, "")
		return err
	})
	written("block deletion", "SELECT 1 FROM blocks WHERE page = '"+src.ID+"' AND id = '"+first.ID+"'", func() error {
		return db.DeleteBlockWays(ctx, src.ID, first.ID, anna.ID, every)
	})
	trashed := func(what string, delete func(page string) error) {
		t.Helper()
		page, err := db.CreatePage(ctx, anna, "Page for "+what, src.Parent)
		if err != nil {
			t.Fatal(err)
		}
		block, err := db.AddBlock(ctx, page.ID, anna.ID, "", "to the trash")
		if err != nil {
			t.Fatal(err)
		}
		embedding(t, db, ctx, dora, page.ID+"#"+block.ID)
		written(what, "SELECT 1 FROM objects WHERE id = '"+page.ID+"' AND deleted_at IS NULL", func() error { return delete(page.ID) })
		exec("DELETE FROM objects WHERE title = 'Of dora' OR title = 'Notes of dora'")
	}
	trashed("page deletion with ways", func(page string) error { return db.DeleteWays(ctx, page, anna.ID, every) })
	trashed("page deletion without ways", func(page string) error { return db.Delete(ctx, page, anna.ID) })
}

// TestTwoDeletionsThatTellTheSameOwnerBothGoThrough (B-77): one deletion everywhere and one with copies and
// everywhere tell the owner of the same page. With notices written early they deadlocked.
func TestTwoDeletionsThatTellTheSameOwnerBothGoThrough(t *testing.T) {
	db, ctx := setup(t)
	_, s1, a, _ := source(t, db, ctx)
	s2, err := db.CreatePage(ctx, anna, "Second", s1.Parent)
	if err != nil {
		t.Fatal(err)
	}
	b, err := db.AddBlock(ctx, s2.ID, anna.ID, "", "beta beta")
	if err != nil {
		t.Fatal(err)
	}
	c, err := db.AddBlock(ctx, s2.ID, anna.ID, b.ID, "gamma")
	if err != nil {
		t.Fatal(err)
	}
	embedding(t, db, ctx, bob, s1.ID+"#"+a.ID, s2.ID+"#"+c.ID)
	embedding(t, db, ctx, anna, s2.ID+"#"+b.ID)

	holder, look := asOwner(t, db), asOwner(t, db)
	hold, err := holder.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hold.Exec(context.Background(), "SELECT 1 FROM blocks WHERE page = $1 AND id = $2 FOR UPDATE", s1.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	first, second := make(chan error, 1), make(chan error, 1)
	go func() {
		first <- db.DeleteBlockWays(ctx, s1.ID, a.ID, anna.ID, map[string]Way{"*": {Way: WayEverywhere}})
	}()
	waitFor(t, look, 1, first)
	go func() {
		second <- db.DeleteWays(ctx, s2.ID, anna.ID, map[string]Way{
			s2.ID + "#" + b.ID: {Way: WayCopies}, s2.ID + "#" + c.ID: {Way: WayEverywhere}})
	}()
	waitFor(t, look, 2, second)
	if err := hold.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := <-first; err != nil {
		t.Errorf("the block deletion: %v", err)
	}
	if err := <-second; err != nil {
		t.Errorf("the page deletion: %v", err)
	}
}

// TestADeadlockAsksToTryAgain (B-77): a change PostgreSQL gives up for a deadlock answers ErrTryAgain, not the raw
// error, also through the doors that have a proposal.
func TestADeadlockAsksToTryAgain(t *testing.T) {
	db, ctx := setup(t)
	_, page, _, _ := source(t, db, ctx)
	holder, look := asOwner(t, db), asOwner(t, db)
	// PostgreSQL looks for a deadlock once per wait, a second after it began: the one that waited first is the victim.
	// On a busy host the holder may come too late and be the victim itself; then it is tried again with another block.
	for range 5 {
		block, err := db.AddBlock(ctx, page.ID, anna.ID, "", "held")
		if err != nil {
			t.Fatal(err)
		}
		hold, err := holder.Begin(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := hold.Exec(context.Background(), "SELECT 1 FROM blocks WHERE page = $1 AND id = $2 FOR UPDATE", page.ID, block.ID); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- db.DeleteBlock(ctx, page.ID, block.ID, anna.ID) }()
		// The deletion holds its page and waits for the block; the holder now asks for the page.
		waitFor(t, look, 1, done)
		_, late := hold.Exec(context.Background(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", page.ID)
		if err := hold.Rollback(context.Background()); err != nil {
			t.Fatal(err)
		}
		err = <-done
		if late != nil && isDeadlock(late) {
			continue
		}
		if late != nil || !errors.Is(err, ErrTryAgain) {
			t.Errorf("want ErrTryAgain, got %v (holder: %v)", err, late)
		}
		return
	}
	t.Fatal("the holder was the victim every time")
}

// atOnce runs eight changes at once on a pool of four and wants all of them done in five seconds.
func atOnce(t *testing.T, what string, prepare func(t *testing.T, db *DB, ctx context.Context, i int) func(context.Context, *DB) error) {
	t.Helper()
	db, ctx := setup(t)
	changes := make([]func(context.Context, *DB) error, 8)
	for i := range changes {
		changes[i] = prepare(t, db, ctx, i)
	}
	small, err := Open(inMain(), dburl.URLs{App: db.pool.Config().ConnString() + "&pool_max_conns=4", Migrate: db.owner.ConnString()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(small.Close)
	limited, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	errs := make([]error, len(changes))
	for i, change := range changes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = change(limited, small)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("%s %d: %v", what, i, err)
		}
	}
}

// TestManyMovesAtOnceOnASmallPool (B-77): telling of a move asks nothing of the pool while the move holds locks.
func TestManyMovesAtOnceOnASmallPool(t *testing.T) {
	var to Object
	var space, bobs string
	atOnce(t, "move", func(t *testing.T, db *DB, ctx context.Context, i int) func(context.Context, *DB) error {
		if i == 0 {
			c, err := db.CreateCollection(ctx, anna, "Team", "")
			if err != nil {
				t.Fatal(err)
			}
			space = c.ID
			if to, err = db.CreatePage(ctx, anna, "To", space); err != nil {
				t.Fatal(err)
			}
			theirs, err := db.CreateCollection(ctx, bob, "Bobs", "")
			if err != nil {
				t.Fatal(err)
			}
			bobs = theirs.ID
		}
		page, block := pageWithBlock(t, db, ctx, space, i)
		embedderOf(t, db, ctx, bob, bobs, i, page+"#"+block)
		return func(ctx context.Context, db *DB) error {
			_, err := db.MoveBlockTo(ctx, page, block, anna.ID, to.ID, "")
			return err
		}
	})
}

// pageWithBlock is page number i of anna in space, with one block.
func pageWithBlock(t *testing.T, db *DB, ctx context.Context, space string, i int) (string, string) {
	t.Helper()
	page, err := db.CreatePage(ctx, anna, "Source "+string(rune('a'+i)), space)
	if err != nil {
		t.Fatal(err)
	}
	block, err := db.AddBlock(ctx, page.ID, anna.ID, "", "text")
	if err != nil {
		t.Fatal(err)
	}
	return page.ID, block.ID
}

// embedderOf is a page of owner in their space that embeds ref.
func embedderOf(t *testing.T, db *DB, ctx context.Context, owner account.User, space string, i int, ref string) {
	t.Helper()
	page, err := db.CreatePage(ctx, owner, "Embeds "+string(rune('a'+i)), space)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddBlock(ctx, page.ID, owner.ID, "", `::embed{ref="`+ref+`"}`); err != nil {
		t.Fatal(err)
	}
}

// TestManyNewMastersAtOnceOnASmallPool (B-77): asking whether the master may be written takes nothing of the pool.
func TestManyNewMastersAtOnceOnASmallPool(t *testing.T) {
	deletionsAtOnce(t, func(master string) Way { return Way{Way: WayMaster, Master: master} })
}

// TestManyCopiesAtOnceOnASmallPool (B-78): asking where a copy may be written takes nothing of the pool.
func TestManyCopiesAtOnceOnASmallPool(t *testing.T) {
	deletionsAtOnce(t, func(string) Way { return Way{Way: WayCopies} })
}

// deletionsAtOnce deletes eight blocks at once, each embedded by a page of anna, in the way given for that page's use.
func deletionsAtOnce(t *testing.T, way func(use string) Way) {
	t.Helper()
	var space string
	atOnce(t, "deletion", func(t *testing.T, db *DB, ctx context.Context, i int) func(context.Context, *DB) error {
		if i == 0 {
			c, err := db.CreateCollection(ctx, anna, "Team", "")
			if err != nil {
				t.Fatal(err)
			}
			space = c.ID
		}
		page, block := pageWithBlock(t, db, ctx, space, i)
		use, err := db.CreatePage(ctx, anna, "Use "+string(rune('a'+i)), space)
		if err != nil {
			t.Fatal(err)
		}
		at, err := db.AddBlock(ctx, use.ID, anna.ID, "", `::embed{ref="`+page+"#"+block+`"}`)
		if err != nil {
			t.Fatal(err)
		}
		chosen := map[string]Way{"*": way(use.ID + "#" + at.ID)}
		return func(ctx context.Context, db *DB) error {
			return db.DeleteBlockWays(ctx, page, block, anna.ID, chosen)
		}
	})
}
