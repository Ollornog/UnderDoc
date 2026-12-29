// SPDX-License-Identifier: MIT

package db

import (
	"slices"
	"strings"
	"testing"
)

// A change of the tags of a file alone queues it for the search service, and its records carry them (T-101): the search
// service finds a file by a tag as soon as it is set, and no longer once it is taken off.
func TestTheTagsOfAFileReachTheSearchService(t *testing.T) {
	ctx := inMain()
	db := open(t)
	if err := db.EnsureRoots(ctx, anna, true, "admins"); err != nil {
		t.Fatal(err)
	}
	file := upload(t, db, anna.ID, UploadTarget{Parent: rootOfRole(t, db, anna.ID, RootUser).ID}, "offer.pdf", 10, strings.Repeat("a", 64)).File.ID
	claimAll(t, db)
	for _, tags := range [][]string{{"roofing"}, {}} {
		if _, err := db.SetTags(ctx, file, anna.ID, tags); err != nil {
			t.Fatal(err)
		}
		if got := claimAll(t, db); !slices.Contains(got, file) {
			t.Errorf("tags %v do not queue the file: %v", tags, got)
		}
		docs, err := db.SearchSource().Docs(ctx, file)
		if err != nil || len(docs) == 0 {
			t.Fatalf("%v %v", docs, err)
		}
		for _, d := range docs {
			if !slices.Equal(d.Tags, tags) {
				t.Errorf("the record carries %v, want %v", d.Tags, tags)
			}
		}
	}
}

// The titles the database searches without a search service hold a file for its readers only (T-101).
func TestTheTitlesOfFilesAreForTheirReaders(t *testing.T) {
	ctx := inMain()
	db := open(t)
	if err := db.EnsureRoots(ctx, anna, true, "admins"); err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureRoots(ctx, bob, false, "admins"); err != nil {
		t.Fatal(err)
	}
	file := upload(t, db, anna.ID, UploadTarget{Parent: rootOfRole(t, db, anna.ID, RootUser).ID}, "offer.pdf", 10, strings.Repeat("a", 64)).File.ID
	if _, err := db.SetTags(ctx, file, anna.ID, []string{"roofing"}); err != nil {
		t.Fatal(err)
	}
	for viewer, want := range map[string]int{anna.ID: 1, bob.ID: 0} {
		for _, text := range []string{"", "offer"} {
			hits, err := db.SearchTitles(ctx, text, viewer, []string{"roofing"}, 10)
			if err != nil || len(hits) != want {
				t.Errorf("%s finds %d files by %q and the tag, want %d (%v)", viewer, len(hits), text, want, err)
			}
		}
	}
}
