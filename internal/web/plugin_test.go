// SPDX-License-Identifier: MIT

package web

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/search"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// cardsPlugin is a module for tests only (ADR-38): a kind "card", a view "cards" and a section of facts, a route that
// reads cards through the Host, and a script. It touches nothing of the core.
func cardsPlugin() Plugin {
	return Plugin{
		Module: module.Module{ID: "cards", Name: "Cards", Description: "Cards, for tests.", On: true,
			Kinds: []module.Kind{{ID: "card", Name: "Card", Icon: "page"}}, Views: []module.View{{ID: "cards", Name: "Cards", Icon: "list"}},
			Groups: []module.Group{{ID: "decks", Name: "Decks", Icon: "box"}}, Facts: []string{"card-facts"}},
		Routes: func(r Router, h Host) {
			r.HandleFunc("GET /api/cards/{id}", func(w http.ResponseWriter, req *http.Request) {
				o, err := h.Object(req, req.PathValue("id"))
				if h.Failed(w, err) {
					return
				}
				h.JSON(w, http.StatusOK, map[string]string{"id": o.ID, "title": o.Title, "kind": o.Kind})
			})
			r.HandleFunc("GET /api/cards", func(w http.ResponseWriter, req *http.Request) {
				list, err := h.Objects(req, req.URL.Query().Get("kind"))
				if h.Failed(w, err) {
					return
				}
				titles := []string{}
				for _, o := range list {
					titles = append(titles, o.Title)
				}
				h.JSON(w, http.StatusOK, titles)
			})
			r.HandleFunc("POST /api/cards", func(w http.ResponseWriter, req *http.Request) {
				parent := req.URL.Query().Get("in")
				o, err := h.Create(req, req.URL.Query().Get("kind"), "Made by the module", parent)
				if h.Failed(w, err) {
					return
				}
				h.JSON(w, http.StatusCreated, map[string]string{"id": o.ID})
			})
		},
		Assets: fstest.MapFS{ScriptName: {Data: []byte("UDModules.register({id:'cards'});\n")}},
	}
}

// stampsPlugin is a second module, with a kind and nothing else, whose objects the module cards must not reach.
func stampsPlugin() Plugin {
	return Plugin{Module: module.Module{ID: "stamps", Name: "Stamps", Description: "Stamps, for tests.", On: true,
		Kinds: []module.Kind{{ID: "stamp", Name: "Stamp", Icon: "page"}}}}
}

func cardsSite(t *testing.T, modules string) (*site, *db.DB) {
	t.Helper()
	p, q := cardsPlugin(), stampsPlugin()
	policy, err := module.ParsePolicy(modules, p.Module, q.Module)
	if err != nil {
		t.Fatal(err)
	}
	return dbSite(t, Options{Plugins: []Plugin{p, q}, Modules: policy})
}

func moduleOf(states []apiModule, id string) apiModule {
	for _, m := range states {
		if m.ID == id {
			return m
		}
	}
	return apiModule{}
}

