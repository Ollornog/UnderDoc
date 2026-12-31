// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// TestSettlingUsesAndAWriterOfOneOfThemInBothOrders (T-198): anna deletes a block that two pages embed, and has them get
// a copy, while bob writes the second of these pages. Settling writes the copy into the first page, which takes the
// counter of the tenant's storage (migration 021), and only then came to the second page, which bob held while he waited
// for the counter. Whichever comes first, the other waits for it and both get through. The trash of a space settles page
// after page; the uses of the second page were locked after the copies into the uses of the first.
func TestSettlingUsesAndAWriterOfOneOfThemInBothOrders(t *testing.T) {
	for _, order := range []string{"the writer first", "the deletion first", "the writer before a trash", "the trash first"} {
		t.Run(order, func(t *testing.T) {
			trash := strings.HasSuffix(order, "trash") || order == "the trash first"
			writerFirst := strings.HasPrefix(order, "the writer")
			db, ctx := setup(t)
			space, _ := db.CreateCollection(ctx, anna, "Space", "")
			other, _ := db.CreateCollection(ctx, anna, "Other", "")
			if err := db.SetGrant(ctx, other.ID, admin, ToPerson, bob.ID, RoleEdit); err != nil {
				t.Fatal(err)
			}
			// Two pages with a thing in use (one page for a deletion of a block, two for the trash) and two that use
			// them, each in the order of their IDs: settling goes in that order.
			sorted := func(a, b Object) (Object, Object) {
				if a.ID > b.ID {
					return b, a
				}
				return a, b
			}
			first, _ := db.CreatePage(ctx, anna, "First", space.ID)
			second, _ := db.CreatePage(ctx, anna, "Second", space.ID)
			first, second = sorted(first, second)
			u1, _ := db.CreatePage(ctx, anna, "Uses one", other.ID)
			u2, _ := db.CreatePage(ctx, anna, "Uses two", other.ID)
			u1, u2 = sorted(u1, u2)
			used, err := db.AddBlock(ctx, first.ID, anna.ID, "", "The step.")
			if err != nil {
				t.Fatal(err)
			}
			at := []Address{{Object: first.ID, Block: used.ID}, {Object: first.ID, Block: used.ID}}
			if trash {
				more, err := db.AddBlock(ctx, second.ID, anna.ID, "", "The other step.")
				if err != nil {
					t.Fatal(err)
				}
				at[1] = Address{Object: second.ID, Block: more.ID}
			}
			var bobs Block
			for i, p := range []Object{u1, u2} {
				b, err := db.AddBlock(ctx, p.ID, anna.ID, "", `::embed{ref="`+at[i].String()+`"}`)
				if err != nil {
					t.Fatal(err)
				}
				bobs = b
			}
			copies := map[string]Way{"*": {Way: WayCopies}}
			settle, edit := make(chan error, 1), make(chan error, 1)
			startSettle := func() {
				go func() {
					if trash {
						settle <- db.DeleteWays(ctx, space.ID, anna.ID, copies)
						return
					}
					settle <- db.DeleteBlockWays(ctx, first.ID, used.ID, anna.ID, copies)
				}()
			}
			startEdit := func() {
				go func() {
					_, err := db.EditBlock(ctx, u2.ID, bobs.ID, bob.ID, "Bob's own words.")
					edit <- err
				}()
			}
			held := begin(t, db)
			if writerFirst {
				// bob's edit locks the second page of uses and waits for its space, which the test holds; settling then
				// comes to that page while bob holds it.
				if _, err := held.Exec(inMain(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", other.ID); err != nil {
					t.Fatal(err)
				}
				startEdit()
				untilWaiting(t, db, 1, edit)
				startSettle()
				untilWaiting(t, db, 2, edit, settle)
			} else {
				// Settling wrote the copy into the first page of uses, holding the counter of the storage now, and waits to
				// keep its references, rows the test holds; bob's edit then comes to the second page of uses.
				if _, err := held.Exec(inMain(), "SELECT 1 FROM refs WHERE page = $1 FOR UPDATE", u1.ID); err != nil {
					t.Fatal(err)
				}
				startSettle()
				untilWaiting(t, db, 1, settle)
				startEdit()
				untilWaiting(t, db, 2, edit, settle)
			}
			if err := held.Rollback(inMain()); err != nil {
				t.Fatal(err)
			}
			for what, done := range map[string]chan error{"settling": settle, "bob's edit": edit} {
				select {
				case err := <-done:
					if err != nil {
						t.Errorf("%s: %v", what, err)
					}
				case <-time.After(30 * time.Second):
					t.Fatalf("%s does not end", what)
				}
			}
			if got := pageText(t, db, u1.ID, anna.ID); len(got) != 1 || strings.Contains(got[0], "::embed") || !strings.Contains(got[0], "The step.") {
				t.Errorf("the first page of uses: %q, want a copy of the step", got)
			}
		})
	}
}

// TestAPageThatCameToEmbedWhileSettlingIsNotWaitedFor: Late came to embed what goes after settling had locked the pages
// of its uses, and someone holds Late when settling comes to write the copy there. Settling does not wait for it (it may
// hold the counter of the storage by then, T-198): the deletion answers ErrTryAgain and keeps nothing. The trash of a
// space locked the pages of all its uses at first and does not lock them again while it settles page after page.
func TestAPageThatCameToEmbedWhileSettlingIsNotWaitedFor(t *testing.T) {
	for _, what := range []string{"a block", "a space"} {
		t.Run(what, func(t *testing.T) {
			lateComer(t, what == "a space")
		})
	}
}

func lateComer(t *testing.T, trash bool) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	other, _ := db.CreateCollection(ctx, anna, "Other", "")
	page, _ := db.CreatePage(ctx, anna, "Page", space.ID)
	early, _ := db.CreatePage(ctx, anna, "Early", other.ID)
	late, _ := db.CreatePage(ctx, anna, "Late", other.ID)
	used, err := db.AddBlock(ctx, page.ID, anna.ID, "", "The step.")
	if err != nil {
		t.Fatal(err)
	}
	embed := `::embed{ref="` + Address{Object: page.ID, Block: used.ID}.String() + `"}`
	lateAt := Address{Object: page.ID, Block: used.ID}
	if _, err := db.AddBlock(ctx, early.ID, anna.ID, "", embed); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddBlock(ctx, late.ID, anna.ID, "", `::embed{ref="`+lateAt.String()+`"}`); err != nil {
		t.Fatal(err)
	}
	// Late's reference is not there yet when the deletion begins, and it waits for Early, which the test holds.
	if _, err := db.pool.Exec(ctx, "DELETE FROM refs WHERE page = $1", late.ID); err != nil {
		t.Fatal(err)
	}
	holdEarly := begin(t, db)
	if _, err := holdEarly.Exec(inMain(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", early.ID); err != nil {
		t.Fatal(err)
	}
	deleted := make(chan error, 1)
	copies := map[string]Way{"*": {Way: WayCopies}}
	go func() {
		if trash {
			deleted <- db.DeleteWays(ctx, space.ID, anna.ID, copies)
			return
		}
		deleted <- db.DeleteBlockWays(ctx, page.ID, used.ID, anna.ID, copies)
	}()
	untilWaiting(t, db, 1, deleted)
	// Meanwhile Late comes to embed it, and someone holds Late.
	if _, err := db.pool.Exec(ctx, "INSERT INTO refs (page, block, target, target_block) SELECT page, id, $2, $3 FROM blocks WHERE page = $1",
		late.ID, lateAt.Object, lateAt.Block); err != nil {
		t.Fatal(err)
	}
	holdLate := begin(t, db)
	if _, err := holdLate.Exec(inMain(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", late.ID); err != nil {
		t.Fatal(err)
	}
	if err := holdEarly.Rollback(inMain()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-deleted:
		if !errors.Is(err, ErrTryAgain) {
			t.Errorf("the deletion: %v, want %v", err, ErrTryAgain)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the deletion waits for the page held")
	}
	if err := holdLate.Rollback(inMain()); err != nil {
		t.Fatal(err)
	}
	if got := pageText(t, db, early.ID, anna.ID); len(got) != 1 || !strings.Contains(got[0], embed) {
		t.Errorf("Early: %q, want its embedding as it was", got)
	}
	if got := pageText(t, db, page.ID, anna.ID); len(got) != 1 || !strings.HasSuffix(got[0], ":The step.") {
		t.Errorf("the page: %q, want the block still there", got)
	}
}
