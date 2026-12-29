// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestSearchTerms (T-63): a page keeps further spellings and abbreviations, apart from its other fields, and is found by
// them. Attack: bob may not set them on a page he only reads, nor find anna's private page by them; her agent may not
// set them in a reviewed place.
func TestSearchTerms(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	page, _ := db.CreatePage(ctx, anna, "Point of sale", team.ID)
	must(db.SetPageFields(ctx, page.ID, anna.ID, Fields{Status: "open"}))

	got := must(db.SetSearchTerms(ctx, page.ID, anna.ID, []string{" POS ", "pos", "", "Kassen  system", "K-42"}))
	if !reflect.DeepEqual(got, Fields{Status: "open", SearchTerms: []string{"POS", "Kassen system", "K-42"}}) {
		t.Errorf("set: %+v", got)
	}
	// The other fields are set without naming the terms: they stay.
	got = must(db.SetPageFields(ctx, page.ID, anna.ID, Fields{Category: "tools"}))
	if !reflect.DeepEqual(got, Fields{Category: "tools", SearchTerms: []string{"POS", "Kassen system", "K-42"}}) {
		t.Errorf("the fields without the terms: %+v", got)
	}
	many := make([]string, MaxSearchTerms+1)
	for i := range many {
		many[i] = strings.Repeat("a", i+1)
	}
	for name, terms := range map[string][]string{"two lines": {"a\nb"}, "too long": {strings.Repeat("x", 81)}, "too many": many, "a zero byte": {"a\x00"}} {
		if _, err := db.SetSearchTerms(ctx, page.ID, anna.ID, terms); !errors.Is(err, ErrFields) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := db.SetPageFields(ctx, page.ID, anna.ID, Fields{SearchTerms: terms}); !errors.Is(err, ErrFields) {
			t.Errorf("%s with the fields: %v", name, err)
		}
	}

	found := func(ctx context.Context, text, viewer string) int {
		t.Helper()
		return len(must(db.SearchTitles(ctx, text, viewer, nil, 10)))
	}
	if n := found(ctx, "kassen sys", anna.ID); n != 1 {
		t.Errorf("found by a term: %d", n)
	}
	docs := must(db.SearchSource().Docs(ctx, page.ID))
	if len(docs) == 0 || !reflect.DeepEqual(docs[0].Terms, []string{"POS", "Kassen system", "K-42"}) {
		t.Errorf("the records of the search: %+v", docs)
	}
	mine, _ := db.CreateCollection(ctx, anna, "Mine", "")
	private, _ := db.CreatePage(ctx, anna, "Private", mine.ID)
	must(db.SetSearchTerms(ctx, private.ID, anna.ID, []string{"salaries"}))
	if n := found(ctx, "salaries", bob.ID); n != 0 {
		t.Errorf("bob finds anna's private page by its terms: %d", n)
	}
	if _, err := db.SetSearchTerms(ctx, private.ID, bob.ID, []string{"x"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob sets terms of anna's private page: %v", err)
	}
	if err := db.SetGrant(ctx, team.ID, Actor{ID: anna.ID}, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetSearchTerms(ctx, page.ID, bob.ID, []string{"bob"}); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob sets terms of a page he reads: %v", err)
	}
	folder, _ := db.CreateFolder(ctx, anna, "Folder", team.ID)
	if _, err := db.SetSearchTerms(ctx, folder.ID, anna.ID, []string{"x"}); !errors.Is(err, ErrPlace) {
		t.Errorf("a folder has terms: %v", err)
	}
	if got := must(db.SetSearchTerms(ctx, page.ID, anna.ID, []string{})); !reflect.DeepEqual(got, Fields{Category: "tools"}) {
		t.Errorf("an empty list removes them: %+v", got)
	}
	must(db.SetSearchTerms(ctx, page.ID, anna.ID, []string{"POS"}))
	if got := must(db.SetPageFields(ctx, page.ID, anna.ID, Fields{SearchTerms: []string{}})); len(got.SearchTerms) != 0 {
		t.Errorf("an empty list with the fields removes them: %+v", got)
	}
}

// TestSearchTermsInAReviewedPlace (T-63, T-35, T-124): where changes are reviewed, the terms of an agent wait as a
// proposal; a person sets them, or accepts them.
func TestSearchTermsInAReviewedPlace(t *testing.T) {
	db, _ := setup(t)
	_, _, guide, _, _ := reviewedGuide(t, db)
	_, err := db.SetSearchTerms(asAgent(anna), guide.ID, anna.ID, []string{"restore"})
	id := proposed(t, err)[0]
	if f := must(db.PageFields(inMain(), guide.ID, anna.ID)); len(f.SearchTerms) != 0 {
		t.Errorf("and they are stored: %+v", f)
	}
	if p := proposalOf(t, db, guide.ID, anna.ID, id); p.Op != ProposeTerms || p.Value != "restore" || p.Stale {
		t.Errorf("the proposal of the terms: %+v", p)
	}
	// A person set others meanwhile: the proposal is stale.
	must(db.SetSearchTerms(asPerson(anna), guide.ID, anna.ID, []string{"backup"}))
	if _, err := db.AcceptProposal(asPerson(anna), id, anna.ID, 0, nil); !errors.Is(err, ErrProposalStale) {
		t.Errorf("accepting terms a person changed since: %v", err)
	}
	_, err = db.SetSearchTerms(asAgent(anna), guide.ID, anna.ID, []string{"restore"})
	if _, err := db.AcceptProposal(asPerson(anna), proposed(t, err)[0], anna.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if f := must(db.PageFields(inMain(), guide.ID, anna.ID)); !slices.Equal(f.SearchTerms, []string{"restore"}) {
		t.Errorf("accepted, the terms stand: %+v", f)
	}
	// The database refuses them on its own (UD035), so a door the application forgets cannot set them.
	if _, err := db.pool.Exec(asAgent(anna), `UPDATE objects SET fields = '{"search_terms": ["door"]}' WHERE id = $1`, guide.ID); !errors.Is(Refusal(err), ErrReviewed) {
		t.Errorf("the database lets an agent set terms in a reviewed place: %v", err)
	}
	if _, err := db.SetSearchTerms(asPerson(anna), guide.ID, anna.ID, []string{"restore"}); err != nil {
		t.Errorf("anna herself: %v", err)
	}
}
