// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/bookmarks"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

func bookmarksOn(t *testing.T) {
	t.Helper()
	if err := AddKinds(KindBookmark); err != nil {
		t.Fatal(err)
	}
}

// A bookmark is an object of the tree with its address: it is read and changed by whoever may, holds nothing, and its
// address is a plain web link, also where a caller forgot to check it.
func TestABookmarkHoldsItsAddress(t *testing.T) {
	bookmarksOn(t)
	db := open(t)
	ctx := inMain()
	team, err := db.CreateCollection(ctx, anna, "Team", "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := db.CreateBookmark(ctx, anna, team.ID, "UnderDoc", "https://underdoc.example.com/", "the wiki", []string{"wiki"})
	if err != nil || b.Kind != KindBookmark || b.URL != "https://underdoc.example.com/" {
		t.Fatalf("%+v, %v", b, err)
	}
	got, err := db.BookmarkOf(ctx, b.ID, anna.ID)
	if err != nil || got.URL != b.URL || got.Note != "the wiki" || !slices.Equal(got.Tags, []string{"wiki"}) {
		t.Fatalf("%+v, %v", got, err)
	}
	if _, err := db.BookmarkOf(ctx, b.ID, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob reads anna's bookmark: %v", err)
	}
	if _, err := db.EditBookmark(ctx, b.ID, bob.ID, "https://evil.example.com/", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob changes it: %v", err)
	}
	if got, err := db.EditBookmark(ctx, b.ID, anna.ID, "https://docs.example.com/", "moved"); err != nil || got.URL != "https://docs.example.com/" {
		t.Fatalf("%+v, %v", got, err)
	}
	if got, _ := db.BookmarkOf(ctx, b.ID, anna.ID); got.URL != "https://docs.example.com/" || got.Note != "moved" {
		t.Fatalf("after the change %+v", got)
	}
	for _, u := range []string{"javascript:alert(1)", "ftp://files.example.com/", ""} {
		if _, err := db.CreateBookmark(ctx, anna, team.ID, "Bad", u, "", nil); !errors.Is(err, ErrBookmarkURL) {
			t.Errorf("%q: %v", u, err)
		}
		if _, err := db.EditBookmark(ctx, b.ID, anna.ID, u, ""); !errors.Is(err, ErrBookmarkURL) {
			t.Errorf("edit to %q: %v", u, err)
		}
	}
	// The table itself refuses another scheme.
	if _, err := db.pool.Exec(ctx, `UPDATE bookmarks SET url = 'javascript:alert(1)' WHERE object = $1`, b.ID); err == nil {
		t.Error("the table takes a script as an address")
	}
	if _, err := db.CreateBookmark(ctx, anna, b.ID, "Inside", "https://in.example.com/", "", nil); !errors.Is(err, ErrPlace) {
		t.Errorf("a bookmark inside a bookmark: %v", err)
	}
	line, err := db.CreateDivider(ctx, anna, KindLine, team.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateBookmark(ctx, anna, line.ID, "Inside", "https://in.example.com/", "", nil); !errors.Is(err, ErrPlace) {
		t.Errorf("a bookmark inside a line: %v", err)
	}
	// Who reads it changes nothing of it.
	if err := db.SetGrant(ctx, team.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if _, err := db.EditBookmark(ctx, b.ID, bob.ID, "https://evil.example.com/", ""); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("a reader changes it: %v", err)
	}
	// New of the workspace makes one without an address, which it gets when it is first edited.
	empty, err := db.CreateObject(ctx, anna, KindBookmark, "Later", team.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := db.BookmarkOf(ctx, empty.ID, anna.ID); err != nil || got.URL != "" {
		t.Fatalf("%+v, %v", got, err)
	}
	if got, err := db.EditBookmark(ctx, empty.ID, anna.ID, "https://later.example.com/", ""); err != nil || got.URL != "https://later.example.com/" {
		t.Fatalf("%+v, %v", got, err)
	}
	// A page is no bookmark.
	page, _ := db.CreatePage(ctx, anna, "Page", team.ID)
	if _, err := db.BookmarkOf(ctx, page.ID, anna.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a page as a bookmark: %v", err)
	}
	// The trash keeps the address, deleting the object for good takes it with it.
	if err := db.Delete(ctx, b.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if known, _ := db.KnownBookmarks(ctx, anna.ID); known["https://docs.example.com/"] {
		t.Error("a bookmark in the trash is known")
	}
	if _, err := db.pool.Exec(ctx, `DELETE FROM objects WHERE id = $1`, b.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.pool.QueryRow(ctx, `SELECT count(*) FROM bookmarks WHERE object = $1`, b.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d rows after the deletion, %v", n, err)
	}
}

// An import of a file of a browser makes one folder under the place with its folders and bookmarks; what the person
// reads already as a bookmark, or what came earlier in the file, is left out; a bookmark of someone else that the person
// does not see is not told.
func TestAnImportOfBookmarksSkipsWhatIsKnown(t *testing.T) {
	bookmarksOn(t)
	db := open(t)
	ctx := inMain()
	team, _ := db.CreateCollection(ctx, anna, "Team", "")
	if _, err := db.CreateBookmark(ctx, anna, team.ID, "Known", "https://known.example.com/", "", nil); err != nil {
		t.Fatal(err)
	}
	bobs, _ := db.CreateCollection(ctx, bob, "Bob's", "")
	if _, err := db.CreateBookmark(ctx, bob, bobs.ID, "Bob's", "https://bob.example.com/", "", nil); err != nil {
		t.Fatal(err)
	}
	added := time.Date(2020, 5, 1, 0, 0, 0, 0, time.UTC)
	nodes := []bookmarks.Node{
		{Title: "Dev", Children: []bookmarks.Node{
			{Title: "Go", URL: "https://go.example.com/", Tags: []string{"go"}, Description: "the language", Added: added},
			{Title: "Known again", URL: "https://known.example.com#top"},
		}},
		{Title: "Go twice", URL: "https://go.example.com"},
		{Title: "Bob's too", URL: "https://bob.example.com/"},
	}
	got, err := db.ImportBookmarks(ctx, anna.ID, team.ID, "From the browser", nodes)
	if err != nil {
		t.Fatal(err)
	}
	if got.Folders != 1 || got.Bookmarks != 2 || got.Known != 2 || got.Top.Kind != KindFolder || got.Top.Parent != team.ID {
		t.Fatalf("%+v", got)
	}
	kids, err := db.Children(ctx, got.Top.ID, anna.ID)
	if err != nil || len(kids) != 2 || kids[0].Title != "Dev" || kids[1].Title != "Bob's too" {
		t.Fatalf("%+v, %v", kids, err)
	}
	dev, _ := db.Children(ctx, kids[0].ID, anna.ID)
	if len(dev) != 1 {
		t.Fatalf("%+v", dev)
	}
	goes, err := db.BookmarkOf(ctx, dev[0].ID, anna.ID)
	if err != nil || goes.URL != "https://go.example.com/" || goes.Note != "the language" || !goes.Added.Equal(added) || !slices.Equal(goes.Tags, []string{"go"}) {
		t.Fatalf("%+v, %v", goes, err)
	}
}

// Only who may create in the place imports there, never an agent, and never into another tenant or into what holds
// nothing; a refused import makes nothing.
func TestAnImportOfBookmarksNeedsTheRightToCreate(t *testing.T) {
	bookmarksOn(t)
	db := open(t)
	ctx := inMain()
	team, _ := db.CreateCollection(ctx, anna, "Team", "")
	if err := db.SetGrant(ctx, team.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	b, _ := db.CreateBookmark(ctx, anna, team.ID, "A bookmark", "https://a.example.com/", "", nil)
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	one := []bookmarks.Node{{Title: "New", URL: "https://new.example.com/"}}
	for name, c := range map[string]struct {
		ctx          context.Context
		viewer, into string
		want         error
	}{
		"a reader of the place":    {asPerson(bob), bob.ID, team.ID, ErrNotAllowed},
		"the agent of the owner":   {asAgent(anna), anna.ID, team.ID, ErrAgent},
		"someone who sees nothing": {asPerson(carl), carl.ID, team.ID, ErrNotFound},
		"another tenant":           {tenant.With(context.Background(), "acme"), anna.ID, team.ID, ErrNotFound},
		"into a bookmark":          {asPerson(anna), anna.ID, b.ID, ErrPlace},
		"no account":               {inMain(), "", team.ID, ErrNotFound},
	} {
		if _, err := db.ImportBookmarks(c.ctx, c.viewer, c.into, "Import", one); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	known, err := db.KnownBookmarks(ctx, anna.ID)
	if err != nil || len(known) != 1 || !known["https://a.example.com/"] {
		t.Fatalf("a refused import made something: %v, %v", known, err)
	}
	if kids, _ := db.Children(ctx, team.ID, anna.ID); len(kids) != 1 {
		t.Fatalf("%+v", kids)
	}
	// The owner in a session does.
	if got, err := db.ImportBookmarks(asPerson(anna), anna.ID, team.ID, "Import", one); err != nil || got.Bookmarks != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
}

// A file as browsers write it comes in whole: a folder without a title gets one, a bookmark without one its address,
// control characters go, and of its tags only those that are none here.
func TestAFileOfABrowserComesInWhole(t *testing.T) {
	bookmarksOn(t)
	db := open(t)
	ctx := inMain()
	team, _ := db.CreateCollection(ctx, anna, "Team", "")
	file := "<!DOCTYPE NETSCAPE-Bookmark-file-1>\n<DL><p>\n" +
		"<DT><H3></H3>\n<DL><p>\n" +
		"<DT><A HREF=\"https://empty.example.com/\" TAGS=\"good,bad tag!,also-good\"></A>\n" +
		"<DT><A HREF=\"https://nul.example.com/\">A\x00B\x07C</A>\n<DD>said\x00 so\n" +
		"</DL><p>\n</DL><p>\n"
	nodes, skipped, err := bookmarks.Read(strings.NewReader(file))
	if err != nil || len(skipped) != 0 {
		t.Fatalf("%v, %v", skipped, err)
	}
	got, err := db.ImportBookmarks(ctx, anna.ID, team.ID, "Bar", nodes)
	if err != nil || got.Folders != 1 || got.Bookmarks != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
	kids, _ := db.Children(ctx, got.Top.ID, anna.ID)
	if len(kids) != 1 || kids[0].Title != bookmarks.UntitledFolder {
		t.Fatalf("%+v", kids)
	}
	inside, _ := db.Children(ctx, kids[0].ID, anna.ID)
	if len(inside) != 2 || inside[0].Title != "https://empty.example.com/" || !slices.Equal(inside[0].Tags, []string{"good", "also-good"}) || inside[1].Title != "ABC" {
		t.Fatalf("%+v", inside)
	}
	if b, _ := db.BookmarkOf(ctx, inside[1].ID, anna.ID); b.Note != "said so" {
		t.Fatalf("%q", b.Note)
	}
}
