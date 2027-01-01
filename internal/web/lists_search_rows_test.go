// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"log/slog"
	"net/http"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/search"
	"github.com/Ollornog/UnderDoc/internal/search/opensearch"
	"github.com/Ollornog/UnderDoc/internal/search/searchtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestTheRowsOfAListInTheSearch: a word that stands only in a row finds the list, for whoever reads it and nobody else,
// an agent only where agents read, not in the trash and not with the module off; the index itself holds the rights, not
// only the check of each hit (T-206). Through Meilisearch and OpenSearch alike.
func TestTheRowsOfAListInTheSearch(t *testing.T) {
	engines := map[string]func() search.Engine{"meilisearch": func() search.Engine { return meiliEngine(t) }, "opensearch": func() search.Engine {
		return opensearch.New(searchtest.URL(t, searchtest.EnvOpenSearch), "", "", searchtest.Prefix())
	}}
	for name, engine := range engines {
		t.Run(name, func(t *testing.T) { rowsOfAListInTheSearch(t, engine()) })
	}
}

func rowsOfAListInTheSearch(t *testing.T, engine search.Engine) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	s, drain := listSearchSite(t, database, engine, listsOn(t))
	anna := newClientWith(t, s, gateHeaders)
	bob, carl := newClientWith(t, s, listCaller("1002", "bob", "session")), newClientWith(t, s, listCaller("1003", "carl", "session"))
	agent := newClientWith(t, s, listCaller("1007", "anna", "oauth"))
	bob.get("/api/state")
	carl.get("/api/state")
	team := decode[apiNode](t, anna.post("/api/collections", `{"title":"Team"}`))
	grants := "/api/objects/" + team.ID + "/grants"
	if got := anna.do(http.MethodPut, grants, "application/json", `{"kind":"person","who":"1002","role":"read"}`); got.Code != http.StatusNoContent {
		t.Fatalf("bob reads: %d %s", got.Code, got.Body.String())
	}
	listID := decode[apiNode](t, anna.post("/api/objects", `{"kind":"list","title":"Orders","parent":"`+team.ID+`"}`)).ID
	list := "/api/lists/" + listID
	field := decode[listFieldT](t, anna.post(list+"/fields", `{"name":"Item","type":"text"}`))
	row := decode[apiListRow](t, anna.post(list+"/rows", `{"values":{"`+field.ID+`":"Gasket"}}`))

	// found is whether who finds the list by a word of a row.
	found := func(who *client, word string) bool {
		t.Helper()
		drain()
		got := decode[apiSearchResult](t, who.get("/api/search?q="+word))
		if got.Engine == "titles" {
			t.Fatalf("the engine did not answer: %s", got.Notice)
		}
		for _, h := range got.Hits {
			if h.ID != listID || h.Kind != db.KindList || h.Anchor != "" {
				t.Fatalf("a hit of a row is one of the list: %+v", h)
			}
		}
		return len(got.Hits) > 0
	}
	// indexed is what the index gives a reader before the check of each hit: the rights stand in the records.
	indexed := func(account, word string, isAgent bool) bool {
		t.Helper()
		drain()
		result, err := search.NewService(engine, nil, tenant.Main, nil).Search(tenant.With(context.Background(), tenant.Main),
			search.Request{Text: word, Account: account, Agent: isAgent, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		return len(result.Hits) > 0
	}
	readers := func(step, word string, annaFinds, agentFinds bool) {
		t.Helper()
		for who, c := range map[string]struct {
			client *client
			want   bool
		}{"the owner": {anna, annaFinds}, "a reader": {bob, annaFinds}, "a stranger": {carl, false}, "an agent": {agent, agentFinds}} {
			if got := found(c.client, word); got != c.want {
				t.Errorf("%s: %s finds %q: %v, want %v", step, who, word, got, c.want)
			}
		}
		if indexed("1003", word, false) {
			t.Errorf("%s: the index gives %q to a stranger", step, word)
		}
		if got := indexed("1002", word, false); got != annaFinds {
			t.Errorf("%s: the index gives %q to a reader: %v, want %v", step, word, got, annaFinds)
		}
		if got := indexed("1002", word, true); got != agentFinds {
			t.Errorf("%s: the index gives %q to an agent: %v, want %v", step, word, got, agentFinds)
		}
	}
	readers("a new row", "Gasket", true, true)

	if got := anna.do(http.MethodPatch, list+"/rows/"+row.ID, "application/json", `{"version":1,"values":{"`+field.ID+`":"Flange"}}`); got.Code != http.StatusOK {
		t.Fatalf("change: %d %s", got.Code, got.Body.String())
	}
	readers("a changed row, the new word", "Flange", true, true)
	readers("a changed row, the old word", "Gasket", false, false)

	if got := anna.do(http.MethodDelete, list+"/rows/"+row.ID, "", ""); got.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", got.Code, got.Body.String())
	}
	readers("a deleted row", "Flange", false, false)
	if got := anna.post(list+"/trash/rows/"+row.ID+"/restore", ""); got.Code != http.StatusNoContent {
		t.Fatalf("restore: %d %s", got.Code, got.Body.String())
	}
	readers("a restored row", "Flange", true, true)

	if got := anna.do(http.MethodPut, grants, "application/json", `{"kind":"agents","actions":{"read":"deny"}}`); got.Code != http.StatusNoContent {
		t.Fatalf("deny the agents: %d %s", got.Code, got.Body.String())
	}
	readers("agents denied", "Flange", true, false)

	off, _ := listSearchSite(t, database, engine, module.Policy{})
	if found(newClientWith(t, off, gateHeaders), "Flange") {
		t.Error("with the module off a row is found")
	}

	if got := anna.do(http.MethodDelete, "/api/objects/"+listID, "", ""); got.Code >= http.StatusBadRequest {
		t.Fatalf("delete the list: %d %s", got.Code, got.Body.String())
	}
	readers("a list in the trash", "Flange", false, false)
}

