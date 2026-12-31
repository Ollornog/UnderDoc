// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/library"
	"github.com/Ollornog/UnderDoc/internal/search"
	"github.com/Ollornog/UnderDoc/internal/search/meili"
	"github.com/Ollornog/UnderDoc/internal/search/opensearch"
	"github.com/Ollornog/UnderDoc/internal/search/searchtest"
	"github.com/Ollornog/UnderDoc/internal/sheet"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

type searchSite struct {
	*site
	indexer *search.Indexer
	db      *db.DB
}

// withSearch is a site with a database and the search service set up as serve does it, over the given engine (nil: none).
// A gate may be given, for a site whose gate is configured otherwise (B-3).
func withSearch(t *testing.T, engine search.Engine, gate ...*account.Gate) *searchSite {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	database, err := db.Open(ctx, pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	s := &searchSite{db: database}
	options := Options{DB: database}
	if len(gate) > 0 {
		options.GateClient = gate[0]
	}
	s.site = newSite(t, options, sample)
	log := slog.New(slog.DiscardHandler)
	service := search.NewService(engine, TitleFallback(database, s.store), tenant.Main, log)
	options.Search = service
	handler, err := New(s.store, log, options)
	if err != nil {
		t.Fatal(err)
	}
	s.http = handler
	if engine != nil {
		s.indexer = search.NewIndexer(engine, database, tenant.Main, log, database.SearchSource(), s.store.SearchSource())
		awaitIndex(ctx, t, s.indexer)
		t.Cleanup(func() { _ = engine.Drop(context.Background(), tenant.Main) })
		s.store.Watch(func(ids []string) {
			keys := make([]search.Key, len(ids))
			for i, id := range ids {
				keys[i] = search.Key{Source: library.SourceFolder, Key: id}
			}
			if err := database.Enqueue(ctx, keys); err != nil {
				t.Error(err)
			}
		})
	}
	return s
}

// awaitIndex waits until the index is ready, as serve does (Indexer.Run): Prepare until it succeeds. A service under
// load may take longer to make an index than one request of the engine waits (B-20), and goes on making it then. The
// application never gives up; a test does, so a broken service still fails it.
func awaitIndex(ctx context.Context, t *testing.T, indexer *search.Indexer) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	for {
		err := indexer.Prepare(ctx)
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		t.Log("the index is not ready yet:", err)
		time.Sleep(time.Second)
	}
}

func (s *searchSite) drain() {
	s.t.Helper()
	if err := s.indexer.Drain(tenant.With(context.Background(), tenant.Main)); err != nil {
		s.t.Fatal(err)
	}
}

func (s *searchSite) find(query string, headers map[string]string) apiSearchResult {
	s.t.Helper()
	return decode[apiSearchResult](s.t, s.getWith("/api/search?"+query, merged(headers)))
}

func meiliEngine(t *testing.T) search.Engine {
	return meili.New(searchtest.URL(t, searchtest.EnvMeilisearch), "", searchtest.Prefix())
}

func addBlocks(t *testing.T, s *site, pageID string, bodies ...string) []string {
	t.Helper()
	var ids []string
	after := ""
	for _, body := range bodies {
		created := decode[apiBlock](t, s.send(http.MethodPost, "/api/pages/"+pageID+"/blocks", `{"after":"`+after+`","md":`+string(must(json.Marshal(body)))+`}`, sameSite))
		after = created.ID
		ids = append(ids, created.ID)
	}
	return ids
}

