//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/folder"
	"github.com/Ollornog/UnderDoc/internal/library"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/search"
	"github.com/Ollornog/UnderDoc/internal/search/meili"
	"github.com/Ollornog/UnderDoc/internal/search/searchtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// Search learning in the browser (T-25): the results page names the learned synonym that found a hit and offers what
// others also searched; the browser reports a search that stood for a moment and one whose hit was opened, never which
// hit. What three people searched is put into the database directly, as the server would learn it.
func TestSearchLearningInTheBrowser(t *testing.T) {
	ctx, cancel := context.WithCancel(tenant.With(context.Background(), tenant.Main))
	t.Cleanup(cancel)
	database, err := db.Open(ctx, pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	if err := database.SetTenantModules(ctx, []string{module.Documents, module.Files, module.SearchLearning}); err != nil {
		t.Fatal(err)
	}
	engine := meili.New(searchtest.URL(t, searchtest.EnvMeilisearch), "", searchtest.Prefix())
	t.Cleanup(func() { _ = engine.Drop(context.Background(), tenant.Main) })
	log := slog.New(slog.DiscardHandler)
	store := library.NewStore(folder.New(t.TempDir()), log)
	if err := store.Refresh(); err != nil {
		t.Fatal(err)
	}
	indexer := search.NewIndexer(engine, database, tenant.Main, log, database.SearchSource())
	indexer.Poll = 50 * time.Millisecond
	go indexer.Run(ctx)
	b, base := setupWith(t, web.Options{DB: database, Search: search.NewService(engine, web.TitleFallback(database, store), tenant.Main, log)}, nil)

	b.open(base + "/")
	b.ready("")
	makePage(b, "Kassenbuch", "Die Kasse zählt jeden Abend.")
	makePage(b, "Anleitung Laden", "Die Kassa im Laden aufsperren.")
	b.indexed("Kassa")
	for _, who := range []string{"u-1", "u-2", "u-3"} {
		for _, s := range []db.SearchSeen{{Query: "kasse", Found: true}, {Query: "kassa", Found: true, Opened: true}} {
			if err := database.LearnSearch(ctx, who, s); err != nil {
				t.Fatal(err)
			}
		}
	}

	b.open(base + "/")
	b.ready("")
	// What the browser reports is recorded here, beside sending it.
	b.eval(`window.seen = []; const f = window.fetch; window.fetch = (u, o) => { if (String(u).includes('/api/search/seen')) window.seen.push(JSON.parse(o.body)); return f(u, o); }; true`)
	b.press("/", "Slash", 191, 0)
	b.typeText("Kasse")
	if !b.waitFor(`document.querySelectorAll('#sres [data-sact="go"]').length === 2 && document.getElementById('sres').innerText.includes('Also searched for “kassa” (learned, not checked)')`) {
		t.Fatalf("the learned synonym finds the second page, and says so: %s", b.eval(`document.getElementById('sres')?.innerText`))
	}
	if got := b.eval(`[...document.querySelectorAll('#sres [data-sact="go"]')].map(n => n.textContent.trim().slice(0, 15)).join('|')`); !strings.HasPrefix(got, "Kassenbuch") {
		t.Errorf("the query's own hit comes first: %q", got)
	}
	// Once the search stood for a moment: reported, and what others also searched is offered.
	if !b.waitFor(`document.querySelector('[data-related] [data-sact="rel"][data-q="kassa"]') !== null && window.seen.some(s => s.q === 'Kasse' && s.opened === false)`) {
		t.Fatalf("a search that stood is reported and related searches are offered: %s %s", b.eval(`JSON.stringify(window.seen)`), b.eval(`document.getElementById('sres')?.innerText`))
	}
	b.shot("search-learning")
	b.clickOn(`#sres [data-sact="go"]`, 1)
	if !b.waitFor(`window.seen.some(s => s.q === 'Kasse' && s.opened === true)`) {
		t.Fatalf("opening a hit is reported: %s", b.eval(`JSON.stringify(window.seen)`))
	}
	if got := b.eval(`JSON.stringify(window.seen)`); strings.Contains(got, "Kassenbuch") || strings.Contains(got, "/o/") {
		t.Errorf("never which hit: %s", got)
	}
	// A related search runs when clicked.
	b.press("/", "Slash", 191, 0)
	if !b.waitFor(`!!document.querySelector('[data-related] [data-sact="rel"][data-q="kassa"]')`) {
		t.Fatalf("the results page shows the related search again: %s", b.eval(`document.getElementById('sres')?.innerText`))
	}
	b.clickOn(`[data-related] [data-sact="rel"][data-q="kassa"]`, 1)
	if !b.waitFor(`S.sq === 'kassa' && [...document.querySelectorAll('#sres [data-sact="go"]')].some(n => n.textContent.includes('Anleitung Laden'))`) {
		t.Errorf("a related search is searched when clicked: %s", b.eval(`S.sq + ' ' + document.getElementById('sres')?.innerText`))
	}
}
