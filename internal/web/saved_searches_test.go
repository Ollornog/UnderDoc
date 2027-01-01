// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/search"
	"github.com/Ollornog/UnderDoc/internal/search/meili"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// savedOn is the policy of an instance with the module Saved searches on.
func savedOn(t *testing.T) module.Policy {
	t.Helper()
	policy, err := module.ParsePolicy("documents,files,saved-searches")
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

// savedSite is a site with the database and a search that answers from the titles the reader may see: a search service
// that does not answer falls back to them (ADR-24), so the rights of the database decide every hit without an engine.
func savedSite(t *testing.T, policy module.Policy) *site {
	t.Helper()
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	down := meili.New("http://127.0.0.1:1", "", "down")
	options := Options{DB: database, Vault: testVault(t), Modules: policy,
		Search: search.NewService(down, TitleFallback(database, nil), tenant.Main, slog.New(slog.DiscardHandler))}
	return newSite(t, options, sample)
}

func hitTitles(result apiSearchResult) []string {
	var out []string
	for _, h := range result.Hits {
		out = append(out, h.Title)
	}
	slices.Sort(out)
	return out
}

// TestSavedSearchesThroughTheAPI (T-207): a search is saved with its query in a collection, read back, changed, renamed
// and deleted as any object; New of the workspace makes one with the empty query; a query the search does not take is
// refused, and nothing but the query is kept.
func TestSavedSearchesThroughTheAPI(t *testing.T) {
	if db.KindSearch != "search" || !slices.ContainsFunc(savedOn(t).Kinds(), func(k module.Kind) bool { return k.ID == db.KindSearch }) {
		t.Fatal("the module Saved searches registers the kind of the database")
	}
	s := savedSite(t, savedOn(t))
	anna := newClientWith(t, s, gateHeaders)
	team := anna.sharedCollection(`{"title":"Team"}`)
	anna.post("/api/pages", `{"title":"Alpha runbook","parent":"`+team.ID+`"}`)
	made := anna.post("/api/saved-searches", `{"parent":"`+team.ID+`","title":"All alpha","query":{"q":" alpha ","strategy":"exact","tags":["#Net"],"from":"2026-01-01","archive":true}}`)
	if made.Code != http.StatusCreated {
		t.Fatalf("saving a search: %d %s", made.Code, made.Body.String())
	}
	saved := decode[apiSavedSearch](t, made)
	want := db.SavedQuery{Text: "alpha", Strategy: "exact", Tags: []string{"net"}, From: "2026-01-01", Archive: true}
	if got := decode[apiSavedSearch](t, anna.get("/api/saved-searches/"+saved.ID)); got.Title != "All alpha" || !sameQuery(got.Query, want) {
		t.Fatalf("the saved search reads back as saved: %+v", got)
	}
	for _, bad := range []string{`{"query":{"strategy":"guess"}}`, `{"query":{"from":"yesterday"}}`, `{"query":{"q":"` + strings.Repeat("x", 501) + `"}}`,
		`{"query":{"type":"Page!"}}`, `{"query":{"tags":["a b"]}}`, `{"query":{"collection":"a\u0000b"}}`} {
		if got := anna.do(http.MethodPut, "/api/saved-searches/"+saved.ID, "application/json", bad); got.Code != http.StatusBadRequest {
			t.Errorf("%.50s: %d %s", bad, got.Code, got.Body.String())
		}
	}
	if got := anna.do(http.MethodPut, "/api/saved-searches/"+saved.ID, "application/json", `{"query":{"q":"runbook","strategy":"full"}}`); got.Code != http.StatusOK {
		t.Fatalf("changing the query: %d %s", got.Code, got.Body.String())
	}
	hits := decode[apiSearchResult](t, anna.get("/api/saved-searches/"+saved.ID+"/hits"))
	if got := hitTitles(hits); !slices.Equal(got, []string{"Alpha runbook"}) {
		t.Errorf("the saved search runs again: %v", got)
	}
	// Renamed and deleted as any object.
	if got := anna.do(http.MethodPatch, "/api/objects/"+saved.ID, "application/json", `{"title":"Runbooks"}`); got.Code >= 300 {
		t.Fatalf("renaming: %d %s", got.Code, got.Body.String())
	}
	if got := decode[apiSavedSearch](t, anna.get("/api/saved-searches/"+saved.ID)); got.Title != "Runbooks" || got.Query.Text != "runbook" {
		t.Errorf("renamed, the query stays: %+v", got)
	}
	// New of the workspace: the empty query, which finds nothing.
	fresh := decode[apiNode](t, anna.post("/api/objects", `{"kind":"search","title":"New search","parent":"`+team.ID+`"}`))
	if got := decode[apiSavedSearch](t, anna.get("/api/saved-searches/"+fresh.ID)); got.Query.Strategy != "full" || got.Query.Text != "" || got.Query.Tags == nil {
		t.Errorf("a new saved search: %+v", got)
	}
	if got := decode[apiSearchResult](t, anna.get("/api/saved-searches/"+fresh.ID+"/hits")); len(got.Hits) != 0 {
		t.Errorf("the empty query finds nothing: %+v", got)
	}
	if got := anna.do(http.MethodDelete, "/api/objects/"+saved.ID, "", ""); got.Code >= 300 {
		t.Fatalf("deleting: %d %s", got.Code, got.Body.String())
	}
	for _, path := range []string{"/api/saved-searches/" + saved.ID, "/api/saved-searches/" + saved.ID + "/hits"} {
		if got := anna.get(path); got.Code != http.StatusNotFound {
			t.Errorf("deleted, %s: %d", path, got.Code)
		}
	}
	// A saved search is no place: nothing goes inside it.
	if got := anna.post("/api/pages", `{"title":"Inside","parent":"`+fresh.ID+`"}`); got.Code < 400 {
		t.Errorf("a page inside a saved search: %d", got.Code)
	}
}

func sameQuery(a, b db.SavedQuery) bool {
	return a.Text == b.Text && a.Strategy == b.Strategy && slices.Equal(a.Tags, b.Tags) && a.From == b.From && a.To == b.To &&
		a.Type == b.Type && a.Collection == b.Collection && a.Author == b.Author && a.Check == b.Check && a.Archive == b.Archive
}

// TestASavedSearchFindsWithTheRightsOfWhoOpensIt (T-207): only the query is kept, so a saved search in a shared place
// finds for each reader what that reader may find, never what the one who saved it found; and losing a right on a page
// takes it out of the hits at once.
func TestASavedSearchFindsWithTheRightsOfWhoOpensIt(t *testing.T) {
	s := savedSite(t, savedOn(t))
	anna := newClientWith(t, s, gateHeaders)
	anna.get("/api/state")
	bob := newClientWith(t, s, listCaller("1002", "bob", "session"))
	bob.get("/api/state")
	team := decode[apiNode](t, anna.post("/api/collections", `{"title":"Team"}`))
	if got := anna.do(http.MethodPut, "/api/objects/"+team.ID+"/grants", "application/json", `{"kind":"person","who":"1002","role":"read"}`); got.Code != http.StatusNoContent {
		t.Fatalf("bob reads the team: %d %s", got.Code, got.Body.String())
	}
	mine := decode[apiNode](t, anna.post("/api/collections", `{"title":"Mine"}`))
	anna.post("/api/pages", `{"title":"Alpha team plan","parent":"`+team.ID+`"}`)
	anna.post("/api/pages", `{"title":"Alpha secret plan","parent":"`+mine.ID+`"}`)
	saved := decode[apiSavedSearch](t, anna.post("/api/saved-searches", `{"parent":"`+team.ID+`","title":"Team search","query":{"q":"alpha"}}`))
	if got := hitTitles(decode[apiSearchResult](t, anna.get("/api/saved-searches/"+saved.ID+"/hits"))); !slices.Equal(got, []string{"Alpha secret plan", "Alpha team plan"}) {
		t.Fatalf("anna finds both: %v", got)
	}
	answer := bob.get("/api/saved-searches/" + saved.ID + "/hits")
	if got := hitTitles(decode[apiSearchResult](t, answer)); !slices.Equal(got, []string{"Alpha team plan"}) || strings.Contains(answer.Body.String(), "secret") {
		t.Fatalf("bob finds only what he reads: %v %s", got, answer.Body.String())
	}
	// Nothing of a hit is kept with the search: its query is all there is.
	if body := bob.get("/api/saved-searches/" + saved.ID).Body.String(); strings.Contains(body, "plan") {
		t.Errorf("the saved search carries hits: %s", body)
	}
	// Bob loses the team: the saved search, and so its hits, are gone for him.
	if got := anna.do(http.MethodPut, "/api/objects/"+team.ID+"/grants", "application/json", `{"kind":"person","who":"1002","role":""}`); got.Code != http.StatusNoContent {
		t.Fatalf("bob loses the team: %d %s", got.Code, got.Body.String())
	}
	if got := bob.get("/api/saved-searches/" + saved.ID + "/hits"); got.Code != http.StatusNotFound || strings.Contains(got.Body.String(), "plan") {
		t.Errorf("without the right to read it: %d %s", got.Code, got.Body.String())
	}
}

// TestTheRightsOfSavedSearches (T-207): the rights of a saved search are those of its place, as for any document. Each
// door is refused to a stranger, an administrator without a right there, the agent of a stranger, a visitor of a share
// link and with the module off; what changes also to a reader and from another site; in a place of people only the
// agent of the owner changes nothing, in one of agents only the owner does not.
func TestTheRightsOfSavedSearches(t *testing.T) {
	s := savedSite(t, savedOn(t))
	anna := newClientWith(t, s, gateHeaders) // an administrator of the tenant
	anna.get("/api/state")
	bob, carl := newClientWith(t, s, listCaller("1002", "bob", "session")), newClientWith(t, s, listCaller("1003", "carl", "session"))
	bob.get("/api/state")
	carl.get("/api/state")
	// Bob's own collection, which carl reads: anna administers the tenant and has no right there.
	// Only who may make spaces makes a collection at the top: anna makes it and hands it to bob, and keeps no right there.
	own := decode[apiNode](t, anna.post("/api/collections", `{"title":"Bob alone"}`))
	if got := anna.do(http.MethodPut, "/api/objects/"+own.ID+"/owner", "application/json", `{"to":"1002"}`); got.Code != http.StatusNoContent {
		t.Fatalf("anna hands the collection to bob: %d %s", got.Code, got.Body.String())
	}
	// The former owner keeps edit until the new one takes it back (ADR-29).
	if got := bob.do(http.MethodPut, "/api/objects/"+own.ID+"/grants", "application/json", `{"kind":"person","who":"1007","role":""}`); got.Code != http.StatusNoContent {
		t.Fatalf("bob takes anna's right back: %d %s", got.Code, got.Body.String())
	}
	if got := anna.get("/api/doc/" + own.ID); got.Code != http.StatusNotFound {
		t.Fatalf("the administrator still reads the collection of bob: %d", got.Code)
	}
	if got := bob.do(http.MethodPut, "/api/objects/"+own.ID+"/grants", "application/json", `{"kind":"person","who":"1003","role":"read"}`); got.Code != http.StatusNoContent {
		t.Fatalf("carl reads: %d %s", got.Code, got.Body.String())
	}
	made := bob.post("/api/saved-searches", `{"parent":"`+own.ID+`","title":"Secret words","query":{"q":"secretword"}}`)
	if made.Code != http.StatusCreated {
		t.Fatalf("bob saves: %d %s", made.Code, made.Body.String())
	}
	id := decode[apiSavedSearch](t, made).ID
	link := bob.post("/api/objects/"+own.ID+"/links", `{"mode":"comment"}`)
	if link.Code != http.StatusCreated {
		t.Fatalf("a link: %d %s", link.Code, link.Body.String())
	}
	path := pathOf(t, decode[apiLink](t, link).URL)
	dora := newClientWith(t, s, listCaller("1004", "dora", "session"))
	dora.get("/api/state")
	dora.get("/link/" + strings.TrimPrefix(path, "/s/"))

	type door struct {
		target, body string
		reads        bool
	}
	cases := map[string]door{
		"POST /api/saved-searches":          {target: "/api/saved-searches", body: `{"parent":"` + own.ID + `","title":"Theirs","query":{"q":"x"}}`},
		"GET /api/saved-searches/{id}":      {target: "/api/saved-searches/" + id, reads: true},
		"PUT /api/saved-searches/{id}":      {target: "/api/saved-searches/" + id, body: `{"query":{"q":"changed"}}`},
		"GET /api/saved-searches/{id}/hits": {target: "/api/saved-searches/" + id + "/hits", reads: true},
	}
	var patterns []string
	for _, d := range (&handler{}).savedSearchDoors() {
		patterns = append(patterns, d.pattern)
	}
	if len(patterns) != len(cases) {
		t.Errorf("%d doors, %d cases", len(patterns), len(cases))
	}
	off := savedSite(t, bookmarksOn(t))
	offBob := newClientWith(t, off, listCaller("1002", "bob", "session"))
	for _, pattern := range patterns {
		c, known := cases[pattern]
		if !known {
			t.Errorf("the door %q has no case of its rights", pattern)
			continue
		}
		method, _, _ := strings.Cut(pattern, " ")
		check := func(who string, client *client, want ...int) {
			t.Helper()
			got := client.do(method, c.target, "application/json", c.body)
			if !slices.Contains(want, got.Code) {
				t.Errorf("%s, %s: %d %s, want %v", who, pattern, got.Code, got.Body.String(), want)
			}
			if got.Code >= 300 && strings.Contains(got.Body.String(), "secretword") {
				t.Errorf("%s, %s: the refusal shows the query: %s", who, pattern, got.Body.String())
			}
		}
		check("a stranger", newClientWith(t, s, listCaller("1005", "eve", "session")), http.StatusNotFound)
		check("an administrator without a right there", anna, http.StatusNotFound)
		check("an agent of a stranger", newClientWith(t, s, listCaller("1005", "eve", "oauth")), http.StatusNotFound)
		check("an agent of the administrator", newClientWith(t, s, merged2(gateHeaders, map[string]string{"Remote-Auth": "oauth"})), http.StatusNotFound)
		check("with the module off", offBob, http.StatusNotFound)
		visitor := s.anonymous(method, c.target, []byte(c.body), nil)
		if visitor.Code < 400 || strings.Contains(visitor.Body.String(), "secretword") {
			t.Errorf("a visitor of the link, %s: %d %s", pattern, visitor.Code, visitor.Body.String())
		}
		if c.reads {
			check("a reader", carl, http.StatusOK)
			check("one who took the link", dora, http.StatusOK)
			continue
		}
		check("a reader", carl, http.StatusForbidden)
		check("one who took the link", dora, http.StatusForbidden)
		foreign := newClientWith(t, s, listCaller("1002", "bob", "session"))
		foreign.crossSite = true
		check("another site", foreign, http.StatusForbidden)
	}
	if got := decode[apiSavedSearch](t, bob.get("/api/saved-searches/"+id)); got.Query.Text != "secretword" {
		t.Fatalf("a refused change changed the query: %+v", got)
	}
	if got := decode[apiSavedSearch](t, carl.get("/api/saved-searches/"+id)); got.Query.Text != "secretword" {
		t.Fatalf("the reader reads the query: %+v", got)
	}
	// Renamed and deleted as every object: not by who only reads it, nor through a link to comment.
	untouched := func(who string) {
		t.Helper()
		got := decode[apiSavedSearch](t, bob.get("/api/saved-searches/"+id))
		if got.Title != "Secret words" || got.Query.Text != "secretword" {
			t.Fatalf("%s changed the saved search: %+v", who, got)
		}
	}
	for who, c := range map[string]*client{"a reader": carl, "one who took the link": dora} {
		if got := c.do(http.MethodPatch, "/api/objects/"+id, "application/json", `{"title":"Renamed"}`); got.Code != http.StatusForbidden {
			t.Errorf("%s renames it: %d %s", who, got.Code, got.Body.String())
		}
		if got := c.do(http.MethodDelete, "/api/objects/"+id, "", ""); got.Code != http.StatusForbidden {
			t.Errorf("%s deletes it: %d %s", who, got.Code, got.Body.String())
		}
		untouched(who)
	}

	// Who writes here (T-187) holds as for every kind.
	bobsAgent := newClientWith(t, s, listCaller("1002", "bob", "oauth"))
	setWriting := func(mode string) {
		t.Helper()
		if got := bob.do(http.MethodPut, "/api/objects/"+own.ID+"/writing", "application/json", `{"mode":"`+mode+`"}`); got.Code != http.StatusNoContent {
			t.Fatalf("bob sets %s: %d %s", mode, got.Code, got.Body.String())
		}
	}
	setWriting("people")
	if got := bobsAgent.do(http.MethodPut, "/api/saved-searches/"+id, "application/json", `{"query":{"q":"by the agent"}}`); got.Code != http.StatusForbidden {
		t.Errorf("people only, the agent of the owner changes the query: %d %s", got.Code, got.Body.String())
	}
	if got := bobsAgent.post("/api/saved-searches", `{"parent":"`+own.ID+`","title":"By the agent","query":{"q":"x"}}`); got.Code != http.StatusForbidden {
		t.Errorf("people only, the agent of the owner saves a search: %d %s", got.Code, got.Body.String())
	}
	if got := bobsAgent.do(http.MethodPatch, "/api/objects/"+id, "application/json", `{"title":"By the agent"}`); got.Code != http.StatusForbidden {
		t.Errorf("people only, the agent of the owner renames it: %d %s", got.Code, got.Body.String())
	}
	if got := bobsAgent.do(http.MethodDelete, "/api/objects/"+id, "", ""); got.Code != http.StatusForbidden {
		t.Errorf("people only, the agent of the owner deletes it: %d %s", got.Code, got.Body.String())
	}
	untouched("the agent of the owner")
	setWriting("agents")
	if got := bob.do(http.MethodPut, "/api/saved-searches/"+id, "application/json", `{"query":{"q":"by bob"}}`); got.Code != http.StatusForbidden {
		t.Errorf("agents only, the owner changes the query: %d %s", got.Code, got.Body.String())
	}
	if got := decode[apiSavedSearch](t, bob.get("/api/saved-searches/"+id)); got.Query.Text != "secretword" {
		t.Fatalf("a refused change changed the query: %+v", got)
	}
}

// TestSavedSearchesGoAndComeWithTheirModule (T-207): with the module off, saved searches are gone from the tree and
// their doors, and New does not make one; on again, they are there as they were, with their query.
func TestSavedSearchesGoAndComeWithTheirModule(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	site := func(modules string) *site {
		policy, err := module.ParsePolicy(modules)
		if err != nil {
			t.Fatal(err)
		}
		down := meili.New("http://127.0.0.1:1", "", "down")
		return newSite(t, Options{DB: database, Vault: testVault(t), Modules: policy,
			Search: search.NewService(down, TitleFallback(database, nil), tenant.Main, slog.New(slog.DiscardHandler))}, sample)
	}
	on := site("documents,files,saved-searches")
	anna := newClientWith(t, on, gateHeaders)
	team := anna.sharedCollection(`{"title":"Team"}`)
	saved := decode[apiSavedSearch](t, anna.post("/api/saved-searches", `{"parent":"`+team.ID+`","title":"Kept","query":{"q":"kept","tags":["net"]}}`))
	inTree := func(c *client) bool {
		return strings.Contains(c.get("/api/state").Body.String(), saved.ID)
	}
	if !inTree(anna) {
		t.Fatal("the saved search is in the tree")
	}

	offSite := site("documents,files,saved-searches:off")
	offAnna := newClientWith(t, offSite, gateHeaders)
	if inTree(offAnna) {
		t.Error("with the module off, the saved search is still in the tree")
	}
	for _, target := range []string{"/api/saved-searches/" + saved.ID, "/api/saved-searches/" + saved.ID + "/hits", "/api/doc/" + saved.ID} {
		if got := offAnna.get(target); got.Code != http.StatusNotFound {
			t.Errorf("with the module off, %s: %d", target, got.Code)
		}
	}
	if got := offAnna.post("/api/objects", `{"kind":"search","title":"No","parent":"`+team.ID+`"}`); got.Code < 400 {
		t.Errorf("with the module off, New makes a saved search: %d", got.Code)
	}
	if got := offAnna.post("/api/saved-searches", `{"parent":"`+team.ID+`","title":"No","query":{"q":"x"}}`); got.Code != http.StatusNotFound {
		t.Errorf("with the module off, a search is saved: %d", got.Code)
	}

	back := newClientWith(t, site("documents,files,saved-searches"), gateHeaders)
	if got := decode[apiSavedSearch](t, back.get("/api/saved-searches/"+saved.ID)); got.Title != "Kept" || got.Query.Text != "kept" || !slices.Equal(got.Query.Tags, []string{"net"}) {
		t.Errorf("on again, the saved search is as it was: %+v", got)
	}
}