// TestAModuleAddsAKindAndAView: the test module brings its kind, view, facts, route and script through the register
// alone; switched off for the tenant it has no route, no entry, no script and its objects are gone, and switched on
// again they are all back (ADR-38).
func TestAModuleAddsAKindAndAView(t *testing.T) {
	s, database := cardsSite(t, "")
	anna := newClientWith(t, s, gateHeaders)
	team := anna.sharedCollection(`{"title":"Team"}`)
	made := anna.post("/api/objects", `{"kind":"card","title":"First card","parent":"`+team.ID+`"}`)
	if made.Code != http.StatusCreated {
		t.Fatalf("a card: %d %s", made.Code, made.Body.String())
	}
	card := decode[apiNode](t, made)
	st := stateOf(t, anna)
	m := moduleOf(st.Modules, "cards")
	if !m.On || len(m.Kinds) != 1 || m.Kinds[0].ID != "card" || len(m.Views) != 1 || m.Views[0].ID != "cards" || len(m.Facts) != 1 ||
		len(m.Groups) != 1 || m.Groups[0] != (apiModuleKind{ID: "decks", Name: "Decks", Icon: "box"}) {
		t.Errorf("the state names what the module brings: %+v", m)
	}
	if n := findNode(st.Collections, card.ID); n == nil || n.Kind != "card" {
		t.Errorf("the card lies in Team: %+v", n)
	}
	if got := anna.get("/api/cards/" + card.ID); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "First card") {
		t.Errorf("its route: %d %s", got.Code, got.Body.String())
	}
	if got := anna.get("/api/doc/" + card.ID); got.Code != http.StatusOK {
		t.Errorf("its document: %d", got.Code)
	}
	page := anna.get("/")
	if !strings.Contains(page.Body.String(), `src="/assets/m/cards/script.js?v=`) {
		t.Error("the workspace loads its script")
	}
	if !strings.Contains(page.Body.String(), `src="/assets/app/modules.js?v=`) ||
		strings.Index(page.Body.String(), "modules.js") > strings.Index(page.Body.String(), "/assets/m/cards/") ||
		strings.Index(page.Body.String(), "/assets/m/cards/") > strings.Index(page.Body.String(), "demo.js") {
		t.Error("the register first, then the module, then the shell")
	}
	if got := anna.get("/assets/m/cards/script.js"); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "UDModules.register") {
		t.Errorf("its script: %d", got.Code)
	}
	// The files of a module are no assets open to all: without a sign-in nothing of them comes back (ADR-38).
	if got := s.getWith("/assets/m/cards/script.js", map[string]string{}); got.Code == http.StatusOK || strings.Contains(got.Body.String(), "UDModules.register") {
		t.Errorf("its script without a sign-in: %d", got.Code)
	}
	if got := s.getWith("/assets/app/modules.js", map[string]string{}); got.Code != http.StatusOK {
		t.Errorf("the assets of the core stay open: %d", got.Code)
	}
	// Nothing goes inside a card, and a module cannot make a kind of the core or of another module.
	if got := anna.post("/api/objects", `{"kind":"card","title":"Inside","parent":"`+card.ID+`"}`); got.Code != http.StatusBadRequest {
		t.Errorf("inside a card: %d", got.Code)
	}
	if got := anna.post("/api/pages", `{"title":"Inside","parent":"`+card.ID+`"}`); got.Code != http.StatusBadRequest {
		t.Errorf("a page inside a card: %d", got.Code)
	}
	for _, kind := range []string{"page", "nothing"} {
		if got := anna.post("/api/cards?kind="+kind+"&in="+team.ID, ""); got.Code != http.StatusBadRequest {
			t.Errorf("the module makes a %s: %d", kind, got.Code)
		}
		if got := anna.post("/api/objects", `{"kind":"`+kind+`","title":"X","parent":"`+team.ID+`"}`); got.Code != http.StatusBadRequest {
			t.Errorf("/api/objects makes a %s: %d", kind, got.Code)
		}
	}
	if got := anna.post("/api/objects", `{"kind":"card","title":"Top"}`); got.Code != http.StatusBadRequest {
		t.Errorf("a card at the top: %d", got.Code)
	}
	if got := anna.post("/api/cards?kind=card&in="+team.ID, ""); got.Code != http.StatusCreated {
		t.Errorf("the module makes its own kind: %d %s", got.Code, got.Body.String())
	}

	if err := database.SetTenantModules(inMain(), []string{module.Documents}); err != nil {
		t.Fatal(err)
	}
	st = stateOf(t, anna)
	if m := moduleOf(st.Modules, "cards"); m.On || len(m.Kinds)+len(m.Views)+len(m.Groups)+len(m.Facts) != 0 {
		t.Errorf("off, the state names nothing of it: %+v", m)
	}
	if n := findNode(st.Collections, card.ID); n != nil {
		t.Error("off, the card shows nowhere")
	}
	for _, target := range []string{"/api/cards/" + card.ID, "/api/doc/" + card.ID, "/o/" + card.ID, "/assets/m/cards/script.js"} {
		if got := anna.get(target); got.Code != http.StatusNotFound {
			t.Errorf("off, %s: %d", target, got.Code)
		}
	}
	for method, target := range map[string]string{http.MethodPatch: "/api/objects/" + card.ID, http.MethodDelete: "/api/objects/" + card.ID} {
		if got := anna.do(method, target, "application/json", `{"title":"Renamed"}`); got.Code != http.StatusNotFound {
			t.Errorf("off, %s %s: %d", method, target, got.Code)
		}
	}
	if got := anna.post("/api/objects", `{"kind":"card","title":"Second","parent":"`+team.ID+`"}`); got.Code != http.StatusBadRequest {
		t.Errorf("off, no new card: %d", got.Code)
	}
	if got := anna.post("/api/cards?kind=card&in="+team.ID, ""); got.Code != http.StatusNotFound {
		t.Errorf("off, its own routes answer nothing: %d %s", got.Code, got.Body.String())
	}
	if strings.Contains(anna.get("/").Body.String(), "/assets/m/cards/") {
		t.Error("off, the workspace loads no script of it")
	}

	if err := database.SetTenantModules(inMain(), []string{module.Documents, "cards"}); err != nil {
		t.Fatal(err)
	}
	if got := anna.get("/api/cards/" + card.ID); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "First card") {
		t.Errorf("on again, the card is back: %d", got.Code)
	}
	if n := findNode(stateOf(t, anna).Collections, card.ID); n == nil {
		t.Error("on again, it lies in Team")
	}
}

