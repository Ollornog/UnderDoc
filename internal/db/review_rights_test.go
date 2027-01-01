// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"strings"
	"testing"
)

// TestAMoveByATakingBackIsToldAsByItsPerson (B-83): who is told of a move depends on what the person may write, not on
// what the review lets them do: the owner of a page in a place of agents is told, though the person holds a right there.
func TestAMoveByATakingBackIsToldAsByItsPerson(t *testing.T) {
	db, ctx := setup(t)
	space, src, _, _ := source(t, db, ctx)
	added, err := db.AddBlock(asAgent(anna), src.ID, anna.ID, "", "agent text")
	if err != nil {
		t.Fatal(err)
	}
	ref := src.ID + "#" + added.ID
	bots := embedding(t, db, ctx, bob, ref)
	if err := db.SetGrant(ctx, bots.Parent, Actor{ID: bob.ID}, ToPerson, anna.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWriting(asPerson(bob), bots.Parent, Actor{ID: bob.ID}, WritingAgents); err != nil {
		t.Fatal(err)
	}
	master, err := db.CreatePage(ctx, anna, "Master", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	at, err := db.AddBlock(ctx, master.ID, anna.ID, "", `::embed{ref="`+ref+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := db.AIChanges(asPerson(anna), src.ID, anna.ID)
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes: %+v %v", changes, err)
	}
	ways := map[string]Way{"*": {Way: WayMaster, Master: master.ID + "#" + at.ID}}
	if err := db.TakeBack(asPerson(anna), src.ID, added.ID, anna.ID, changes[0].Head, ways); err != nil {
		t.Fatal(err)
	}
	if got := hintsOf(t, db, bob); len(got) != 1 || got[0].Kind != "moved" || got[0].Page != bots.ID {
		t.Errorf("bob: want to be told of the move, got %+v", got)
	}
}

// TestAcceptingWritesItsWaysWhereOnlyAgentsWrite (B-87, ADR-45): accepting a proposal is a review, and what its ways
// write, copies or the new master, holds the rights of the person and not the mode of the place, wherever the use is.
func TestAcceptingWritesItsWaysWhereOnlyAgentsWrite(t *testing.T) {
	for _, way := range []string{WayCopies, WayMaster} {
		for _, where := range []string{"the same page", "a page beside it", "another area"} {
			t.Run(way+" on "+where, func(t *testing.T) {
				db, ctx := setup(t)
				space, src, _, second := source(t, db, ctx)
				use, area := src, space
				var err error
				switch where {
				case "a page beside it":
					use, err = db.CreatePage(ctx, anna, "E", space.ID)
				case "another area":
					if area, err = db.CreateCollection(ctx, anna, "Bots", ""); err == nil {
						use, err = db.CreatePage(ctx, anna, "E", area.ID)
					}
				}
				if err != nil {
					t.Fatal(err)
				}
				at, err := db.AddBlock(ctx, use.ID, anna.ID, "", `::embed{ref="`+src.ID+"#"+second.ID+`"}`)
				if err != nil {
					t.Fatal(err)
				}
				if err := db.SetReviewed(asPerson(anna), space.ID, Actor{ID: anna.ID}, true); err != nil {
					t.Fatal(err)
				}
				for _, id := range []string{space.ID, area.ID} {
					if err := db.SetWriting(asPerson(anna), id, Actor{ID: anna.ID}, WritingAgents); err != nil {
						t.Fatal(err)
					}
				}
				if err := db.DeleteBlock(asAgent(anna), src.ID, second.ID, anna.ID); !IsProposed(err) {
					t.Fatalf("want a proposal, got %v", err)
				}
				list, err := db.Proposals(asPerson(anna), src.ID, anna.ID)
				if err != nil || len(list) != 1 {
					t.Fatalf("proposals: %+v %v", list, err)
				}
				w := Way{Way: way}
				if way == WayMaster {
					w.Master = use.ID + "#" + at.ID
				}
				if _, err := db.AcceptProposal(asPerson(anna), list[0].ID, anna.ID, list[0].Version, map[string]Way{"*": w}); err != nil {
					t.Fatal(err)
				}
				var body string
				if err := asOwner(t, db).QueryRow(context.Background(), "SELECT body FROM blocks WHERE page = $1 AND id = $2", use.ID, at.ID).Scan(&body); err != nil {
					t.Fatal(err)
				}
				if body != second.Body {
					t.Errorf("want %q written where it was used, got %q", second.Body, body)
				}
			})
		}
	}
}

// TestAcceptingAMoveTellsNoOwnerWhosePageTheReviewMayWrite (B-89, ADR-22): accepting is a review, so the person may
// write the page of an owner also where only agents write, and that owner gets no notice of the move.
func TestAcceptingAMoveTellsNoOwnerWhosePageTheReviewMayWrite(t *testing.T) {
	db, ctx := setup(t)
	space, src, _, second := source(t, db, ctx)
	theirs := embedding(t, db, ctx, bob, src.ID+"#"+second.ID)
	if err := db.SetGrant(ctx, theirs.Parent, Actor{ID: bob.ID}, ToPerson, anna.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWriting(asPerson(bob), theirs.Parent, Actor{ID: bob.ID}, WritingAgents); err != nil {
		t.Fatal(err)
	}
	if err := db.SetReviewed(asPerson(anna), space.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	target, err := db.CreatePage(ctx, anna, "Target", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.MoveBlockTo(asAgent(anna), src.ID, second.ID, anna.ID, target.ID, ""); !IsProposed(err) {
		t.Fatalf("want a proposal, got %v", err)
	}
	list, err := db.Proposals(asPerson(anna), src.ID, anna.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("proposals: %+v %v", list, err)
	}
	if _, err := db.AcceptProposal(asPerson(anna), list[0].ID, anna.ID, list[0].Version, nil); err != nil {
		t.Fatal(err)
	}
	var body string
	if err := asOwner(t, db).QueryRow(context.Background(), "SELECT body FROM blocks WHERE page = $1", theirs.ID).Scan(&body); err != nil || !strings.Contains(body, target.ID) {
		t.Fatalf("want the address rewritten, got %q %v", body, err)
	}
	if got := hintsOf(t, db, bob); len(got) != 0 {
		t.Errorf("bob: want no notice, got %+v", got)
	}
}

// TestTakingBackWritesNowhereItsPersonMayNot (B-83): a review lets a person act where only agents write, on what they
// review; the copies or the new master its ways write into other pages are judged as the person's own writing.
func TestTakingBackWritesNowhereItsPersonMayNot(t *testing.T) {
	for _, c := range []struct {
		name string
		way  func(use string) Way
		want error
	}{
		{"copies", func(string) Way { return Way{Way: WayCopies} }, nil},
		{"a new master", func(use string) Way { return Way{Way: WayMaster, Master: use} }, ErrWay},
	} {
		t.Run(c.name, func(t *testing.T) {
			db, ctx := setup(t)
			_, src, _, _ := source(t, db, ctx)
			added, err := db.AddBlock(asAgent(anna), src.ID, anna.ID, "", "agent text")
			if err != nil {
				t.Fatal(err)
			}
			bots, err := db.CreateCollection(ctx, anna, "Bots", "")
			if err != nil {
				t.Fatal(err)
			}
			page, err := db.CreatePage(ctx, anna, "E", bots.ID)
			if err != nil {
				t.Fatal(err)
			}
			embed := `::embed{ref="` + src.ID + "#" + added.ID + `"}`
			at, err := db.AddBlock(ctx, page.ID, anna.ID, "", embed)
			if err != nil {
				t.Fatal(err)
			}
			if err := db.SetWriting(asPerson(anna), bots.ID, Actor{ID: anna.ID}, WritingAgents); err != nil {
				t.Fatal(err)
			}
			changes, err := db.AIChanges(asPerson(anna), src.ID, anna.ID)
			if err != nil || len(changes) != 1 {
				t.Fatalf("changes: %+v %v", changes, err)
			}
			err = db.TakeBack(asPerson(anna), src.ID, added.ID, anna.ID, changes[0].Head, map[string]Way{"*": c.way(page.ID + "#" + at.ID)})
			if err != c.want {
				t.Errorf("want %v, got %v", c.want, err)
			}
			var body string
			if err := asOwner(t, db).QueryRow(context.Background(), "SELECT body FROM blocks WHERE page = $1 AND id = $2", page.ID, at.ID).Scan(&body); err != nil {
				t.Fatal(err)
			}
			if body != embed {
				t.Errorf("a page only agents write holds %q", body)
			}
		})
	}
}