// TestHitsOfListsTakeNoPlaceOfAnAIAnswer: the model reads pages and files, no lists, so lists that match by title and
// rows take none of the places of the hits an answer looks through: a page behind more of them than there are places is
// still read (B-48).
func TestHitsOfListsTakeNoPlaceOfAnAIAnswer(t *testing.T) {
	engine := meiliEngine(t)
	s := withAIEngine(t, "documents,ai,lists", nil, engine)
	s.setUp("100")
	anna := newClientWith(t, s.site, gateHeaders)
	team := anna.sharedCollection(`{"title":"Team"}`)
	for range aiSearchHits + 2 {
		id := decode[apiNode](t, anna.post("/api/objects", `{"kind":"list","title":"Pump","parent":"`+team.ID+`"}`)).ID
		field := decode[listFieldT](t, anna.post("/api/lists/"+id+"/fields", `{"name":"Item","type":"text"}`))
		decode[apiListRow](t, anna.post("/api/lists/"+id+"/rows", `{"values":{"`+field.ID+`":"pump"}}`))
	}
	page := decode[apiNode](t, anna.post("/api/pages", `{"title":"Manual","parent":"`+team.ID+`"}`))
	addBlocks(t, s.site, page.ID, "The pump is red, markerpage.")

	ctx := tenant.With(context.Background(), tenant.Main)
	log := slog.New(slog.DiscardHandler)
	indexer := search.NewIndexer(engine, s.db, tenant.Main, log, s.db.SearchSource())
	if err := indexer.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = engine.Drop(context.Background(), tenant.Main) })
	if err := indexer.Drain(ctx); err != nil {
		t.Fatal(err)
	}

	code, answer, raw := s.ask("pump", nil)
	if code != http.StatusOK || len(answer.Sources) != 1 || answer.Sources[0].ID != page.ID {
		t.Fatalf("the page behind the lists is the source: %d %s", code, raw)
	}
}
