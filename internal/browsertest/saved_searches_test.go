//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"log/slog"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/search"
	"github.com/Ollornog/UnderDoc/internal/search/meili"
	"github.com/Ollornog/UnderDoc/internal/tenant"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// TestASavedSearchIsSavedOpenedRenamedAndDeleted (T-207): the results page saves what is asked, words, strategy and
// filter, under a name in a collection; the saved search lies in the tree, opens with what it searches for and its
// hits, brings back exactly its query into the search whatever was asked meanwhile, is renamed and deleted as any
// object, and after a reload is gone. The search answers from the titles (a search service that does not answer), so
// no engine is needed.
func TestASavedSearchIsSavedOpenedRenamedAndDeleted(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	policy, err := module.ParsePolicy("documents,files,saved-searches")
	if err != nil {
		t.Fatal(err)
	}
	down := meili.New("http://127.0.0.1:1", "", "down")
	b, base := setupWith(t, web.Options{DB: database, Modules: policy, GateClient: gateWithRole(t, "ops"),
		Search: search.NewService(down, web.TitleFallback(database, nil), tenant.Main, slog.New(slog.DiscardHandler))}, nil)
	clean(t, "workspace with saved searches", b.open(base+"/"))
	team := makeTeam(b)
	// awaited runs an async expression in the page and returns its answer, as a string.
	awaited := func(expression string) string {
		t.Helper()
		b.eval(`window.awaited = undefined; (async () => ` + expression + `)().then(v => { window.awaited = String(v); }, e => { window.awaited = 'failed: ' + e; }); 1`)
		if !b.waitFor(`window.awaited !== undefined`) {
			t.Fatalf("no answer to %s", expression)
		}
		return b.eval(`window.awaited`)
	}
	awaited(`{ const json = {'Content-Type': 'application/json'};
		for (const title of ['Alpha runbook', 'Beta notes']) await fetch('/api/pages', {method: 'POST', headers: json, body: JSON.stringify({title, parent: '` + team + `'})});
		return 'made'; }`)
	clean(t, "workspace with the pages", b.open(base+"/o/"+team))
	b.ready("Team")

	// The results page: words, the strategy Exact words and the filter Also in the archive.
	ask := func(q string) {
		b.eval(`(() => { const f = document.getElementById('search'); f.focus(); f.value = ` + quote(q) + `; f.dispatchEvent(new Event('input', {bubbles: true})); })(); 1`)
	}
	ask("alpha")
	b.clickOn(`[aria-label=Nav2] [data-act="strat"][data-id="exact"]`, 1)
	b.clickOn(`[data-act="filters"]`, 1)
	b.clickOn(`[data-sact="archive"]`, 1)
	if !b.waitFor(`[...document.querySelectorAll('#sres [data-sact="go"]')].map(n => n.title).join() === 'Alpha runbook'`) {
		t.Fatalf("the search finds the page: %s", b.eval(`document.getElementById('sres')?.innerText`))
	}
	b.clickOn(`[data-ssact="open"]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-saved-form]')`) {
		t.Fatal("Save search opens no form")
	}
	b.eval(`(() => { const f = document.querySelector('[data-saved-form]'); f.title.value = 'Runbook finder'; f.place.value = '` + team + `' in D ? '` + team + `' : [...f.place.options].find(o => o.textContent === 'Team').value; f.requestSubmit(); })(); 1`)
	opened := `document.querySelector('.workspace-main [data-saved-search]')`
	if !b.waitFor(opened + ` && [...document.querySelectorAll('.workspace-main [data-saved-hits] h4')].map(n => n.textContent).join() === 'Alpha runbook'`) {
		t.Fatalf("the saved search opens with its hits: %s", b.eval(`document.querySelector('.workspace-main')?.innerText`))
	}
	id := b.eval(opened + `.dataset.savedSearch`)
	if got := b.eval(`[...document.querySelectorAll('.workspace-main [data-saved-query] button')].map(n => n.textContent).join('|')`); got != "alpha|Exact words|Also in the archive" {
		t.Errorf("what it searches for: %q", got)
	}
	// Its values are shown pressed, and c22.js toggles none of them.
	b.clickOn(`.workspace-main [data-saved-query] button`, 1)
	if got := b.eval(`[...document.querySelectorAll('.workspace-main [data-saved-query] button')].every(n => n.getAttribute('aria-pressed') === 'true' && n.disabled)`); got != "true" {
		t.Errorf("a value of the saved search changed: %s", b.eval(`document.querySelector('[data-saved-query]').outerHTML.slice(0, 300)`))
	}
	if got := awaited(`{ const s = await (await fetch('/api/saved-searches/` + id + `')).json(); return JSON.stringify([s.title, s.query.q, s.query.strategy, s.query.archive]); }`); got != `["Runbook finder","alpha","exact",true]` {
		t.Errorf("the server keeps the query: %s", got)
	}

	// Renamed right after saving, while the search is still the view: the workspace shows and the row in the tree
	// becomes the field, where every object is renamed.
	if got := b.eval(`S.view`); got != "search" {
		t.Errorf("saving leaves the view %q", got)
	}
	b.clickOn(probe(b, `.workspace-main [data-ssact="rename"]`, "Rename"), 1)
	if !b.waitFor(`!!document.querySelector('[aria-label=Nav3] input[data-ren]')`) {
		t.Fatalf("Rename gives no field: view %s", b.eval(`S.view`))
	}
	b.eval(`(() => { const i = document.querySelector('[aria-label=Nav3] input[data-ren]'); i.focus(); i.value = 'Runbooks'; })(); 1`)
	b.press("Enter", "Enter", 13, 0)
	rowNamed(b, "Runbooks")
	b.settled()
	if got := awaited(`(await (await fetch('/api/saved-searches/` + id + `')).json()).title`); got != "Runbooks" {
		t.Errorf("the new name is stored: %q", got)
	}

	// Something else is asked meanwhile; the saved search, opened from the tree, brings back exactly its query.
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="search"]`, 1)
	ask("beta")
	b.clickOn(`[aria-label=Nav2] [data-act="strat"][data-id="full"]`, 1)
	b.clickOn(`[data-sact="archive"]`, 1)
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="workspace"]`, 1)
	b.clickOn(rowNamed(b, "Runbooks"), 1)
	if !b.waitFor(opened + `?.dataset.savedSearch === '` + id + `' && !!document.querySelector('.workspace-main [data-saved-hits]')`) {
		t.Fatalf("the saved search opens from the tree: %s", b.eval(`document.querySelector('.workspace-main')?.innerText`))
	}
	b.clickOn(`.workspace-main [data-ssact="change"]`, 1)
	if got := b.eval(`JSON.stringify(udSearch.current())`); got != `{"q":"alpha","strategy":"exact","type":"","collection":"","author":"","from":"","to":"","tags":[],"check":false,"archive":true}` {
		t.Errorf("Change in the search asks exactly what was saved: %s", got)
	}
	if !b.waitFor(`[...document.querySelectorAll('#sres [data-sact="go"]')].map(n => n.title).join() === 'Alpha runbook'`) {
		t.Errorf("the search runs it: %s", b.eval(`document.getElementById('sres')?.innerText`))
	}
	// Saved back under the name it has now, and the open saved search runs the new query.
	if got := b.eval(`document.querySelector('[data-ssact="update"]')?.textContent`); got != "Save to “Runbooks”" {
		t.Errorf("saving back names %q", got)
	}
	b.clickOn(`[data-sact="archive"]`, 1)
	b.clickOn(`[data-ssact="update"]`, 1)
	b.waitFor(`document.querySelector('[data-saved-said]')?.textContent === 'Saved.'`)
	if got := awaited(`{ const r = await fetch('/api/saved-searches/` + id + `'); const s = await r.json(); return r.status + ' ' + s.query.q + ' ' + !!s.query.archive; }`); got != "200 alpha false" {
		t.Errorf("Save to stores what is asked now: archive %s", got)
	}
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="workspace"]`, 1)
	b.clickOn(rowNamed(b, "Runbooks"), 1)
	if !b.waitFor(`[...document.querySelectorAll('.workspace-main [data-saved-query] button')].map(n => n.textContent).join('|') === 'alpha|Exact words'`) {
		t.Errorf("the open saved search shows the new query: %s", b.eval(`document.querySelector('.workspace-main [data-saved-query]')?.innerText`))
	}

	// Deleted in the tree, asking in place, and gone after a reload.
	b.rightClickOn(rowNamed(b, "Runbooks"))
	b.clickOn(probe(b, `[data-cm-panel] button`, "Delete"), 1)
	b.clickOn(probe(b, `[data-cm-panel] button`, "Delete? Yes"), 1)
	if !b.waitFor(`![...document.querySelectorAll('[aria-label=Nav3] li > div')].some(n => n.querySelector(':scope > button:not([data-toggle])')?.textContent.trim() === 'Runbooks')`) {
		t.Fatal("the saved search is still listed")
	}
	b.settled()
	clean(t, "workspace after deleting", b.open(base+"/o/"+team))
	b.ready("Team")
	if got := b.eval(`String([...document.querySelectorAll('[aria-label=Nav3] li > div')].some(n => n.querySelector(':scope > button:not([data-toggle])')?.textContent.trim() === 'Runbooks'))`); got != "false" {
		t.Error("after a reload the saved search is back")
	}
	if got := awaited(`(await fetch('/api/saved-searches/` + id + `')).status`); got != "404" {
		t.Errorf("deleted, its query answers %s", got)
	}
}