// TestAModuleHiddenOrNotAllowed: hidden by a person, its entries and script are gone for them while addresses answer;
// not allowed by the instance, its routes and files are not even registered (ADR-25, ADR-38).
func TestAModuleHiddenOrNotAllowed(t *testing.T) {
	s, _ := cardsSite(t, "")
	anna := newClientWith(t, s, gateHeaders)
	team := anna.sharedCollection(`{"title":"Team"}`)
	card := decode[apiNode](t, anna.post("/api/objects", `{"kind":"card","title":"Card","parent":"`+team.ID+`"}`))
	anna.form("/account/modules", map[string][]string{"hide": {"cards"}})
	st := stateOf(t, anna)
	if m := moduleOf(st.Modules, "cards"); !m.Hidden || len(m.Views)+len(m.Groups) != 0 {
		t.Errorf("hidden: %+v", m)
	}
	if findNode(st.Collections, card.ID) != nil || strings.Contains(anna.get("/").Body.String(), "/assets/m/cards/") {
		t.Error("hidden, no entry and no script")
	}
	if got := anna.get("/api/cards/" + card.ID); got.Code != http.StatusOK {
		t.Errorf("hidden is not off: %d", got.Code)
	}

	strict, _ := cardsSite(t, "documents")
	other := newClientWith(t, strict, gateHeaders)
	if m := moduleOf(stateOf(t, other).Modules, "cards"); m.Allowed {
		t.Errorf("not allowed: %+v", m)
	}
	for _, target := range []string{"/api/cards/x", "/assets/m/cards/script.js"} {
		if got := other.get(target); got.Code != http.StatusNotFound {
			t.Errorf("not allowed, %s: %d", target, got.Code)
		}
	}
	// Not allowed, its paths answer 404 under every method, as while it is off: no 405 tells they are there.
	if got := other.post("/api/cards", ""); got.Code != http.StatusNotFound {
		t.Errorf("not allowed, a change: %d", got.Code)
	}
}

// TestAModuleNotAllowedAnswers404ToEveryMethod: where the instance does not allow a module, each of its paths answers
// 404 to GET, POST, PUT and DELETE, like a module off for the tenant, and the site still starts without it (ADR-38).
func TestAModuleNotAllowedAnswers404ToEveryMethod(t *testing.T) {
	paths := map[string][]string{
		module.Documents:      {"/api/doc/start", "/o/start", "/api/search"},
		module.Files:          {"/api/files/x/tags", "/api/files/x"},
		module.Time:           {"/time", "/time/", "/api/time/absences"},
		module.Sources:        {"/api/sources", "/api/sources/x", "/api/sources/x/secret"},
		module.SearchLearning: {"/api/search/seen", "/admin/search"},
		"cards":               {"/api/cards", "/api/cards/x", "/assets/m/cards/script.js"},
	}
	all := []string{"cards", "stamps"}
	for _, m := range module.All {
		all = append(all, m.ID)
	}
	for id, targets := range paths {
		var allowed []string
		for _, a := range all {
			if a != id {
				allowed = append(allowed, a)
			}
		}
		s, _ := cardsSite(t, strings.Join(allowed, ","))
		for _, target := range targets {
			for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
				if got := s.send(method, target, "", gateHeaders); got.Code != http.StatusNotFound {
					t.Errorf("%s not allowed, %s %s: %d", id, method, target, got.Code)
				}
			}
		}
	}
}

