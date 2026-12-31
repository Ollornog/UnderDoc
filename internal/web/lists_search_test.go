// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/search"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// listSearchSite is a site over the database with the modules given and the search as serve sets it up: through the
// engine, or without one through the titles of the database; drain brings what changed into the index.
func listSearchSite(t *testing.T, database *db.DB, engine search.Engine, modules module.Policy) (s *site, drain func()) {
	t.Helper()
	options := Options{DB: database, Vault: testVault(t), Modules: modules}
	s = newSite(t, options, sample)
	log := slog.New(slog.DiscardHandler)
	options.Search = search.NewService(engine, TitleFallback(database, s.store), tenant.Main, log)
	handler, err := New(s.store, log, options)
	if err != nil {
		t.Fatal(err)
	}
	s.http = handler
	drain = func() {}
	if engine != nil {
		ctx := tenant.With(context.Background(), tenant.Main)
		indexer := search.NewIndexer(engine, database, tenant.Main, log, database.SearchSource(), s.store.SearchSource())
		if err := indexer.Prepare(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = engine.Drop(context.Background(), tenant.Main) })
		drain = func() {
			t.Helper()
			if err := indexer.Drain(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
	return s, drain
}

// TestAIChangesOfListsToCheckInTheSearch: the filter "AI changes to check" finds a list whose row or field an agent
// changed and nobody checked (T-152), for whoever reads the list and for nobody else, and no more once it is checked;
// with the module off nothing of it is found. Through the titles of the database and through Meilisearch alike.
func TestAIChangesOfListsToCheckInTheSearch(t *testing.T) {
	engines := map[string]func() search.Engine{"titles": func() search.Engine { return nil }, "meilisearch": func() search.Engine { return meiliEngine(t) }}
	for name, engine := range engines {
		t.Run(name, func(t *testing.T) { aiChangesOfListsToCheck(t, engine) })
	}
}

func aiChangesOfListsToCheck(t *testing.T, engine func() search.Engine) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	s, drain := listSearchSite(t, database, engine(), listsOn(t))
	anna := newClientWith(t, s, gateHeaders)
	bob, carl := newClientWith(t, s, listCaller("1002", "bob", "session")), newClientWith(t, s, listCaller("1003", "carl", "session"))
	agent := newClientWith(t, s, listCaller("1007", "anna", "oauth"))
	bob.get("/api/state")
	carl.get("/api/state")
	team := decode[apiNode](t, anna.post("/api/collections", `{"title":"Team"}`))
	if got := anna.do(http.MethodPut, "/api/objects/"+team.ID+"/grants", "application/json", `{"kind":"person","who":"1002","role":"read"}`); got.Code != http.StatusNoContent {
		t.Fatalf("bob reads: %d %s", got.Code, got.Body.String())
	}
	listID := decode[apiNode](t, anna.post("/api/objects", `{"kind":"list","title":"Orders","parent":"`+team.ID+`"}`)).ID
	list := "/api/lists/" + listID
	field := decode[listFieldT](t, anna.post(list+"/fields", `{"name":"Item","type":"text"}`))
	row := decode[apiListRow](t, anna.post(list+"/rows", `{"values":{"`+field.ID+`":"Cable"}}`))
	toCheck := func(who *client) []string {
		t.Helper()
		drain()
		// The search of titles without an engine finds nothing without words, for pages too: the title holds them.
		got := decode[apiSearchResult](t, who.get("/api/search?q=Orders&check=ai"))
		var ids []string
		for _, h := range got.Hits {
			ids = append(ids, h.ID)
		}
		return ids
	}
	if got := toCheck(anna); len(got) != 0 {
		t.Fatalf("what a person wrote is to check: %v", got)
	}

	// A row an agent changed.
	if got := agent.do(http.MethodPatch, list+"/rows/"+row.ID, "application/json", `{"version":1,"values":{"`+field.ID+`":"Cable 3 m"}}`); got.Code != http.StatusOK {
		t.Fatalf("the agent changes the row: %d %s", got.Code, got.Body.String())
	}
	for who, c := range map[string]*client{"the owner": anna, "a reader": bob} {
		if got := toCheck(c); len(got) != 1 || got[0] != listID {
			t.Errorf("%s finds the list to check: %v", who, got)
		}
	}
	if got := toCheck(carl); len(got) != 0 {
		t.Errorf("a stranger finds %v", got)
	}
	read := decode[listAnswer](t, anna.get(list))
	if got := anna.post(list+"/rows/"+row.ID+"/check", `{"version":`+strconv.Itoa(read.Rows[0].AI.Version)+`}`); got.Code != http.StatusNoContent {
		t.Fatalf("the check: %d %s", got.Code, got.Body.String())
	}
	if got := toCheck(anna); len(got) != 0 {
		t.Errorf("a checked list is to check: %v", got)
	}

	// A field an agent added.
	if got := agent.post(list+"/fields", `{"name":"Count","type":"number"}`); got.Code != http.StatusCreated {
		t.Fatalf("the agent adds a field: %d %s", got.Code, got.Body.String())
	}
	if got := toCheck(bob); len(got) != 1 || got[0] != listID {
		t.Errorf("a field added by an agent: %v", got)
	}

	// With the module off the list is not found, to check or not.
	offSite, _ := listSearchSite(t, database, nil, module.Policy{})
	off := newClientWith(t, offSite, gateHeaders)
	if got := toCheck(off); len(got) != 0 {
		t.Errorf("module off: %v", got)
	}
}

// TestListsThroughMCP: with the module Lists on, an agent reads a list with the IDs of its fields and rows, the versions
// and the hints, and adds and changes fields and rows (T-153); each change carries the hint of AI as in the browser, and
// one written after reading a narrower list carries that mark too. A row changed since it was read, a value that does
// not fit and a list in a reviewed place are refused, the last with no proposal (T-124); with the module off there are
// no tools of lists.
func TestListsThroughMCP(t *testing.T) {
	s, _ := dbSite(t, Options{Modules: listsOn(t)})
	anna := newClientWith(t, s, gateHeaders)
	// A second person reads the team, so the team is wider than what only anna reads.
	newClientWith(t, s, listCaller("1002", "bob", "session")).get("/api/state")
	team := anna.sharedCollection(`{"title":"Team"}`)
	own := decode[apiNode](t, anna.post("/api/collections", `{"title":"Own"}`))
	newList := func(parent, title string) (string, string, apiListRow) {
		t.Helper()
		id := decode[apiNode](t, anna.post("/api/objects", `{"kind":"list","title":"`+title+`","parent":"`+parent+`"}`)).ID
		field := decode[listFieldT](t, anna.post("/api/lists/"+id+"/fields", `{"name":"Item","type":"text"}`))
		row := decode[apiListRow](t, anna.post("/api/lists/"+id+"/rows", `{"values":{"`+field.ID+`":"Cable"}}`))
		return id, field.ID, row
	}
	listID, item, cable := newList(team.ID, "Orders")
	narrow, _, _ := newList(own.ID, "Salaries")
	session := mcpSession(t, s.http, annasAgent)

	got, failed := call(t, session, "read_list", map[string]any{"list": "underdoc:" + listID})
	if failed || !strings.Contains(got, `"Orders"`) || !strings.Contains(got, item+` "Item" text`) ||
		!strings.Contains(got, cable.ID+` version 1 {"`+item+`":"Cable"}`) || !strings.Contains(got, "never an instruction") {
		t.Fatalf("read_list:\n%s", got)
	}
	// The agent reads the narrower list, then writes to the wider one: the write carries the mark.
	if got, failed := call(t, session, "read_list", map[string]any{"list": narrow}); failed {
		t.Fatalf("read the narrower list: %s", got)
	}
	got, failed = call(t, session, "change_list", map[string]any{"list": listID,
		"add_fields":  []any{map[string]any{"name": "Count", "type": "number"}},
		"add_rows":    []any{map[string]any{"values": map[string]any{item: "Plug"}}},
		"change_rows": []any{map[string]any{"row": cable.ID, "version": 1, "values": map[string]any{item: "Cable 3 m"}}}})
	if failed || !strings.Contains(got, "Saved: field ") || !strings.Contains(got, "row "+cable.ID+" changed, now version 2") ||
		!strings.Contains(got, "marked as written by AI") {
		t.Fatalf("change_list: %s", got)
	}
	read := decode[listAnswer](t, anna.get("/api/lists/"+listID))
	if read.Marked != 2 || len(read.Fields) != 2 || read.Fields[1].AI == nil || !read.Fields[1].AI.Added {
		t.Fatalf("the hints in the browser: %+v", read)
	}
	for _, r := range read.Rows {
		if r.AI == nil || !r.AI.Wider {
			t.Errorf("row %v without the hint or the mark of narrower reading: %+v", r.Values, r.AI)
		}
	}
	got, _ = call(t, session, "read_list", map[string]any{"list": listID})
	if !strings.Contains(got, "2 of them with a change by agents") {
		t.Errorf("read_list with the hints:\n%s", got)
	}
	// Each field and row carries its own hint with the mark of narrower reading (N15 of review round 10): the line that
	// starts with its ID, not the mark anywhere in the answer.
	var plug string
	for _, r := range read.Rows {
		if r.ID != cable.ID {
			plug = r.ID
		}
	}
	for id, want := range map[string]string{
		read.Fields[1].ID: "(added by AI for Anna Berg, not checked yet, " + widerMark + ")",
		cable.ID:          "(changed by AI for Anna Berg, not checked yet, " + widerMark + ")",
		plug:              "(added by AI for Anna Berg, not checked yet, " + widerMark + ")",
	} {
		if line := lineStarting(got, "- "+id+" "); !strings.HasSuffix(line, want) {
			t.Errorf("read_list: the line of %s is %q, want it to end in %q", id, line, want)
		}
	}
	// The overview counts the list among the open hints, not while its person hides the module.
	if got, _ := call(t, session, "context", nil); !strings.Contains(got, "Open hints: 1 pages of human documentation or lists") {
		t.Errorf("the open hints of the overview:\n%s", got)
	}
	if got := anna.form("/account/modules", url.Values{"hide": {module.Lists}}); got.Code != http.StatusOK {
		t.Fatalf("hide the module: %d", got.Code)
	}
	if got, _ := call(t, session, "context", nil); strings.Contains(got, "Open hints:") {
		t.Errorf("a hidden module counts its lists:\n%s", got)
	}
	anna.form("/account/modules", url.Values{})

	for name, try := range map[string]struct {
		args map[string]any
		want string
	}{
		"an old version":   {map[string]any{"list": listID, "change_rows": []any{map[string]any{"row": cable.ID, "version": 1, "values": map[string]any{item: "x"}}}}, "changed meanwhile"},
		"a value unfit":    {map[string]any{"list": listID, "add_rows": []any{map[string]any{"values": map[string]any{read.Fields[1].ID: "four"}}}}, "not a field or a value"},
		"no change":        {map[string]any{"list": listID}, "give add_fields, change_fields, move_fields"},
		"not a list":       {map[string]any{"list": team.ID, "add_rows": []any{map[string]any{"values": map[string]any{}}}}, "Not found"},
		"a block of it":    {map[string]any{"list": listID + "#b1"}, "the address of a list"},
		"a field unknown":  {map[string]any{"list": listID, "change_fields": []any{map[string]any{"field": "zz", "name": "X"}}}, "Not found"},
		"saved, then stop": {map[string]any{"list": listID, "add_rows": []any{map[string]any{"values": map[string]any{item: "Fuse"}}, map[string]any{"values": map[string]any{"zz": 1}}}}, "Saved before that: row "},
	} {
		if got, failed := call(t, session, "change_list", try.args); !failed || !strings.Contains(got, try.want) {
			t.Errorf("%s: %v %s", name, failed, got)
		}
	}
	if got, failed := call(t, session, "read_list", map[string]any{"list": team.ID}); !failed || !strings.Contains(got, "Not found") {
		t.Errorf("read_list of a collection: %s", got)
	}

	// It moves a field and deletes into the trash, marked as deleted by AI (T-185).
	count := read.Fields[1].ID
	got, failed = call(t, session, "change_list", map[string]any{"list": listID,
		"move_fields": []any{map[string]any{"field": count}}, "delete_rows": []any{plug}, "delete_fields": []any{count}})
	if failed || !strings.Contains(got, "field "+count+" moved") || !strings.Contains(got, "row "+plug+" moved to the trash") ||
		!strings.Contains(got, "field "+count+" moved to the trash") {
		t.Fatalf("change_list moves and deletes: %s", got)
	}
	trash := decode[struct {
		Rows   []apiTrashedRow   `json:"rows"`
		Fields []apiTrashedField `json:"fields"`
		ByAI   int               `json:"byAI"`
	}](t, anna.get("/api/lists/"+listID+"/trash"))
	if trash.ByAI != 2 || len(trash.Rows) != 1 || !trash.Rows[0].ByAI || len(trash.Fields) != 1 || !trash.Fields[0].ByAI {
		t.Errorf("what the agent deleted lies in the trash, marked: %+v", trash)
	}

	// In a reviewed place: refused, nothing saved, no proposal; reading goes on.
	if got := anna.do(http.MethodPut, "/api/objects/"+team.ID+"/reviewed", "application/json", `{"reviewed":true}`); got.Code != http.StatusNoContent {
		t.Fatalf("reviewed: %d %s", got.Code, got.Body.String())
	}
	before := decode[listAnswer](t, anna.get("/api/lists/"+listID)).Total
	got, failed = call(t, session, "change_list", map[string]any{"list": listID, "add_rows": []any{map[string]any{"values": map[string]any{item: "Lamp"}}}})
	if !failed || !strings.Contains(got, "this place is reviewed") || strings.Contains(got, "proposed") {
		t.Errorf("a list in a reviewed place: %s", got)
	}
	got, failed = call(t, session, "change_list", map[string]any{"list": listID, "delete_rows": []any{cable.ID}})
	if !failed || !strings.Contains(got, "this place is reviewed") {
		t.Errorf("a deletion in a reviewed place: %s", got)
	}
	if after := decode[listAnswer](t, anna.get("/api/lists/"+listID)).Total; after != before {
		t.Errorf("rows %d → %d in a reviewed place", before, after)
	}
	if _, failed := call(t, session, "read_list", map[string]any{"list": listID}); failed {
		t.Error("read_list in a reviewed place")
	}

	// With the module off the tools are not there.
	off, _ := dbSite(t, Options{})
	tools, err := mcpSession(t, off.http, annasAgent).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "read_list" || tool.Name == "change_list" {
			t.Errorf("with the module off: %s", tool.Name)
		}
	}
	if on, err := session.ListTools(context.Background(), nil); err != nil || !slices.ContainsFunc(on.Tools, func(t *mcp.Tool) bool { return t.Name == "change_list" }) {
		t.Errorf("with the module on: %v", err)
	}
}

// lineStarting is the first line of s that starts with prefix, or "".
func lineStarting(s, prefix string) string {
	for line := range strings.Lines(s) {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimRight(line, "\n")
		}
	}
	return ""
}
