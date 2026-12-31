// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// refsWorld is a space of customers and cases (T-195): two customers and a region, cases by year, each naming its
// customer by a reference field, one bob may not read, one in the trash, one in a folder bob may not read.
type refsWorld struct {
	team, customers, cases, closed          Object
	alpha, beta, region                     Object
	old, recent, newest, hidden, gone, shut Object
}

func makeRefsWorld(t *testing.T, db *DB, ctx context.Context) refsWorld {
	t.Helper()
	var w refsWorld
	w.team, _ = db.createShared(ctx, anna, "Team")
	w.customers, _ = db.CreateFolder(ctx, anna, "Customers", w.team.ID)
	w.cases, _ = db.CreateFolder(ctx, anna, "Cases", w.team.ID)
	y2025, _ := db.CreateFolder(ctx, anna, "2025", w.cases.ID)
	y2026, _ := db.CreateFolder(ctx, anna, "2026", w.cases.ID)
	w.closed, _ = db.CreateFolder(ctx, anna, "Closed", w.cases.ID)
	page := func(parent, title string, refs ...FieldRef) Object {
		t.Helper()
		p, err := db.CreatePage(ctx, anna, title, parent)
		if err != nil {
			t.Fatal(err)
		}
		if len(refs) > 0 {
			if _, err := db.SetPageFields(ctx, p.ID, anna.ID, Fields{Status: "open", Refs: refs}); err != nil {
				t.Fatal(err)
			}
		}
		return p
	}
	w.alpha = page(w.customers.ID, "Alpha pool")
	w.beta = page(w.customers.ID, "Beta hall")
	w.region = page(w.customers.ID, "North")
	customer := func(o Object) FieldRef { return FieldRef{Key: "customer", To: o.ID, Name: "alpha-pool"} }
	// Made in an order other than the tree: the order is the tree's, not the time's.
	w.newest = page(y2026.ID, "B 2026 second", customer(w.alpha))
	w.old = page(y2025.ID, "A 2025 first", customer(w.alpha))
	w.recent = page(y2026.ID, "C 2026 first", customer(w.alpha), FieldRef{Key: "region", To: w.region.ID, Name: "north"})
	// Moved to the front of its folder, as a case with the lower number.
	if _, err := db.Move(ctx, w.recent.ID, anna.ID, y2026.ID, ""); err != nil {
		t.Fatal(err)
	}
	w.hidden = page(y2026.ID, "Secret case", customer(w.alpha))
	w.gone = page(y2026.ID, "Gone case", customer(w.alpha))
	w.shut = page(w.closed.ID, "Closed case", customer(w.alpha))
	page(y2026.ID, "Beta case", FieldRef{Key: "customer", To: w.beta.ID})
	if err := db.DeleteWays(ctx, w.gone.ID, anna.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, w.hidden.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Deny), false); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, w.closed.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Deny), false); err != nil {
		t.Fatal(err)
	}
	return w
}

