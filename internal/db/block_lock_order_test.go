// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// The order of locks of the writers of blocks (T-183): every writer locks the row of a page in objects before a row of
// its blocks, and the trigger of attachment_shows locks the row of the block only after the writer changed it. A move of
// a block rewrites the embeddings of it in other pages in the same transaction (redirectAll); it took the row of such a
// block first and the row of its page after, the order the other way round, so it met a person writing that block in a
// deadlock.

// waiters is how many sessions of the database of the test wait for a lock.
func waiters(t *testing.T, db *DB) int {
	t.Helper()
	var n int
	if err := db.pool.QueryRow(inMain(), `SELECT count(DISTINCT l.pid) FROM pg_locks l JOIN pg_stat_activity a ON a.pid = l.pid
		WHERE NOT l.granted AND a.datname = current_database()`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// untilWaiting waits until n sessions wait for a lock, or fails when one of the writers ended before.
func untilWaiting(t *testing.T, db *DB, n int, done ...chan error) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for waiters(t, db) < n {
		for _, d := range done {
			if len(d) > 0 {
				t.Fatalf("a writer ended before it waited: %v", <-d)
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d sessions wait for a lock, want %d", waiters(t, db), n)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestAMoveAndAWriterOfAnEmbeddingInBothOrders: anna moves a block of From to To, while bob edits the block of Uses (in
// a space of its own) that embeds it. Whichever comes first, the other waits for it, both get through, and the block of
// Uses keeps bob's text with the embedding pointing at the new place.
func TestAMoveAndAWriterOfAnEmbeddingInBothOrders(t *testing.T) {
	for _, order := range []string{"the writer first", "the move first", "the writer before a section"} {
		t.Run(order, func(t *testing.T) {
			db, ctx := setup(t)
			space, _ := db.CreateCollection(ctx, anna, "Space", "")
			from, _ := db.CreatePage(ctx, anna, "From", space.ID)
			to, _ := db.CreatePage(ctx, anna, "To", space.ID)
			other, _ := db.CreateCollection(ctx, anna, "Other", "")
			uses, _ := db.CreatePage(ctx, anna, "Uses", other.ID)
			if err := db.SetGrant(ctx, other.ID, admin, ToPerson, bob.ID, RoleEdit); err != nil {
				t.Fatal(err)
			}
			moving, err := db.AddBlock(ctx, from.ID, anna.ID, "", "The step.")
			if err != nil {
				t.Fatal(err)
			}
			embed := `::embed{ref="` + Address{Object: from.ID, Block: moving.ID}.String() + `"}`
			user, err := db.AddBlock(ctx, uses.ID, anna.ID, "", embed)
			if err != nil {
				t.Fatal(err)
			}
			edited := "Before it.\n\n" + embed
			move := make(chan error, 1)
			edit := make(chan error, 1)
			var moved string
			startMove := func() {
				go func() {
					if order == "the writer before a section" {
						// The section of a block that opens none is the block alone (MoveSectionTo).
						ids, err := db.MoveSectionTo(ctx, from.ID, moving.ID, anna.ID, to.ID, "")
						if len(ids) == 1 {
							moved = ids[0]
						}
						move <- err
						return
					}
					id, err := db.MoveBlockTo(ctx, from.ID, moving.ID, anna.ID, to.ID, "")
					moved = id
					move <- err
				}()
			}
			startEdit := func() {
				go func() {
					_, err := db.EditBlock(ctx, uses.ID, user.ID, bob.ID, edited)
					edit <- err
				}()
			}
			held := begin(t, db)
			if order != "the move first" {
				// bob's edit locks the page Uses and waits for its space, which the test holds; the move then comes to
				// the embedding in Uses while bob holds the page.
				if _, err := held.Exec(inMain(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", other.ID); err != nil {
					t.Fatal(err)
				}
				startEdit()
				untilWaiting(t, db, 1, edit)
				startMove()
				untilWaiting(t, db, 2, edit, move)
			} else {
				// The move rewrites the embedding in Uses and waits to keep its redirect, a row the test holds; bob's edit
				// then comes to the page Uses while the move holds it.
				if _, err := held.Exec(inMain(), `INSERT INTO redirects (from_page, from_target, to_page, to_target, moved_by)
					VALUES ($1, $2, $3, 'b99', $4)`, from.ID, moving.ID, to.ID, anna.ID); err != nil {
					t.Fatal(err)
				}
				startMove()
				untilWaiting(t, db, 1, move)
				startEdit()
				untilWaiting(t, db, 2, edit, move)
			}
			if err := held.Rollback(inMain()); err != nil {
				t.Fatal(err)
			}
			for what, done := range map[string]chan error{"the move": move, "bob's edit": edit} {
				select {
				case err := <-done:
					if err != nil {
						t.Errorf("%s: %v", what, err)
					}
				case <-time.After(30 * time.Second):
					t.Fatalf("%s does not end", what)
				}
			}
			if t.Failed() {
				return
			}
			// The writer first: the move rewrites bob's text. The move first: bob's text, written as he saw the block,
			// keeps the old address, which leads to the new place.
			body := pageText(t, db, uses.ID, anna.ID)
			now := Address{Object: to.ID, Block: moved}
			want := `ref="` + now.String() + `"`
			if order == "the move first" {
				want = embed
			}
			if len(body) != 1 || !strings.Contains(body[0], "Before it.") || !strings.Contains(body[0], want) {
				t.Errorf("the block of Uses: %q, want bob's text and %s", body, want)
			}
			if got, ok := db.Redirect(ctx, Address{Object: from.ID, Block: moving.ID}, anna.ID); !ok || got != now {
				t.Errorf("the old address leads to %v (%v), want %v", got, ok, now)
			}
		})
	}
}

// TestAPageThatCameToEmbedDuringAMoveIsLeftToItsRedirect: Late came to embed the block after the move had locked the
// pages that embed it, and someone holds Late when the move comes to rewrite it. The move does not wait for it (that
// was the deadlock of T-183, behind the counter of the tenant's storage): Late keeps its text, the redirect leads its
// embedding to the new place, and Early, locked from the start, is rewritten.
func TestAPageThatCameToEmbedDuringAMoveIsLeftToItsRedirect(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	from, _ := db.CreatePage(ctx, anna, "From", space.ID)
	to, _ := db.CreatePage(ctx, anna, "To", space.ID)
	early, _ := db.CreatePage(ctx, anna, "Early", space.ID)
	late, _ := db.CreatePage(ctx, anna, "Late", space.ID)
	moving, err := db.AddBlock(ctx, from.ID, anna.ID, "", "The step.")
	if err != nil {
		t.Fatal(err)
	}
	old := Address{Object: from.ID, Block: moving.ID}
	embed := `::embed{ref="` + old.String() + `"}`
	for _, p := range []Object{early, late} {
		if _, err := db.AddBlock(ctx, p.ID, anna.ID, "", embed); err != nil {
			t.Fatal(err)
		}
	}
	// Late's reference is not there yet when the move begins.
	if _, err := db.pool.Exec(ctx, "DELETE FROM refs WHERE page = $1", late.ID); err != nil {
		t.Fatal(err)
	}
	// The move waits for the counter of the storage, after it locked the pages that embed the block.
	storage := begin(t, db)
	if _, err := storage.Exec(inMain(), "UPDATE tenant_storage SET bytes = bytes"); err != nil {
		t.Fatal(err)
	}
	move := make(chan error, 1)
	var moved string
	go func() {
		id, err := db.MoveBlockTo(ctx, from.ID, moving.ID, anna.ID, to.ID, "")
		moved = id
		move <- err
	}()
	untilWaiting(t, db, 1, move)
	// Meanwhile Late comes to embed it, and someone holds Late.
	if _, err := db.pool.Exec(ctx, "INSERT INTO refs (page, block, target, target_block) SELECT page, id, $2, $3 FROM blocks WHERE page = $1",
		late.ID, from.ID, moving.ID); err != nil {
		t.Fatal(err)
	}
	holder := begin(t, db)
	if _, err := holder.Exec(inMain(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", late.ID); err != nil {
		t.Fatal(err)
	}
	if err := storage.Rollback(inMain()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-move:
		if err != nil {
			t.Fatalf("the move: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the move waits for the page held")
	}
	if err := holder.Rollback(inMain()); err != nil {
		t.Fatal(err)
	}
	now := Address{Object: to.ID, Block: moved}
	if got := pageText(t, db, early.ID, anna.ID); len(got) != 1 || !strings.Contains(got[0], `ref="`+now.String()+`"`) {
		t.Errorf("Early, locked from the start: %q, want the new address %s", got, now)
	}
	if got := pageText(t, db, late.ID, anna.ID); len(got) != 1 || !strings.Contains(got[0], embed) {
		t.Errorf("Late, held during the move: %q, want its text as it was", got)
	}
	if got, ok := db.Redirect(ctx, old, anna.ID); !ok || got != now {
		t.Errorf("the old address leads to %v (%v), want %v", got, ok, now)
	}
	if !db.resolves(ctx, old, anna.ID, map[string]*embedTarget{}) {
		t.Errorf("the embedding of Late finds nothing")
	}
	if got := pageText(t, db, to.ID, anna.ID); !slices.ContainsFunc(got, func(b string) bool { return strings.HasSuffix(b, ":The step.") }) {
		t.Errorf("the new place: %q", got)
	}
}

// TestReviewTwoBlocksMovedCrosswise (B-33, found by the review): MoveBlockTo locked its own page (changeQuota) and then
// the page it moves to, so a block of P moved to Q and one of Q moved to P at the same moment locked P, Q and Q, P. A
// transaction holding the space for key share stops both after their first lock (holdSpace); let go, both have to get
// through.
func TestReviewTwoBlocksMovedCrosswise(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	p, _ := db.CreatePage(ctx, anna, "P", space.ID)
	q, _ := db.CreatePage(ctx, anna, "Q", space.ID)
	bp, err := db.AddBlock(ctx, p.ID, anna.ID, "", "Of P.")
	if err != nil {
		t.Fatal(err)
	}
	bq, err := db.AddBlock(ctx, q.ID, anna.ID, "", "Of Q.")
	if err != nil {
		t.Fatal(err)
	}
	held := begin(t, db)
	if _, err := held.Exec(inMain(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", space.ID); err != nil {
		t.Fatal(err)
	}
	toQ, toP := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := db.MoveBlockTo(ctx, p.ID, bp.ID, anna.ID, q.ID, "")
		toQ <- err
	}()
	untilWaiting(t, db, 1, toQ)
	go func() {
		_, err := db.MoveBlockTo(ctx, q.ID, bq.ID, anna.ID, p.ID, "")
		toP <- err
	}()
	untilWaiting(t, db, 2, toQ, toP)
	if err := held.Rollback(inMain()); err != nil {
		t.Fatal(err)
	}
	for what, done := range map[string]chan error{"P to Q": toQ, "Q to P": toP} {
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("%s: %v", what, err)
			}
		case <-time.After(30 * time.Second):
			t.Fatalf("%s did not end", what)
		}
	}
}

// TestADeadlockOfAMoveBetweenPagesIsTryAgain (B-33): a move between two pages that still meets a deadlock, here with a
// lock held across both pages by someone who then waits for the move, answers ErrTryAgain and moves nothing.
func TestADeadlockOfAMoveBetweenPagesIsTryAgain(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	p, _ := db.CreatePage(ctx, anna, "P", space.ID)
	q, _ := db.CreatePage(ctx, anna, "Q", space.ID)
	b, err := db.AddBlock(ctx, p.ID, anna.ID, "", "Of P.")
	if err != nil {
		t.Fatal(err)
	}
	// The other one holds the block that moves and the space, so the move waits after it locked both pages; then the
	// other one comes to a page, and one of the two is the victim.
	other := begin(t, db)
	if _, err := other.Exec(inMain(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", space.ID); err != nil {
		t.Fatal(err)
	}
	moved := make(chan error, 1)
	go func() {
		_, err := db.MoveBlockTo(ctx, p.ID, b.ID, anna.ID, q.ID, "")
		moved <- err
	}()
	untilWaiting(t, db, 1, moved)
	late := make(chan error, 1)
	go func() {
		// The other one waits for the page the move holds; the database chooses one of the two after a second.
		_, err := other.Exec(inMain(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", p.ID)
		late <- err
	}()
	var err1 error
	select {
	case err1 = <-moved:
	case <-time.After(30 * time.Second):
		t.Fatal("the move does not end")
	}
	select {
	case <-late:
	case <-time.After(30 * time.Second):
		t.Fatal("the other one does not end")
	}
	if err := other.Rollback(inMain()); err != nil {
		t.Fatal(err)
	}
	// The move waited first, so it is the first to look for a deadlock and the victim.
	if !errors.Is(err1, ErrTryAgain) {
		t.Errorf("the move: %v, want %v", err1, ErrTryAgain)
	}
	if got := pageText(t, db, p.ID, anna.ID); len(got) != 1 {
		t.Errorf("P after a move given up: %q, want its block", got)
	}
}
