//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"strconv"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// The list of problems is German in every column (B-37): what the folder source ran into, why a link of it leads
// nowhere, and what the writing rules say.
func TestTheListOfProblemsInGerman(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	b, base := setupWith(t, web.Options{DB: database}, map[string]string{"broken.md": "# Broken\n\n![Map](gone.png)\n"})
	clean(t, "the workspace", b.open(base+"/o/plan"))
	b.ready("Network plan")
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const team = await post('/api/collections', {title: 'Team'});
		const page = await post('/api/pages', {title: 'Rack', parent: team.id});
		await post('/api/pages/' + page.id + '/blocks', {md: 'Text.', after: ''});
		window.made = page.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the page for the test was not made")
	}
	speakGerman(b)
	clean(t, "the workspace in German", b.open(base+"/"))
	b.ready("")
	n2 := b.rect("[aria-label=Nav2]")
	bottom, _ := strconv.ParseFloat(b.eval(`String(document.querySelector('[aria-label=Nav2]').getBoundingClientRect().bottom)`), 64)
	for _, kind := range []string{"mousePressed", "mouseReleased"} {
		b.call("Input.dispatchMouseEvent", map[string]any{"type": kind, "x": n2.X, "y": bottom - 6, "button": "right", "buttons": 2, "clickCount": 1}, nil)
	}
	if !b.waitFor(`!!document.querySelector('[data-cm-panel]')`) {
		t.Fatal("no menu on the free part of nav2")
	}
	b.clickOn(probe(b, `[data-cm-panel] button`, "Probleme"), 1)
	text := `(document.querySelector('article.typeset')?.textContent || '')`
	if !b.waitFor(text + `.includes('gone.png: kein solches Bild') && ` + text + `.includes('Die Seite hat keine Art') && ` + text + `.includes('Wähle ihre Art')`) {
		t.Fatalf("the list: %s", b.eval(text+`.slice(0, 900)`))
	}
	b.shot("problems-german")

	// The mark in the page itself (B-38), as text and as tooltip.
	clean(t, "a page of the folder in German", b.open(base+"/o/start"))
	b.ready("Start page")
	if !b.waitFor(`[...document.querySelectorAll('article.typeset .badge[title="keine solche Seite"]')].some(n => n.textContent.startsWith('keine solche Seite: '))`) {
		t.Fatalf("the broken link: %s", b.eval(text+`.slice(0, 900)`))
	}
}

// What the server computes for a page is German in a German browser (B-36): the note and the count of a data table, the
// columns of a table of fields and the headings of the automatic sections, which the script says.
func TestTheComputedPartsInGerman(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	clean(t, "the workspace", b.open(base+"/"))
	b.ready("")
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const notes = (await (await fetch('/api/state')).json()).collections[0].id;
		const folder = await post('/api/folders', {title: 'Ideen', parent: notes});
		const start = await post('/api/pages', {title: 'Sammlung', parent: folder.id, kind: 'overview'});
		const idea = await post('/api/pages', {title: 'Turm', parent: folder.id});
		const fence = String.fromCharCode(96).repeat(3);
		await post('/api/pages/' + start.id + '/blocks', {after: '', md: fence + 'data\nsource: file:alt.csv\n' + fence});
		await post('/api/pages/' + idea.id + '/blocks', {after: '', md: 'Siehe [die Sammlung](/o/' + start.id + ').'});
		const put = async (id, v) => (await fetch('/api/pages/' + id + '/fields', {method: 'PUT', headers: json, body: JSON.stringify(v)})).ok;
		if (await put(start.id, {lists: 'here'}) && await put(idea.id, {status: 'open'})) window.made = start.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the pages for the test were not made")
	}
	page := b.eval(`window.made`)
	speakGerman(b)
	clean(t, "a page in German", b.open(base+"/o/"+page))
	b.ready("Sammlung")
	text := `(document.querySelector('article.typeset')?.textContent || '')`
	heading := func(key string) string {
		return `(document.querySelector('article.typeset [data-auto="` + key + `"] h2')?.textContent || '')`
	}
	if !b.waitFor(heading("links") + ` === 'Verweise hierher (automatisch)' && ` + heading("fields") + ` === 'Ideen (automatisch)' && ` +
		text + `.includes('wurde beim Import dieser Seite nicht gefunden') && ` + text + `.includes('0 Zeilen.') && ` +
		`[...document.querySelectorAll('article.typeset [data-fieldtable] th')].map(n => n.textContent).join(' ') === 'Seite Status'`) {
		t.Fatalf("the page: %s", b.eval(text+`.slice(0, 900)`))
	}
	b.shot("computed-german")
	if _, errors := b.drain(); len(errors) != 0 {
		t.Errorf("the page: %v", errors)
	}
}
