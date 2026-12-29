// SPDX-License-Identifier: MIT

package db

import (
	"slices"
	"testing"
)

// TestSearchTitlesFiltersBeforeItsLimit (T-137): what a filter leaves out takes no place of the limit: more hidden than
// visible matches, the hidden ones newer and so first in the order, and the page is still full.
func TestSearchTitlesFiltersBeforeItsLimit(t *testing.T) {
	ctx := inMain()
	db := open(t)
	team, _ := db.createShared(ctx, anna, "Team")
	// A tree bob cannot see the top of, with one page of it shared with him.
	closed, _ := db.CreateCollection(ctx, anna, "Closed", "")
	page := func(title, parent string) string {
		t.Helper()
		p, err := db.CreatePage(ctx, anna, title, parent)
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	var shown, hidden []string
	for range 2 {
		shown = append(shown, page("Pumpe", team.ID))
	}
	for range 3 {
		id := page("Pumpe", closed.ID)
		if err := db.SetGrant(ctx, id, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleRead); err != nil {
			t.Fatal(err)
		}
		hidden = append(hidden, id)
	}
	found := func(f TitleFilter) []string {
		t.Helper()
		hits, err := db.SearchTitles(ctx, "Pumpe", bob.ID, nil, 2, f)
		if err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, h := range hits {
			ids = append(ids, h.Object.ID)
		}
		slices.Sort(ids)
		return ids
	}
	slices.Sort(shown)
	if got := found(TitleFilter{}); slices.ContainsFunc(got, func(id string) bool { return slices.Contains(shown, id) }) {
		t.Fatalf("the hidden pages are the newer ones and come first: %v", got)
	}
	if _, err := db.Object(ctx, closed.ID, bob.ID); err == nil {
		t.Fatal("bob must not see the top of the closed tree")
	}
	if got := found(TitleFilter{NotTops: []string{closed.ID}}); !slices.Equal(got, shown) {
		t.Errorf("without the closed tree, whose top bob does not see: %v, want %v", got, shown)
	}
	if got := found(TitleFilter{Only: shown}); !slices.Equal(got, shown) {
		t.Errorf("limited to the pages of the team: %v, want %v", got, shown)
	}
	if got := found(TitleFilter{Only: []string{}}); len(got) != 0 {
		t.Errorf("limited to no object: %v", got)
	}
	if got := found(TitleFilter{NotKinds: []string{KindPage}}); len(got) != 0 {
		t.Errorf("without pages: %v (hidden %v)", got, hidden)
	}
}
