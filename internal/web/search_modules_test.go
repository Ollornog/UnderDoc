// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/files"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/search"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// foundIDs are the objects a search over the API names for a person.
func foundIDs(t *testing.T, s *site, query string, headers map[string]string) []string {
	t.Helper()
	got := s.getWith("/api/search?q="+query, merged(headers))
	if got.Code != http.StatusOK {
		t.Fatalf("search %s = %d %s", query, got.Code, got.Body)
	}
	out := []string{}
	for _, h := range decode[apiSearchResult](t, got).Hits {
		out = append(out, h.ID)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// userID is the account of the requests without headers: anna.
func userID(t *testing.T, s *site) string {
	t.Helper()
	return decode[struct{ User struct{ ID string } }](t, s.get("/api/state")).User.ID
}

func sorted(ids ...string) []string {
	out := append([]string{}, ids...)
	slices.Sort(out)
	return out
}

// TestSearchOfAModuleThatIsOff (T-94): without a search service too, what belongs to a module that is off for the
// workspace, or hidden by the person, is not found: by the title of a page or a file, and of a file shared on its own,
// whose folder the finder may not read.
func TestSearchOfAModuleThatIsOff(t *testing.T) {
	s := withFiles(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	s.send(http.MethodGet, "/api/state", "", bob)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Pumpe Plan","parent":"`+team.ID+`"}`, sameSite)).ID
	// A collection of anna's own, of which bob reads one file.
	offers := decode[struct{ ID string }](t, s.send(http.MethodPost, "/api/files/collections", `{"title":"Angebote"}`, sameSite)).ID
	file := decode[finished](t, s.put(nil, `"parent":"`+offers+`"`, "Pumpe.txt", []byte("an offer\n"), 1<<16)).ID
	if got := s.send(http.MethodPut, "/api/objects/"+file+"/grants", `{"kind":"person","who":"1002","actions":{"read":"allow"}}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("grant = %d %s", got.Code, got.Body)
	}
	check := func(when string, who map[string]string, want []string) {
		t.Helper()
		if got := foundIDs(t, s.site, "Pumpe", who); !slices.Equal(got, want) {
			t.Errorf("%s: found %q, want %q", when, got, want)
		}
	}
	both := sorted(page, file)
	check("all on", sameSite, both)
	check("all on, bob", bob, both)
	on := func(modules ...string) {
		t.Helper()
		if err := s.db.SetTenantModules(inMain(), modules); err != nil {
			t.Fatal(err)
		}
	}
	on(module.Documents)
	check("files off", sameSite, []string{page})
	check("files off, bob with one file shared", bob, []string{page})
	// Without the documents the workspace has no search at all (ADR-25).
	on(module.Files)
	if got := s.getWith("/api/search?q=Pumpe", merged(sameSite)); got.Code != http.StatusNotFound {
		t.Errorf("documents off: search = %d %s", got.Code, got.Body)
	}
	on(module.Documents, module.Files)
	check("archived spaces included, all on", sameSite, both)
	if err := s.db.SetHiddenModules(inMain(), userID(t, s.site), []string{module.Files}); err != nil {
		t.Fatal(err)
	}
	check("files hidden by anna", sameSite, []string{page})
	check("files hidden by anna, bob", bob, both)
	if got := foundIDs(t, s.site, "Pumpe&archive=1", sameSite); !slices.Equal(got, []string{page}) {
		t.Errorf("files hidden, the archive asked too: found %q", got)
	}
	// A person who hides the documents keeps the search, without them: the pages of the folder source belong to them
	// too.
	if got := foundIDs(t, s.site, "Network", sameSite); !slices.Equal(got, []string{"plan"}) {
		t.Errorf("the folder source: found %q", got)
	}
	if err := s.db.SetHiddenModules(inMain(), userID(t, s.site), []string{module.Documents}); err != nil {
		t.Fatal(err)
	}
	check("documents hidden by anna", sameSite, []string{file})
	check("documents hidden by anna, bob", bob, both)
	if got := foundIDs(t, s.site, "Network", sameSite); len(got) != 0 {
		t.Errorf("documents hidden: the folder source is still found: %q", got)
	}
}

// TestSearchThroughTheServiceOfAModuleThatIsOff (T-94): with a search service, the text of a file is not found and not
// counted while Files is off, the attachment of a page stays with the documents, and with those off the file alone is
// found.
func TestSearchThroughTheServiceOfAModuleThatIsOff(t *testing.T) {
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

	team := f.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, f.send(http.MethodPost, "/api/pages", `{"title":"Betrieb","parent":"`+team.ID+`"}`, sameSite)).ID
	addBlocks(t, f.site, page, "Die Schranke meldet einen Fehler.")
	mine := f.root(nil, db.RootUser)
	file := decode[finished](t, f.put(nil, `"parent":"`+mine.ID+`"`, "protokoll.pdf", []byte("%PDF-1.7 scan"), 64)).ID
	attached := decode[finished](t, f.put(nil, `"page":"`+page+`"`, "scan.pdf", []byte("%PDF-1.7 other"), 64))
	if got := f.send(http.MethodPut, "/api/files/"+file+"/text", `{"text":"Schranke Nord klemmt."}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("the text = %d %s", got.Code, got.Body)
	}
	anna := userID(t, f.site)
	a, err := f.db.GetAttachment(inMain(), page, attached.Attach, anna)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.FinishTextJob(inMain(), db.TextJob{Blob: a.Blob, Way: files.TextServer, Account: anna, ContentType: a.ContentType}, files.TextServer, "Zettel zur Zentrale.", nil); err != nil {
		t.Fatal(err)
	}
	if err := indexer.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	check := func(when, query string, want []string) apiSearchResult {
		t.Helper()
		if got := foundIDs(t, f.site, query, sameSite); !slices.Equal(got, want) {
			t.Errorf("%s, %s: found %q, want %q", when, query, got, want)
		}
		return decode[apiSearchResult](t, f.getWith("/api/search?q="+query, merged(sameSite)))
	}
	check("all on", "Schranke", sorted(page, file))
	check("all on", "Zentrale", []string{page})
	on := func(modules ...string) {
		t.Helper()
		if err := f.db.SetTenantModules(inMain(), modules); err != nil {
			t.Fatal(err)
		}
	}
	on(module.Documents)
	got := check("files off", "Schranke", []string{page})
	for _, facet := range got.Facets[search.FacetType] {
		if facet.Value == search.TypeFile {
			t.Errorf("files off: the file is still counted: %+v", got.Facets[search.FacetType])
		}
	}
	for _, facet := range got.Facets[search.FacetCollection] {
		if facet.Value == mine.ID {
			t.Errorf("files off: the folder of anna is still counted: %+v", got.Facets[search.FacetCollection])
		}
	}
	check("files off: the attachment of a page is part of the documents", "Zentrale", []string{page})
	on(module.Documents, module.Files)
	if err := f.db.SetHiddenModules(inMain(), anna, []string{module.Documents}); err != nil {
		t.Fatal(err)
	}
	got = check("documents hidden", "Schranke", []string{file})
	for _, facet := range got.Facets[search.FacetType] {
		if facet.Value == search.TypePage {
			t.Errorf("documents hidden: the page is still counted: %+v", got.Facets[search.FacetType])
		}
	}
	got = check("documents hidden: nor the attachment of a page", "Zentrale", []string{})
	if len(got.Facets[search.FacetType]) != 0 {
		t.Errorf("documents hidden: the attachment is still counted: %+v", got.Facets[search.FacetType])
	}
}

// TestSearchKeepsTheObjectsOfModulesWithoutTheDocuments (T-94): the kinds of further modules lie with the documents but
// belong to their own modules: a person who hides the documents still finds them.
func TestSearchKeepsTheObjectsOfModulesWithoutTheDocuments(t *testing.T) {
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
	s := newSite(t, options, sample)
	engine := meiliEngine(t)
	log := slog.New(slog.DiscardHandler)
	options.Search = search.NewService(engine, TitleFallback(database, s.store), tenant.Main, log)
	if s.http, err = New(s.store, log, options); err != nil {
		t.Fatal(err)
	}
	indexer := search.NewIndexer(engine, database, tenant.Main, log, database.SearchSource())
	if err := indexer.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = engine.Drop(context.Background(), tenant.Main) })
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	card := decode[apiNode](t, s.send(http.MethodPost, "/api/objects", `{"kind":"card","title":"Quittenkarte","parent":"`+team.ID+`"}`, sameSite)).ID
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Quittenkarte als Seite","parent":"`+team.ID+`"}`, sameSite)).ID
	if err := indexer.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	if got := foundIDs(t, s, "Quittenkarte", sameSite); !slices.Equal(got, sorted(card, page)) {
		t.Errorf("all on: found %q", got)
	}
	if err := database.SetHiddenModules(inMain(), userID(t, s), []string{module.Documents}); err != nil {
		t.Fatal(err)
	}
	if got := foundIDs(t, s, "Quittenkarte", sameSite); !slices.Equal(got, []string{card}) {
		t.Errorf("documents hidden: found %q, want the card %q", got, card)
	}
}

// TestTheTitleSearchFindsObjectsOfModulesWhileTheyAreOn (T-94): without a search service too, an object of a kind of a
// module is found while its module is on and not hidden; while it is, it takes no place of the limit.
func TestTheTitleSearchFindsObjectsOfModulesWhileTheyAreOn(t *testing.T) {
	s, database := cardsSite(t, "")
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Quittenseite","parent":"`+team.ID+`"}`, sameSite)).ID
	card := decode[apiNode](t, s.send(http.MethodPost, "/api/objects", `{"kind":"card","title":"Quittenkarte","parent":"`+team.ID+`"}`, sameSite)).ID
	check := func(when, query string, want []string) {
		t.Helper()
		if got := foundIDs(t, s, query, sameSite); !slices.Equal(got, want) {
			t.Errorf("%s: found %q, want %q", when, got, want)
		}
	}
	check("on", "Quitten", sorted(card, page))
	if err := database.SetTenantModules(inMain(), []string{module.Documents}); err != nil {
		t.Fatal(err)
	}
	// The card is the newer one and would come first: it must not fill the limit.
	check("off", "Quitten&limit=1", []string{page})
	if err := database.SetTenantModules(inMain(), []string{module.Documents, "cards"}); err != nil {
		t.Fatal(err)
	}
	if err := database.SetHiddenModules(inMain(), userID(t, s), []string{"cards"}); err != nil {
		t.Fatal(err)
	}
	check("hidden", "Quitten&limit=1", []string{page})
	if err := database.SetHiddenModules(inMain(), userID(t, s), []string{module.Documents}); err != nil {
		t.Fatal(err)
	}
	check("documents hidden", "Quitten", []string{card})
}

// TestTheTitleSearchKeepsItsLimitForWhatItShows (T-137): without a search service, what an archived space or a module
// that is off holds takes no place of the limit, though it is newer and would come first.
func TestTheTitleSearchKeepsItsLimitForWhatItShows(t *testing.T) {
	s := withFiles(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	create := func(parent string) string {
		t.Helper()
		return decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Pumpe","parent":"`+parent+`"}`, sameSite)).ID
	}
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	old := s.sharedCollection(`{"title":"Old"}`, sameSite)
	page := create(team.ID)
	for range 3 {
		create(old.ID)
	}
	if got := archive(s.site, old.ID, true, sameSite); got != http.StatusNoContent {
		t.Fatalf("archive = %d", got)
	}
	if got := foundIDs(t, s.site, "Pumpe&limit=1", sameSite); !slices.Equal(got, []string{page}) {
		t.Errorf("the archived pages fill the limit: %q, want %q", got, page)
	}
	offers := decode[struct{ ID string }](t, s.send(http.MethodPost, "/api/files/collections", `{"title":"Angebote"}`, sameSite)).ID
	for i, name := range []string{"Pumpe 1.txt", "Pumpe 2.txt", "Pumpe 3.txt"} {
		s.put(nil, `"parent":"`+offers+`"`, name, []byte{'a' + byte(i)}, 1<<16)
	}
	if err := s.db.SetTenantModules(inMain(), []string{module.Documents}); err != nil {
		t.Fatal(err)
	}
	if got := foundIDs(t, s.site, "Pumpe&limit=1", sameSite); !slices.Equal(got, []string{page}) {
		t.Errorf("the files of the module that is off fill the limit: %q, want %q", got, page)
	}
}