// TestAModuleReadsOnlyThroughTheRights: the Host of a module gives a reader without the right nothing, and an agent
// only what agents may read (ADR-36, ADR-38).
func TestAModuleReadsOnlyThroughTheRights(t *testing.T) {
	s, database := cardsSite(t, "")
	anna := newClientWith(t, s, gateHeaders)
	mine := decode[apiNode](t, anna.post("/api/collections", `{"title":"Mine"}`))
	card := decode[apiNode](t, anna.post("/api/objects", `{"kind":"card","title":"Secret card","parent":"`+mine.ID+`"}`))
	stranger := newClientWith(t, s, merged(bob))
	for _, target := range []string{"/api/cards/" + card.ID, "/api/doc/" + card.ID} {
		if got := stranger.get(target); got.Code != http.StatusNotFound || strings.Contains(got.Body.String(), "Secret") {
			t.Errorf("a reader without the right, %s: %d %s", target, got.Code, got.Body.String())
		}
	}
	if got := stranger.get("/api/cards?kind=card"); got.Code != http.StatusOK || strings.Contains(got.Body.String(), "Secret") {
		t.Errorf("a reader without the right lists the cards: %d %s", got.Code, got.Body.String())
	}
	if got := anna.get("/api/cards?kind=card"); !strings.Contains(got.Body.String(), "Secret card") {
		t.Errorf("anna lists her card: %d %s", got.Code, got.Body.String())
	}
	stamp := decode[apiNode](t, anna.post("/api/objects", `{"kind":"stamp","title":"Secret stamp","parent":"`+mine.ID+`"}`))
	for _, kind := range []string{"page", "stamp"} {
		if got := anna.get("/api/cards?kind=" + kind); got.Code != http.StatusBadRequest || strings.Contains(got.Body.String(), "Secret") {
			t.Errorf("a module lists only its own kinds, not %s: %d %s", kind, got.Code, got.Body.String())
		}
	}
	if got := anna.get("/api/cards/" + stamp.ID); got.Code != http.StatusOK {
		t.Errorf("a module reads an object anna may read: %d %s", got.Code, got.Body.String())
	}
	if err := database.SetTenantModules(inMain(), []string{module.Documents, "cards"}); err != nil {
		t.Fatal(err)
	}
	if got := anna.get("/api/cards/" + stamp.ID); got.Code != http.StatusNotFound || strings.Contains(got.Body.String(), "Secret") {
		t.Errorf("a module reads no object of a module that is off: %d %s", got.Code, got.Body.String())
	}
	// A reader of Mine may not make anything in it, through the core or through the module.
	if got := anna.do(http.MethodPut, "/api/objects/"+mine.ID+"/grants", "application/json", `{"kind":"tenant","role":"read"}`); got.Code != http.StatusNoContent {
		t.Fatalf("everyone reads Mine: %d %s", got.Code, got.Body.String())
	}
	reader := newClientWith(t, s, merged(bob))
	if got := reader.get("/api/cards/" + card.ID); got.Code != http.StatusOK {
		t.Errorf("a reader reads the card: %d", got.Code)
	}
	for _, target := range []string{"/api/objects", "/api/cards?kind=card&in=" + mine.ID} {
		if got := reader.post(target, `{"kind":"card","title":"Theirs","parent":"`+mine.ID+`"}`); got.Code != http.StatusForbidden {
			t.Errorf("a reader makes a card, %s: %d %s", target, got.Code, got.Body.String())
		}
	}
	if got := anna.do(http.MethodPut, "/api/objects/"+mine.ID+"/grants", "application/json", `{"kind":"tenant","role":""}`); got.Code != http.StatusNoContent {
		t.Fatalf("Mine for anna again: %d %s", got.Code, got.Body.String())
	}
	if got := stranger.post("/api/objects", `{"kind":"card","title":"Theirs","parent":"`+mine.ID+`"}`); got.Code != http.StatusNotFound && got.Code != http.StatusForbidden {
		t.Errorf("a stranger makes a card in Mine: %d", got.Code)
	}
	if got := stranger.post("/api/cards?kind=card&in="+mine.ID, ""); got.Code != http.StatusNotFound && got.Code != http.StatusForbidden {
		t.Errorf("a stranger makes a card through the module: %d", got.Code)
	}
	agent := newClientWith(t, s, merged2(gateHeaders, map[string]string{"Remote-Auth": "oauth"}))
	if got := agent.get("/api/cards/" + card.ID); got.Code != http.StatusOK {
		t.Errorf("anna's agent reads what anna lets agents read: %d", got.Code)
	}
	if got := agent.get("/api/cards?kind=card"); !strings.Contains(got.Body.String(), "Secret card") {
		t.Errorf("anna's agent lists what anna lets agents read: %d %s", got.Code, got.Body.String())
	}
	if got := anna.do(http.MethodPut, "/api/objects/"+mine.ID+"/grants", "application/json", `{"kind":"agents","actions":{"read":"deny"}}`); got.Code != http.StatusNoContent {
		t.Fatalf("no agents: %d %s", got.Code, got.Body.String())
	}
	if got := agent.get("/api/cards/" + card.ID); got.Code != http.StatusNotFound || strings.Contains(got.Body.String(), "Secret") {
		t.Errorf("agents may not read it: %d %s", got.Code, got.Body.String())
	}
	if got := agent.get("/api/cards?kind=card"); got.Code != http.StatusOK || strings.Contains(got.Body.String(), "Secret") {
		t.Errorf("agents may not list it: %d %s", got.Code, got.Body.String())
	}
	if got := agent.post("/api/cards?kind=card&in="+mine.ID, ""); got.Code == http.StatusCreated {
		t.Error("an agent makes a card where agents may not read")
	}
}

