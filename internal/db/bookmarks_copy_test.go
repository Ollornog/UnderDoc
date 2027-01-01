// SPDX-License-Identifier: MIT

package db

import "testing"

// TestADuplicatedBookmarkKeepsItsAddress (B-49): Duplicate in the tree copies a bookmark with its address and what
// was said of it, also inside a copied folder; a copy without an address was a bookmark that leads nowhere.
func TestADuplicatedBookmarkKeepsItsAddress(t *testing.T) {
	bookmarksOn(t)
	db := open(t)
	ctx := inMain()
	team, _ := db.createShared(ctx, anna, "Team")
	folder, err := db.CreateFolder(ctx, anna, "Links", team.ID)
	if err != nil {
		t.Fatal(err)
	}
	b, err := db.CreateBookmark(ctx, anna, folder.ID, "UnderDoc", "https://underdoc.example.com/", "the wiki", nil)
	if err != nil {
		t.Fatal(err)
	}
	same := func(what, id string) {
		t.Helper()
		got, err := db.BookmarkOf(ctx, id, bob.ID)
		if err != nil || got.URL != b.URL || got.Note != "the wiki" {
			t.Errorf("%s: %+v %v", what, got, err)
		}
	}
	made, err := db.Copy(ctx, b.ID, bob.ID, team.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	same("the copy", made.ID)
	again, err := db.Copy(ctx, folder.ID, bob.ID, team.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	kids, _ := db.Children(ctx, again.ID, bob.ID)
	if len(kids) != 1 {
		t.Fatalf("the bookmark is copied with its folder: %+v", kids)
	}
	same("the copy in the copied folder", kids[0].ID)
	if _, err := db.EditBookmark(ctx, made.ID, bob.ID, "https://other.example.com/", ""); err != nil {
		t.Fatal(err)
	}
	same("the original after the copy changed", b.ID)
}