func TestSearchThroughTheService(t *testing.T) {
	s := withSearch(t, meiliEngine(t))
	team := s.sharedCollection(`{"title":"Filiale"}`, sameSite)
	handbook := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Kasse bedienen","parent":"`+team.ID+`"}`, sameSite))
	blocks := addBlocks(t, s.site, handbook.ID, "Die Kasse ist das wichtigste Werkzeug.", "## Kartenzahlung",
		"Karte vorhalten, PIN eingeben.", "## Fehler", "Bei E-1042 das Terminal neu starten.")
	state := decode[apiState](t, s.get("/api/state"))
	notes := state.Collections[0].ID
	private := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Notiz zur Kartenzahlung","parent":"`+notes+`"}`, sameSite))
	addBlocks(t, s.site, private.ID, "Nur für mich.")
	s.drain()

	result := s.find("q=Kartenzahlung", nil)
	if result.Engine != "meilisearch" || result.Notice != "" || len(result.Hits) != 2 {
		t.Fatalf("the service answers with both pages: %+v", result)
	}
	if hit := result.Hits[0]; hit.ID != private.ID {
		t.Errorf("the title before a heading: %+v", result.Hits)
	}
	if hit := result.Hits[1]; hit.ID != handbook.ID || hit.Anchor != blocks[1] || hit.Heading != "Kartenzahlung" || hit.Place != "Filiale" {
		t.Errorf("a hit opens at the block of its section: %+v", hit)
	}
	if got := s.find("q=Kartenzahlung", bob); len(got.Hits) != 1 || got.Hits[0].ID != handbook.ID {
		t.Errorf("bob never finds Anna's private notes: %+v", got.Hits)
	}
	// A page only the group editors reads (ADR-29): carl finds it through his group, bob does not.
	s.send(http.MethodGet, "/api/state", "", carlOf)
	board := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Vorstandsbeschluss","parent":"`+team.ID+`"}`, sameSite))
	addBlocks(t, s.site, board.ID, "Beschlossen.")
	s.send(http.MethodPut, "/api/objects/"+board.ID+"/inherit", `{"inherit":false}`, sameSite)
	s.send(http.MethodPut, "/api/objects/"+board.ID+"/grants", `{"kind":"tenant","role":""}`, sameSite)
	editors := ""
	for _, g := range decode[struct {
		Groups []apiGroup `json:"groups"`
	}](t, s.get("/api/people")).Groups {
		if g.Name == "editors" {
			editors = g.ID
		}
	}
	if got := s.send(http.MethodPut, "/api/objects/"+board.ID+"/grants", `{"kind":"group","who":"`+editors+`","role":"read"}`, sameSite).Code; got != http.StatusNoContent {
		t.Fatalf("grant to editors = %d", got)
	}
	s.drain()
	if got := s.find("q=Vorstandsbeschluss", carlOf); len(got.Hits) != 1 || got.Hits[0].ID != board.ID {
		t.Errorf("carl finds the page of his group: %+v", got.Hits)
	}
	if got := s.find("q=Vorstandsbeschluss", bob); len(got.Hits) != 0 {
		t.Errorf("bob does not: %+v", got.Hits)
	}
	code := s.find("q=E-1042", nil)
	if len(code.Hits) != 1 || code.Hits[0].Anchor != blocks[3] || !code.Hits[0].Code || !strings.Contains(code.Hits[0].Snippet, "<mark>E-1042</mark>") {
		t.Errorf("a code finds its section, marked: %+v", code.Hits)
	}
	if got := s.find("q=E-1043", nil); len(got.Hits) != 0 {
		t.Errorf("a code one digit off finds nothing: %+v", got.Hits)
	}
	// The folder is searched too.
	if got := s.find("q=router", nil); len(got.Hits) == 0 || got.Hits[0].ID != "plan" {
		t.Errorf("the pages of the folder are in the index: %+v", got.Hits)
	}
	// Filters, and the choices they offer.
	filtered := s.find("q=Kartenzahlung&collection="+team.ID, nil)
	if len(filtered.Hits) != 1 || filtered.Hits[0].ID != handbook.ID {
		t.Errorf("filter by collection: %+v", filtered.Hits)
	}
	var names []string
	for _, f := range result.Facets["collection"] {
		names = append(names, f.Label)
	}
	if !strings.Contains(strings.Join(names, ","), "Filiale") || !strings.Contains(strings.Join(names, ","), "My notes") {
		t.Errorf("the collection filter offers their names: %+v", result.Facets)
	}

	// A change reaches the index through the queue; the trash leaves it.
	s.send(http.MethodPut, "/api/pages/"+handbook.ID+"/blocks/"+blocks[4], `{"md":"Bei E-1050 Papier nachlegen."}`, sameSite)
	s.send(http.MethodDelete, "/api/objects/"+private.ID, "", sameSite)
	s.drain()
	if got := s.find("q=E-1042", nil); len(got.Hits) != 0 {
		t.Errorf("the old text is gone from the index: %+v", got.Hits)
	}
	if got := s.find("q=Kartenzahlung", nil); len(got.Hits) != 1 {
		t.Errorf("what is in the trash is not found: %+v", got.Hits)
	}
}