// TestPluginsAreChecked: a plugin whose module the policy does not know, or a kind of the core, stops the start.
func TestPluginsAreChecked(t *testing.T) {
	policy, _ := module.ParsePolicy("")
	if _, err := New(nil, nil, Options{Plugins: []Plugin{cardsPlugin()}, Modules: policy}); err == nil {
		t.Error("a plugin the policy does not know")
	}
	bad := cardsPlugin()
	bad.Module.Kinds = []module.Kind{{ID: "page"}}
	if _, err := New(nil, nil, Options{Plugins: []Plugin{bad}}); err == nil {
		t.Error("a module with a kind of the core")
	}
	if db.AddKinds("page") == nil || db.AddKinds("Card!") == nil {
		t.Error("the database refuses a kind of the core and one of a wrong form")
	}
}

// TestCardsAreFoundWhileTheirModuleIsOn: the search of the database finds a card by its title, typed with its kind, and
// leaves it out while its module is off or hidden, before the limit (ADR-38).
func TestCardsAreFoundWhileTheirModuleIsOn(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	database, err := db.Open(ctx, pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	p := cardsPlugin()
	policy, err := module.ParsePolicy("", p.Module)
	if err != nil {
		t.Fatal(err)
	}
	options := Options{DB: database, Plugins: []Plugin{p}, Modules: policy}
	s := &searchSite{db: database, site: newSite(t, options, sample)}
	engine := meiliEngine(t)
	log := slog.New(slog.DiscardHandler)
	options.Search = search.NewService(engine, TitleFallback(database, s.store), tenant.Main, log)
	if s.http, err = New(s.store, log, options); err != nil {
		t.Fatal(err)
	}
	s.indexer = search.NewIndexer(engine, database, tenant.Main, log, database.SearchSource())
	if err := s.indexer.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = engine.Drop(context.Background(), tenant.Main) })
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	card := decode[apiNode](t, s.send(http.MethodPost, "/api/objects", `{"kind":"card","title":"Quittenkarte","parent":"`+team.ID+`"}`, sameSite))
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Quittenkarte als Seite","parent":"`+team.ID+`"}`, sameSite))
	s.drain()
	ids := func(r apiSearchResult) []string {
		var out []string
		for _, h := range r.Hits {
			out = append(out, h.ID+":"+h.Kind)
		}
		return out
	}
	if got := ids(s.find("q=Quittenkarte", nil)); !slices.Contains(got, card.ID+":card") || !slices.Contains(got, page.ID+":page") {
		t.Errorf("on, the card is found with its kind: %v", got)
	}
	if err := database.SetTenantModules(inMain(), []string{module.Documents}); err != nil {
		t.Fatal(err)
	}
	if got := ids(s.find("q=Quittenkarte&limit=1", nil)); !slices.Equal(got, []string{page.ID + ":page"}) {
		t.Errorf("off, only the page, and the limit holds it: %v", got)
	}
	if err := database.SetTenantModules(inMain(), []string{module.Documents, "cards"}); err != nil {
		t.Fatal(err)
	}
	s.send(http.MethodPost, "/account/modules", "hide=cards", map[string]string{"Sec-Fetch-Site": "same-origin", "Content-Type": "application/x-www-form-urlencoded"})
	if got := ids(s.find("q=Quittenkarte", nil)); slices.Contains(got, card.ID+":card") {
		t.Errorf("hidden, the card is not found: %v", got)
	}
}

