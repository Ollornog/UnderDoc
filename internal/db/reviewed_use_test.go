// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"testing"
)

// TestAnAgentIsRefusedAMoveThatRewritesAReviewedPage (B-89): moving a block rewrites its address where it is embedded;
// an agent is told that a reviewed place holds one, and nothing moves.
func TestAnAgentIsRefusedAMoveThatRewritesAReviewedPage(t *testing.T) {
	db, ctx := setup(t)
	space, src, _, second := source(t, db, ctx)
	embed := `::embed{ref="` + src.ID + "#" + second.ID + `"}`
	checked, err := db.CreateCollection(ctx, anna, "Checked", "")
	if err != nil {
		t.Fatal(err)
	}
	page, err := db.CreatePage(ctx, anna, "E", checked.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddBlock(ctx, page.ID, anna.ID, "", embed); err != nil {
		t.Fatal(err)
	}
	if err := db.SetReviewed(asPerson(anna), checked.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	target, err := db.CreatePage(ctx, anna, "Target", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.MoveBlockTo(asAgent(anna), src.ID, second.ID, anna.ID, target.ID, ""); !errors.Is(err, ErrReviewedUse) {
		t.Fatalf("want ErrReviewedUse, got %v", err)
	}
	var stayed int
	if err := asOwner(t, db).QueryRow(context.Background(), "SELECT count(*) FROM blocks WHERE page = $1 AND id = $2", src.ID, second.ID).Scan(&stayed); err != nil || stayed != 1 {
		t.Errorf("want the block where it was, got %d %v", stayed, err)
	}
}

// TestAnAgentMovesToANewMasterPastAnArchivedReviewedPage (B-88): an archived page keeps its text, so the address in it
// is not rewritten and its reviewed place is no reason to refuse.
func TestAnAgentMovesToANewMasterPastAnArchivedReviewedPage(t *testing.T) {
	db, ctx := setup(t)
	_, src, _, second := source(t, db, ctx)
	embed := `::embed{ref="` + src.ID + "#" + second.ID + `"}`
	plain := embedding(t, db, ctx, anna, src.ID+"#"+second.ID)
	old, err := db.CreateCollection(ctx, anna, "Old", "")
	if err != nil {
		t.Fatal(err)
	}
	page, err := db.CreatePage(ctx, anna, "E", old.ID)
	if err != nil {
		t.Fatal(err)
	}
	at, err := db.AddBlock(ctx, page.ID, anna.ID, "", embed)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetReviewed(asPerson(anna), old.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetArchived(asPerson(anna), old.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	var block string
	if err := asOwner(t, db).QueryRow(context.Background(), "SELECT id FROM blocks WHERE page = $1", plain.ID).Scan(&block); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteBlockWays(asAgent(anna), src.ID, second.ID, anna.ID, map[string]Way{"*": {Way: WayMaster, Master: plain.ID + "#" + block}}); err != nil {
		t.Fatal(err)
	}
	var there string
	if err := asOwner(t, db).QueryRow(context.Background(), "SELECT body FROM blocks WHERE page = $1 AND id = $2", page.ID, at.ID).Scan(&there); err != nil || there != embed {
		t.Errorf("the archived page: %q %v", there, err)
	}
}

// TestAnAgentIsRefusedWaysThatWriteIntoAReviewedPlace (B-88): a copy or a new master in a reviewed place is a change
// there, which waits for a person, and this one cannot wait: the original would be gone while it does. The agent is
// told why, and nothing changes; a new master elsewhere that would only repoint an address there is refused too. Ways
// that write nothing there are not.
func TestAnAgentIsRefusedWaysThatWriteIntoAReviewedPlace(t *testing.T) {
	for _, c := range []struct {
		name string
		way  string
		// master is the use that becomes the new master: "reviewed" or "plain".
		master string
		want   error
	}{
		{"a copy there", WayCopies, "", ErrReviewedUse},
		{"the new master there", WayMaster, "reviewed", ErrReviewedUse},
		{"the new master elsewhere, an address there", WayMaster, "plain", ErrReviewedUse},
		{"everywhere", WayEverywhere, "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			db, ctx := setup(t)
			_, src, _, second := source(t, db, ctx)
			embed := `::embed{ref="` + src.ID + "#" + second.ID + `"}`
			plain := embedding(t, db, ctx, anna, src.ID+"#"+second.ID)
			checked, err := db.CreateCollection(ctx, anna, "Checked", "")
			if err != nil {
				t.Fatal(err)
			}
			page, err := db.CreatePage(ctx, anna, "E", checked.ID)
			if err != nil {
				t.Fatal(err)
			}
			at, err := db.AddBlock(ctx, page.ID, anna.ID, "", embed)
			if err != nil {
				t.Fatal(err)
			}
			if err := db.SetReviewed(asPerson(anna), checked.ID, Actor{ID: anna.ID}, true); err != nil {
				t.Fatal(err)
			}
			w := Way{Way: c.way}
			switch c.master {
			case "reviewed":
				w.Master = page.ID + "#" + at.ID
			case "plain":
				var block string
				if err := asOwner(t, db).QueryRow(context.Background(), "SELECT id FROM blocks WHERE page = $1", plain.ID).Scan(&block); err != nil {
					t.Fatal(err)
				}
				w.Master = plain.ID + "#" + block
			}
			err = db.DeleteBlockWays(asAgent(anna), src.ID, second.ID, anna.ID, map[string]Way{"*": w})
			if !errors.Is(err, c.want) {
				t.Fatalf("want %v, got %v", c.want, err)
			}
			if c.want == nil {
				return
			}
			if !errors.Is(err, ErrNotAllowed) {
				t.Errorf("a refusal answers 403: %v", err)
			}
			var left, there string
			if err := asOwner(t, db).QueryRow(context.Background(), "SELECT (SELECT body FROM blocks WHERE page = $1 AND id = $2), (SELECT body FROM blocks WHERE page = $3 AND id = $4)",
				src.ID, second.ID, page.ID, at.ID).Scan(&left, &there); err != nil || left != second.Body || there != embed {
				t.Errorf("want nothing changed, got %q and %q (%v)", left, there, err)
			}
		})
	}
}
