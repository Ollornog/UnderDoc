// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/bookmarks"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// bookmarksBy returns the bookmarks a person reads by their titles, with their addresses.
func bookmarksBy(t *testing.T, database *db.DB, u account.User) map[string]db.Bookmark {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	objects, err := database.ObjectsOfKind(ctx, db.KindBookmark, u.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]db.Bookmark{}
	for _, o := range objects {
		b, err := database.BookmarkOf(ctx, o.ID, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		out[o.Title] = b
	}
	return out
}

// Bookmarks go through UnderDoc's own backup with their addresses, in a collection and in private notes alike, also
// where the restore gives their objects new IDs; the zip of the web carries none, and an address that is no plain web
// link does not come in.
func TestBookmarksThroughBackup(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	if err := db.AddKinds(db.KindBookmark); err != nil {
		t.Fatal(err)
	}
	first := open(t)
	team := shared(t, first, anna, "Team")
	added := time.Date(2019, 3, 4, 5, 6, 7, 0, time.UTC)
	b := must[db.Bookmark](t)(first.CreateBookmark(ctx, anna, team.ID, "Docs", "https://docs.example.com/a?b=c", "where it is written", []string{"docs"}))
	// The date of the browser is kept.
	if _, err := first.ImportBookmarks(ctx, anna.ID, team.ID, "From the browser",
		[]bookmarks.Node{{Title: "Dated", URL: "https://dated.example.com/", Added: added}}); err != nil {
		t.Fatal(err)
	}
	var notes db.Object
	mine, _ := first.Collections(ctx, anna.ID)
	for _, o := range mine {
		if o.Private && o.Owner == anna.ID {
			notes = o
		}
	}
	if notes.ID == "" {
		t.Fatal("anna has no private notes")
	}
	must[db.Bookmark](t)(first.CreateBookmark(ctx, anna, notes.ID, "Mine", "https://mine.example.com/", "", nil))
	before := bookmarksBy(t, first, anna)
	if len(before) != 3 || before["Docs"].URL != b.URL || !before["Dated"].Added.Equal(added) {
		t.Fatalf("before: %+v", before)
	}
	if zip := backupFS(t, first, false); zip["Team/"+BookmarksFile] != nil {
		t.Fatal("the web zip carries the addresses")
	}
	files := backupFS(t, first, true)
	if files["Team/"+BookmarksFile] == nil {
		t.Fatal("the backup carries no addresses")
	}
	second := open(t)
	for round := range 2 {
		// The second restore finds the IDs taken by the first and gives the objects new ones.
		restored, err := Restore(ctx, second, files, "anna")
		if err != nil {
			t.Fatal(err)
		}
		if round == 1 && len(restored.Renamed) == 0 {
			t.Fatal("the second restore renamed nothing")
		}
		objects, _ := second.ObjectsOfKind(ctx, db.KindBookmark, anna.ID, 100)
		if len(objects) != 3*(round+1) {
			t.Fatalf("round %d: %d bookmarks", round, len(objects))
		}
		for _, o := range objects {
			got, err := second.BookmarkOf(ctx, o.ID, anna.ID)
			want := before[o.Title]
			if err != nil || got.URL != want.URL || got.Note != want.Note || !got.Added.Equal(want.Added) || !slices.Equal(got.Tags, want.Tags) {
				t.Errorf("round %d, %s: %+v, %v; before %+v", round, o.Title, got, err, want)
			}
		}
	}

	// A script as an address stays out, and the bookmark comes without one.
	var found map[string]db.BookmarkOut
	if err := json.Unmarshal(files["Team/"+BookmarksFile].Data, &found); err != nil || len(found) != 2 {
		t.Fatalf("%v, %v", found, err)
	}
	found[b.ID] = db.BookmarkOut{URL: "javascript:alert(1)"}
	files["Team/"+BookmarksFile].Data, _ = json.Marshal(found)
	third := open(t)
	restored, err := Restore(ctx, third, files, "anna")
	if err != nil {
		t.Fatal(err)
	}
	if got := bookmarksBy(t, third, anna); got["Docs"].URL != "" || got["Mine"].URL != "https://mine.example.com/" {
		t.Fatalf("%+v", got)
	}
	if said := strings.Join(append(restored.Skipped, restored.Warnings...), "\n"); !strings.Contains(said, "Docs: its address was left out") {
		t.Fatalf("not named: %q", said)
	}
}