// TestNamedBy: a customer lists the cases that name it, by field, the last in the tree first, each decided for the
// viewer before the limit (T-195, ADR-48). Attack: bob never gets a case he may not read, not one in a folder he may not
// read, not one in the trash; an agent where Agents may not read gets nothing of them; another tenant gets nothing; a
// page bob may not read lists nothing for him, the same as none.
func TestNamedBy(t *testing.T) {
	db, ctx := setup(t)
	w := makeRefsWorld(t, db, ctx)
	named := func(ctx context.Context, page, viewer string) []string {
		t.Helper()
		list, err := db.NamedBy(ctx, page, viewer)
		if err != nil {
			t.Fatalf("named by for %s: %v", viewer, err)
		}
		var out []string
		for _, p := range list {
			out = append(out, p.Key+":"+p.Title)
		}
		return out
	}
	// The tree, the last first: the closed folder, then 2026 (the first of it moved to its front), then 2025; not the
	// order the cases were made in.
	if got := named(ctx, w.alpha.ID, anna.ID); !slices.Equal(got, []string{"customer:Closed case", "customer:Secret case", "customer:B 2026 second",
		"customer:C 2026 first", "customer:A 2025 first"}) {
		t.Errorf("anna: %v", got)
	}
	if got := named(ctx, w.alpha.ID, bob.ID); !slices.Equal(got, []string{"customer:B 2026 second", "customer:C 2026 first", "customer:A 2025 first"}) {
		t.Errorf("bob: %v", got)
	}
	if got := named(ctx, w.region.ID, bob.ID); !slices.Equal(got, []string{"region:C 2026 first"}) {
		t.Errorf("the region: %v", got)
	}
	if got := named(ctx, w.beta.ID, bob.ID); !slices.Equal(got, []string{"customer:Beta case"}) {
		t.Errorf("the other customer: %v", got)
	}
	// A page bob may not read is not found.
	if _, err := db.NamedBy(ctx, w.hidden.ID, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a page bob may not read: %v", err)
	}
	// An agent where Agents may not read the cases.
	if err := db.SetEntries(ctx, w.cases.ID, Actor{ID: anna.ID}, ToAgents, "", entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	if got := named(asAgent(bob), w.alpha.ID, bob.ID); len(got) != 0 {
		t.Errorf("bob's agent where Agents may not read the cases: %v", got)
	}
	if got := named(asPerson(bob), w.alpha.ID, bob.ID); len(got) != 3 {
		t.Errorf("bob himself: %v", got)
	}
	// Another tenant.
	if _, err := db.NamedBy(tenant.With(context.Background(), "acme"), w.alpha.ID, anna.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another tenant: %v", err)
	}
}

// TestFieldRefsSet: who sets the fields of a page names anew only pages they read; what the page named stays when the
// list is not named, also for one who may not read it; a key is a short name, no column a page has.
func TestFieldRefsSet(t *testing.T) {
	db, ctx := setup(t)
	w := makeRefsWorld(t, db, ctx)
	bobsCase, _ := db.CreatePage(ctx, bob, "Bob's case", w.customers.ID)
	// Bob may not name the case he may not read, the same words as a page that is not there.
	for name, to := range map[string]string{"hidden": w.hidden.ID, "none": "zzzzzzzzzz", "itself": bobsCase.ID, "a folder": w.customers.ID} {
		if _, err := db.SetPageFields(ctx, bobsCase.ID, bob.ID, Fields{Refs: []FieldRef{{Key: "customer", To: to}}}); !errors.Is(err, ErrFields) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Anna names it; bob changes another field and keeps it; bob sets the list with it and keeps it too.
	if _, err := db.SetPageFields(ctx, bobsCase.ID, anna.ID, Fields{Refs: []FieldRef{{Key: "Customer", To: "underdoc:" + w.hidden.ID}}}); err != nil {
		t.Fatal(err)
	}
	f, err := db.SetPageFields(ctx, bobsCase.ID, bob.ID, Fields{Owner: "BO"})
	if err != nil || len(f.Refs) != 1 || f.Refs[0] != (FieldRef{Key: "customer", To: w.hidden.ID}) || f.Owner != "BO" {
		t.Fatalf("bob changes the owner: %+v %v", f, err)
	}
	if f, err = db.SetPageFields(ctx, bobsCase.ID, bob.ID, Fields{Owner: "BO", Refs: append(f.Refs, FieldRef{Key: "region", To: w.region.ID})}); err != nil || len(f.Refs) != 2 {
		t.Fatalf("bob adds a region: %+v %v", f, err)
	}
	// No title stands in for a name: bob reads no title of the hidden case here.
	if strings.Contains(f.Refs[0].Name, "Secret") {
		t.Errorf("a name from the title: %+v", f.Refs)
	}
	// An empty list removes them.
	if f, err = db.SetPageFields(ctx, bobsCase.ID, bob.ID, Fields{Owner: "BO", Refs: []FieldRef{}}); err != nil || len(f.Refs) != 0 {
		t.Errorf("removed: %+v %v", f, err)
	}
	for name, ref := range map[string]FieldRef{"a column": {Key: "title", Name: "x"}, "a column by another spelling": {Key: "next_step", Name: "x"},
		"capitals inside": {Key: "cus tomer", Name: "x"}, "a digit first": {Key: "1st", Name: "x"}, "two lines": {Key: "customer", Name: "a\nb"},
		"no ID": {Key: "customer", To: "not an id!"}} {
		if _, err := db.SetPageFields(ctx, bobsCase.ID, bob.ID, Fields{Refs: []FieldRef{ref}}); !errors.Is(err, ErrFields) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A name alone is kept, once however it is written.
	if f, err = db.SetPageFields(ctx, bobsCase.ID, bob.ID, Fields{Refs: []FieldRef{{Key: "customer", Name: " gamma  works "}, {Key: "customer", Name: "Gamma works"}}}); err != nil ||
		len(f.Refs) != 1 || f.Refs[0].Name != "gamma works" {
		t.Errorf("a name alone: %+v %v", f.Refs, err)
	}
}

// TestRefQueryColumns: a query of pages has a column for each reference field: the title of the page it names where the
// viewer reads it, else the name the page wrote; the place in the tree orders them.
func TestRefQueryColumns(t *testing.T) {
	db, ctx := setup(t)
	w := makeRefsWorld(t, db, ctx)
	named, _ := db.CreatePage(ctx, anna, "Named", w.team.ID)
	if _, err := db.SetPageFields(ctx, named.ID, anna.ID, Fields{Refs: []FieldRef{{Key: "customer", To: w.hidden.ID, Name: "the-hidden"},
		{Key: "customer", To: w.beta.ID}, {Key: "customer", Name: "gamma"}}}); err != nil {
		t.Fatal(err)
	}
	cell := func(viewer string) string {
		t.Helper()
		rows, _, err := db.QueryPages(ctx, w.team.ID, viewer)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(RefKeys(rows), "customer") || !slices.Contains(RefKeys(rows), "region") {
			t.Errorf("the keys: %v", RefKeys(rows))
		}
		for _, r := range rows {
			if r.ID == named.ID {
				return r.Cell("Customer")
			}
		}
		t.Fatal("no row")
		return ""
	}
	if got := cell(anna.ID); got != "Secret case, Beta hall, gamma" {
		t.Errorf("anna: %q", got)
	}
	if got := cell(bob.ID); got != "the-hidden, Beta hall, gamma" {
		t.Errorf("bob: %q", got)
	}
	rows, _, _ := db.QueryPages(ctx, w.team.ID, anna.ID)
	place := map[string]string{}
	for _, r := range rows {
		place[r.Title] = r.Cell("place")
	}
	if !(place["A 2025 first"] < place["C 2026 first"] && place["C 2026 first"] < place["B 2026 second"] && place["B 2026 second"] < place["Closed case"]) {
		t.Errorf("the places: %v", place)
	}
}

// TestRefProblems: the check names a reference that finds no page at all, never one that names a page the viewer may
// not read, which would tell that page is there (T-195).
func TestRefProblems(t *testing.T) {
	db, ctx := setup(t)
	w := makeRefsWorld(t, db, ctx)
	c, _ := db.CreatePage(ctx, anna, "Case", w.team.ID)
	if _, err := db.SetPageFields(ctx, c.ID, anna.ID, Fields{Refs: []FieldRef{{Key: "customer", To: w.hidden.ID, Name: "the-hidden"},
		{Key: "customer", Name: "nobody-gmbh"}}}); err != nil {
		t.Fatal(err)
	}
	// One that names a page in the trash, as it named it before it went there.
	if _, err := db.pool.Exec(ctx, `UPDATE objects SET fields = jsonb_set(fields, '{refs}', (fields -> 'refs') || jsonb_build_array(jsonb_build_object('key', 'customer', 'to', $2::text, 'name', 'gone'))) WHERE id = $1`,
		c.ID, w.gone.ID); err != nil {
		t.Fatal(err)
	}
	refs := func(viewer string) []string {
		t.Helper()
		found, err := db.Findings(ctx, c.ID, viewer)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, f := range found {
			if f.Code == pagekind.CodeRef {
				out = append(out, f.Message)
			}
		}
		return out
	}
	want := []string{`The field customer names "nobody-gmbh", which has no page.`}
	if got := refs(anna.ID); !slices.Equal(got, want) {
		t.Errorf("anna: %v", got)
	}
	// Bob may not read the hidden case: no finding for it, the same as for anna, who reads it.
	if got := refs(bob.ID); !slices.Equal(got, want) {
		t.Errorf("bob: %v", got)
	}
	// A page no longer there at all, not even in the trash, is named.
	if _, err := db.pool.Exec(ctx, `UPDATE objects SET fields = jsonb_set(fields, '{refs,2,to}', '"zzzzzzzzzz"') WHERE id = $1`, c.ID); err != nil {
		t.Fatal(err)
	}
	if got := refs(bob.ID); len(got) != 2 || got[1] != `The field customer names "gone", which has no page.` {
		t.Errorf("a page that is gone: %v", got)
	}
	// The list of problems names it too.
	list, _, err := db.RuleProblems(ctx, bob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(list, func(p PageFindings) bool {
		return p.Page == c.ID && slices.ContainsFunc(p.Findings, func(f pagekind.Finding) bool { return f.Code == pagekind.CodeRef })
	}) {
		t.Errorf("the list of problems: %+v", list)
	}
}