func TestSearchWithoutService(t *testing.T) {
	s := withSearch(t, nil)
	team := s.sharedCollection(`{"title":"Filiale"}`, sameSite)
	decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Kartenzahlung","parent":"`+team.ID+`"}`, sameSite))
	result := s.find("q=kartenzahlung", nil)
	if result.Engine != search.EngineTitles || result.Notice != search.NoticeNoService || len(result.Hits) != 1 || result.Hits[0].Place != "Filiale" {
		t.Errorf("without a search service, titles are searched, and the answer says so: %+v", result)
	}
	if got := s.find("q=network", nil); len(got.Hits) != 1 || got.Hits[0].ID != "plan" {
		t.Errorf("titles of the folder too: %+v", got.Hits)
	}
	if got := s.find("tag=nothing-has-it", nil); len(got.Hits) != 0 || got.Notice != search.NoticeNoService {
		t.Errorf("a tag alone lists what carries it: %+v", got)
	}
}

func TestSearchServiceDown(t *testing.T) {
	// Nothing listens there: the request is refused at once.
	s := withSearch(t, nil)
	down := meili.New("http://127.0.0.1:1", "", "down")
	options := Options{DB: s.db, Search: search.NewService(down, TitleFallback(s.db, s.store), tenant.Main, slog.New(slog.DiscardHandler))}
	handler, err := New(s.store, slog.New(slog.DiscardHandler), options)
	if err != nil {
		t.Fatal(err)
	}
	s.http = handler
	result := s.find("q=network+plan", nil)
	if result.Engine != search.EngineTitles || result.Notice != search.NoticeServiceDown || len(result.Hits) != 1 {
		t.Errorf("a search service that does not answer falls back to titles: %+v", result)
	}
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// TestEveryTenantSearchesItsOwnIndex: each tenant has a queue and an index of its own (ADR-23), and a search finds only
// what its tenant has, also through a code, which no filter of readers could keep apart.
func TestEveryTenantSearchesItsOwnIndex(t *testing.T) {
	inMain := tenant.With(context.Background(), tenant.Main)
	database, err := db.Open(inMain, pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	if _, err := database.CreateTenant(inMain, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	inAcme := tenant.With(context.Background(), "acme")
	engine := meiliEngine(t)
	log := slog.New(slog.DiscardHandler)
	user := account.User{ID: "u-anna", Login: "anna", Name: "Anna"}
	for _, ctx := range []context.Context{inMain, inAcme} {
		id, _ := tenant.From(ctx)
		t.Cleanup(func() { _ = engine.Drop(context.Background(), id) })
		if err := database.SeeAccount(ctx, user); err != nil {
			t.Fatal(err)
		}
		team, err := database.CreateCollection(ctx, user, "Team "+id, "")
		if err != nil {
			t.Fatal(err)
		}
		page, err := database.CreatePage(ctx, user, "Kasse "+id, team.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := database.AddBlock(ctx, page.ID, user.ID, "", "Fehler E-1042 bei "+id); err != nil {
			t.Fatal(err)
		}
		indexer := search.NewIndexer(engine, database, id, log, database.SearchSource())
		if err := indexer.Prepare(ctx); err != nil {
			t.Fatal(err)
		}
		if err := indexer.Drain(ctx); err != nil {
			t.Fatal(err)
		}
	}
	service := search.NewService(engine, TitleFallback(database, nil), tenant.Main, log)
	for _, ctx := range []context.Context{inMain, inAcme} {
		id, _ := tenant.From(ctx)
		for _, q := range []string{"E-1042", "Kasse"} {
			result, err := service.Search(ctx, search.Request{Text: q, Account: user.ID, Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Hits) != 1 || result.Hits[0].Title != "Kasse "+id {
				t.Errorf("%s searching %q finds only its own page: %+v", id, q, result.Hits)
			}
		}
	}
}

// TestFilesAreFoundThroughTheService: the text of a file, read in the browser, reaches the index through the queue of the
// database, and only who may read the file finds it (M-2, ADR-24).
func TestFilesAreFoundThroughTheService(t *testing.T) {
	f := withFiles(t)
	engine := meiliEngine(t)
	log := slog.New(slog.DiscardHandler)
	options := Options{DB: f.db, Store: f.store, TextWays: db.Ways{Browser: true}}
	f.site = newSite(t, options, sample)
	options.Search = search.NewService(engine, TitleFallback(f.db, f.site.store), tenant.Main, log)
	handler, err := New(f.site.store, log, options)
	if err != nil {
		t.Fatal(err)
	}
	f.http = handler
	ctx := tenant.With(context.Background(), tenant.Main)
	indexer := search.NewIndexer(engine, f.db, tenant.Main, log, f.db.SearchSource())
	if err := indexer.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = engine.Drop(context.Background(), tenant.Main) })

	mine := f.root(nil, db.RootUser)
	done := decode[finished](t, f.put(nil, `"parent":"`+mine.ID+`"`, "Wartungsprotokoll.pdf", []byte("%PDF-1.7 scan"), 64))
	if got := f.send(http.MethodPut, "/api/files/"+done.ID+"/text", `{"text":"Schranke Nord meldet E-3301 nach dem Regen."}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("the browser's text: %d %s", got.Code, got.Body)
	}
	if err := indexer.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	find := func(q string, headers map[string]string) apiSearchResult {
		return decode[apiSearchResult](t, f.getWith("/api/search?q="+q, merged(headers)))
	}
	got := find("E-3301", nil)
	if len(got.Hits) != 1 || got.Hits[0].ID != done.ID || got.Hits[0].Kind != search.TypeFile || !got.Hits[0].Code ||
		!strings.Contains(got.Hits[0].Snippet, "<mark>E-3301</mark>") {
		t.Fatalf("the code in the text of the file is found: %+v", got.Hits)
	}
	if got := find("Schranke", nil); len(got.Hits) != 1 || got.Hits[0].ID != done.ID {
		t.Errorf("and a word of it: %+v", got.Hits)
	}
	if got := find("E-3301", bob); len(got.Hits) != 0 {
		t.Errorf("bob never finds what lies in Anna's own folder: %+v", got.Hits)
	}
	if got := find("E-3301&type=file", nil); len(got.Hits) != 1 {
		t.Errorf("the filter by type knows files: %+v", got.Hits)
	}
}

// TestSpreadsheetsAreFoundByTheirCells (ADR-31): the cells of the visible sheets of a workbook are found through each
// search service, a hit names its sheet and opens the range of its rows; hidden sheets, rows and columns are not found,
// the addresses of cells are no codes, and whoever may not read the file finds nothing of it.
func TestSpreadsheetsAreFoundByTheirCells(t *testing.T) {
	// Each engine is made with the t of its subtest, so a missing engine fails that subtest alone.
	engines := map[string]func(t *testing.T) search.Engine{
		"meilisearch": func(t *testing.T) search.Engine { return meiliEngine(t) },
		"opensearch": func(t *testing.T) search.Engine {
			return opensearch.New(searchtest.URL(t, searchtest.EnvOpenSearch), "", "", searchtest.Prefix())
		},
	}
	for name, make := range engines {
		t.Run(name, func(t *testing.T) {
			f := withFiles(t)
			engine := make(t)
			log := slog.New(slog.DiscardHandler)
			options := Options{DB: f.db, Store: f.store}
			options.Sheets = sheet.NewCache(f.store, log)
			f.db.SetSheets(options.Sheets)
			f.site = newSite(t, options, sample)
			options.Search = search.NewService(engine, TitleFallback(f.db, f.site.store), tenant.Main, log)
			handler, err := New(f.site.store, log, options)
			if err != nil {
				t.Fatal(err)
			}
			f.http = handler
			ctx := tenant.With(context.Background(), tenant.Main)
			indexer := search.NewIndexer(engine, f.db, tenant.Main, log, f.db.SearchSource())
			if err := indexer.Prepare(ctx); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = engine.Drop(context.Background(), tenant.Main) })
			mine := f.root(nil, db.RootUser)
			done := decode[finished](t, f.put(nil, `"parent":"`+mine.ID+`"`, "budget.xlsx", sheetFixture(t, "budget.xlsx"), 4096))
			if err := indexer.Drain(ctx); err != nil {
				t.Fatal(err)
			}
			find := func(q string, headers map[string]string) apiSearchResult {
				return decode[apiSearchResult](t, f.getWith("/api/search?q="+q, merged(headers)))
			}
			got := find("Umlauten", nil)
			if len(got.Hits) != 1 || got.Hits[0].ID != done.ID || got.Hits[0].Kind != search.TypeFile || got.Hits[0].Heading != "Odd <&> it's" ||
				got.Hits[0].Anchor != "Odd <&> it's!A1:B2" || !strings.Contains(got.Hits[0].Snippet, "<mark>Umlaut") {
				t.Fatalf("a cell of the workbook: %+v", got.Hits)
			}
			if got := find("Coffee", nil); len(got.Hits) != 1 || got.Hits[0].Heading != "Budget" || got.Hits[0].Anchor != "Budget!A1:H12" {
				t.Errorf("a cell of the first sheet: %+v", got.Hits)
			}
			for _, q := range []string{"secret", "hidden", "A1", "B2"} {
				if got := find(q, nil); len(got.Hits) != 0 {
					t.Errorf("%s is found: %+v", q, got.Hits)
				}
			}
			if got := find("Umlauten", bob); len(got.Hits) != 0 {
				t.Errorf("bob finds Anna's workbook: %+v", got.Hits)
			}
		})
	}
}

// TestFileNotesAreFoundThroughTheService (T-87): words of the summary and of the notes of a file find it through each
// search service, named by where they stand; whoever may not read the file finds nothing, and what is taken out of them
// is no longer found.
func TestFileNotesAreFoundThroughTheService(t *testing.T) {
	// Each engine is made with the t of its subtest, so a missing engine fails that subtest alone.
	engines := map[string]func(t *testing.T) search.Engine{
		"meilisearch": func(t *testing.T) search.Engine { return meiliEngine(t) },
		"opensearch": func(t *testing.T) search.Engine {
			return opensearch.New(searchtest.URL(t, searchtest.EnvOpenSearch), "", "", searchtest.Prefix())
		},
	}
	for name, make := range engines {
		t.Run(name, func(t *testing.T) {
			f := withFiles(t)
			engine := make(t)
			log := slog.New(slog.DiscardHandler)
			options := Options{DB: f.db, Store: f.store}
			f.site = newSite(t, options, sample)
			options.Search = search.NewService(engine, TitleFallback(f.db, f.site.store), tenant.Main, log)
			handler, err := New(f.site.store, log, options)
			if err != nil {
				t.Fatal(err)
			}
			f.http = handler
			ctx := tenant.With(context.Background(), tenant.Main)
			indexer := search.NewIndexer(engine, f.db, tenant.Main, log, f.db.SearchSource())
			if err := indexer.Prepare(ctx); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = engine.Drop(context.Background(), tenant.Main) })
			drain := func() {
				t.Helper()
				if err := indexer.Drain(ctx); err != nil {
					t.Fatal(err)
				}
			}
			f.getWith("/api/state", plain)
			mine := f.root(nil, db.RootUser)
			done := decode[finished](t, f.put(nil, `"parent":"`+mine.ID+`"`, "offer.bin", []byte("\x00\x01"), 64))
			drain()
			find := func(q string, headers map[string]string) apiSearchResult {
				return decode[apiSearchResult](t, f.getWith("/api/search?q="+q, merged(headers)))
			}
			if got := find("Dachziegel", nil); len(got.Hits) != 0 {
				t.Fatalf("before the notes: %+v", got.Hits)
			}
			url := "/api/files/" + done.ID + "/notes"
			if got := f.send(http.MethodPut, url, `{"summary":"Angebot für Dachziegel.","notes":"Rücksprache mit Regenrinnen."}`, sameSite); got.Code != http.StatusOK {
				t.Fatalf("set: %d %s", got.Code, got.Body)
			}
			drain()
			// Meilisearch marks the parts of a compound word one by one.
			unmark := strings.NewReplacer("<mark>", "", "</mark>", "")
			for word, heading := range map[string]string{"Dachziegel": "Summary", "Regenrinnen": "Notes"} {
				got := find(word, nil)
				if len(got.Hits) != 1 || got.Hits[0].ID != done.ID || got.Hits[0].Kind != search.TypeFile || got.Hits[0].Heading != heading ||
					!strings.Contains(got.Hits[0].Snippet, "<mark>") || !strings.Contains(unmark.Replace(got.Hits[0].Snippet), word) {
					t.Errorf("%s: %+v", word, got.Hits)
				}
				if got := find(word, bob); len(got.Hits) != 0 {
					t.Errorf("bob finds %s of Anna's file: %+v", word, got.Hits)
				}
			}
			if got := f.send(http.MethodPut, url, `{"summary":"Angebot für Schindeln."}`, sameSite); got.Code != http.StatusOK {
				t.Fatalf("set: %d %s", got.Code, got.Body)
			}
			drain()
			if got := find("Dachziegel", nil); len(got.Hits) != 0 {
				t.Errorf("a word taken out is still found: %+v", got.Hits)
			}
			if got := find("Schindeln", nil); len(got.Hits) != 1 {
				t.Errorf("the new summary: %+v", got.Hits)
			}
		})
	}
}