// TestCardsMoveCopyAndGoToTheTrash: an object of a module moves, is copied and goes into the trash and back like any
// object without content of its own (ADR-38).
func TestCardsMoveCopyAndGoToTheTrash(t *testing.T) {
	s, _ := cardsSite(t, "")
	anna := newClientWith(t, s, gateHeaders)
	team := anna.sharedCollection(`{"title":"Team"}`)
	other := anna.sharedCollection(`{"title":"Other"}`)
	card := decode[apiNode](t, anna.post("/api/objects", `{"kind":"card","title":"Card","parent":"`+team.ID+`"}`))
	if got := anna.post("/api/objects/"+card.ID+"/move", `{"parent":"`+other.ID+`"}`); got.Code != http.StatusOK {
		t.Fatalf("move: %d %s", got.Code, got.Body.String())
	}
	st := stateOf(t, anna)
	if findNode(findNode(st.Collections, other.ID).Kids, card.ID) == nil {
		t.Error("the card lies in Other")
	}
	copied := anna.post("/api/objects/"+card.ID+"/copy", `{"parent":"`+team.ID+`"}`)
	if copied.Code != http.StatusCreated && copied.Code != http.StatusOK {
		t.Fatalf("copy: %d %s", copied.Code, copied.Body.String())
	}
	if c := decode[apiNode](t, copied); c.Kind != "card" {
		t.Errorf("the copy is a card: %+v", c)
	}
	if got := anna.do(http.MethodDelete, "/api/objects/"+card.ID, "", ""); got.Code != http.StatusOK && got.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", got.Code, got.Body.String())
	}
	if got := anna.get("/api/cards/" + card.ID); got.Code != http.StatusNotFound {
		t.Errorf("in the trash: %d", got.Code)
	}
	if got := anna.post("/api/trash/"+card.ID+"/restore", ""); got.Code != http.StatusOK && got.Code != http.StatusNoContent {
		t.Fatalf("restore: %d %s", got.Code, got.Body.String())
	}
	if got := anna.get("/api/cards/" + card.ID); got.Code != http.StatusOK {
		t.Errorf("restored: %d", got.Code)
	}
	page := decode[apiNode](t, anna.post("/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`))
	if got := anna.post("/api/objects/"+page.ID+"/move", `{"parent":"`+card.ID+`"}`); got.Code != http.StatusBadRequest {
		t.Errorf("nothing moves into a card: %d %s", got.Code, got.Body.String())
	}
	if got := anna.post("/api/objects/"+page.ID+"/copy", `{"parent":"`+card.ID+`"}`); got.Code != http.StatusBadRequest {
		t.Errorf("nothing is copied into a card: %d %s", got.Code, got.Body.String())
	}
	if got := s.importZip(card.ID, zipOf(t, map[string]string{"a.md": "# A\n"}), nil, gateHeaders); got.Code != http.StatusBadRequest {
		t.Errorf("no zip is brought into a card: %d %s", got.Code, got.Body.String())
	}
}

// TestTheZipLeavesOutObjectsOfModules: the zip of the web holds normal files, so a card is left out and named in a note
// the import passes over (ADR-38).
func TestTheZipLeavesOutObjectsOfModules(t *testing.T) {
	s, _ := cardsSite(t, "")
	anna := newClientWith(t, s, gateHeaders)
	team := anna.sharedCollection(`{"title":"Team"}`)
	card := decode[apiNode](t, anna.post("/api/objects", `{"kind":"card","title":"Pinned card","parent":"`+team.ID+`"}`))
	anna.post("/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`)
	got := anna.get("/api/objects/" + team.ID + "/export")
	if got.Code != http.StatusOK {
		t.Fatalf("export: %d %s", got.Code, got.Body.String())
	}
	archive, err := zip.NewReader(bytes.NewReader(got.Body.Bytes()), int64(got.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	note := ""
	for _, f := range archive.File {
		names = append(names, f.Name)
		if f.Name == LeftOutNote {
			r, _ := f.Open()
			data, _ := io.ReadAll(r)
			note = string(data)
		}
	}
	if !strings.Contains(note, "Pinned card (card)") || slices.ContainsFunc(names, func(n string) bool { return strings.Contains(n, "Pinned") }) {
		t.Errorf("the card is named, not written: %v %q", names, note)
	}
	if !slices.ContainsFunc(names, func(n string) bool { return strings.HasSuffix(n, "Plan.md") }) {
		t.Errorf("the page is there: %v", names)
	}
	if got := anna.get("/api/objects/" + card.ID + "/export"); got.Code != http.StatusBadRequest {
		t.Errorf("a card alone is no zip: %d", got.Code)
	}
}

// TestTheFilesOfABuiltInModule: a built-in module brings its script by its folder in modassets, through the same
// register as a plugin: served and named only while it is on, not named while hidden, 404 under every method where the
// instance does not allow it, and a folder for no module stops the start (ADR-38).
func TestTheFilesOfABuiltInModule(t *testing.T) {
	files := fstest.MapFS{"sources/script.js": {Data: []byte("UDModules.register({id: 'sources'});\n")}}
	s, database := dbSite(t, Options{ModuleFiles: files})
	anna := newClientWith(t, s, gateHeaders)
	const script = "/assets/m/sources/script.js"
	// Sources is off by default: neither served nor named.
	if got := anna.get(script); got.Code != http.StatusNotFound {
		t.Errorf("off, its script: %d", got.Code)
	}
	if strings.Contains(anna.get("/").Body.String(), script) {
		t.Error("off, the workspace names its script")
	}
	if err := database.SetTenantModules(inMain(), []string{module.Documents, module.Sources}); err != nil {
		t.Fatal(err)
	}
	if got := anna.get(script); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "UDModules.register") {
		t.Errorf("on, its script: %d", got.Code)
	}
	if page := anna.get("/").Body.String(); !strings.Contains(page, `src="`+script+`?v=`) || strings.Index(page, script) > strings.Index(page, "demo.js") {
		t.Error("on, the workspace loads its script before the shell")
	}
	if got := s.getWith(script, map[string]string{}); got.Code == http.StatusOK {
		t.Errorf("without a sign-in: %d", got.Code)
	}
	s.send(http.MethodPost, "/account/modules", "hide=sources", map[string]string{"Sec-Fetch-Site": "same-origin", "Content-Type": "application/x-www-form-urlencoded"})
	if strings.Contains(anna.get("/").Body.String(), script) {
		t.Error("hidden, the workspace names its script")
	}
	policy, err := module.ParsePolicy(module.Documents)
	if err != nil {
		t.Fatal(err)
	}
	strict := newSite(t, Options{DB: database, Modules: policy, ModuleFiles: files}, sample)
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		if got := strict.send(method, script, "", gateHeaders); got.Code != http.StatusNotFound {
			t.Errorf("not allowed, %s: %d", method, got.Code)
		}
	}
	if _, err := New(nil, slog.New(slog.DiscardHandler), Options{ModuleFiles: fstest.MapFS{"nosuch/script.js": {Data: []byte("x")}}}); err == nil {
		t.Error("a folder for no module starts")
	}
}
