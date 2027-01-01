//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// notBuilt are the views of the mockup the real app does not have yet (T-106). News is a module of its own: its view
// comes from the module when it is on, and none shows while it is off.
var notBuilt = []string{"mail", "todo", "cal", "notes"}

// The real app shows nothing made up (T-106): no collection of the mockup, nothing marked demo in any view, and the
// views not built yet greyed out, so they cannot be opened. /dev/ui keeps the mockup with every view.
func TestNoMockContentInTheRealApp(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	clean(t, "workspace", b.open(base+"/"))
	if !b.waitFor(`!!document.querySelector('#root [aria-label=Nav1] > div')`) {
		t.Fatal("the workspace")
	}
	team := makeTeam(b)
	clean(t, "workspace with a collection", b.open(base+"/"))
	if !b.waitFor(`!!document.querySelector('[aria-label=Nav2] [data-act="coll"][data-id="` + team + `"]')`) {
		t.Fatal("the collection Team")
	}
	// My notes and Team are in the database, Home and ops come from the folder source; Operations and Projects are made
	// up by the mockup.
	if got := b.eval(`[...document.querySelectorAll('[aria-label=Nav2] [data-act="coll"]')].map(n => n.textContent.trim()).join(', ')`); got != "My notes, Team, Home, ops" {
		t.Errorf("only the real collections: %q", got)
	}
	for _, v := range notBuilt {
		if got := b.eval(`(() => { const n = document.querySelector('[aria-label=Nav1] [data-act="view"][data-id="` + v + `"]'); return n ? n.disabled + ' ' + n.dataset.later : 'none'; })()`); got != "true 1" {
			t.Errorf("the view %s is greyed out: %s", v, got)
		}
	}
	if got := b.eval(`String(document.querySelectorAll('[aria-label=Nav1] [data-act="view"][data-id="news"]').length)`); got != "0" {
		t.Errorf("News stays away while its module is off: %s", got)
	}
	for _, v := range []string{"workspace", "files", "resources", "search"} {
		b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="`+v+`"]`, 1)
		if !b.waitFor(`document.querySelector('[aria-label=Nav1] [data-act="view"][data-id="` + v + `"]').getAttribute('aria-current') === 'page' || '` + v + `' === 'search'`) {
			t.Errorf("the view %s opens", v)
		}
		if got := b.eval(`document.getElementById('root').innerText`); strings.Contains(got, "(demo)") || strings.Contains(got, "mockup") {
			t.Errorf("the view %s shows something made up: %s", v, got)
		}
		if got := b.eval(`String(document.querySelectorAll('#root [data-demo]').length)`); got != "0" {
			t.Errorf("the view %s marks %s entries as a demo", v, got)
		}
		// Resources shows only the groups that are built (M-3); databases and outside sources stay in the mockup (M-4).
		if v == "resources" {
			if got := b.eval(`[...document.querySelectorAll('[aria-label=Nav2] [data-act="sec"]')].map(n => n.textContent.trim()).join(', ')`); strings.Contains(got, "Databases") || strings.Contains(got, "External") {
				t.Errorf("Resources shows made-up groups: %q", got)
			}
		}
	}
	// The details of a collection say nothing the mockup made up (B-53): of the database who sees it, as the server tells,
	// and of the folder source no date and no person at all.
	for _, c := range []struct{ id, title string }{{team, "Team"}, {"ops", "ops"}} {
		b.open(base + "/")
		b.clickOn(`[aria-label=Nav2] [data-act="coll"][data-id="`+b.eval(`Object.keys(D).find(k => D[k].n === '`+c.title+`' && D[k].t === 'coll' && D[k].real)`)+`"]`, 1)
		b.clickOn(`[aria-label=Nav3] section[data-win], [aria-label=Nav3] section > header > a`, 1)
		b.ready(c.title)
		openGear(b)
		facts := `document.querySelector('aside[data-drawer] [data-facts]').innerText`
		if c.title == "Team" && !b.waitFor(facts+`.includes('Changed') && `+facts+`.includes('Created') && (document.querySelector('[data-facts] [data-seen-by]')?.textContent || '').includes('Anna Berg')`) {
			t.Errorf("the details of %s lack what the server knows: %s", c.title, b.eval(facts))
		}
		got := b.eval(`document.getElementById('root').innerText`)
		for _, made := range []string{"A. Keller", "Oct 31", "Group ops", "by —"} {
			if strings.Contains(got, made) {
				t.Errorf("%s shows %q: %s", c.title, made, got)
			}
		}
	}
	// A node the server answers without owner and path (its tree could not be read) claims no reader.
	if got := b.eval(`D[addNode({id: '0000000000', n: 'Bare', t: 'collection', kids: []})].vis`); got != "" {
		t.Errorf("a node without owner and path is visible to %q", got)
	}
	// Sharing it changes who sees it in the open panel, and the panel then asks no more.
	private := makeCollection(b, "Quiet")
	b.open(base + "/o/" + private)
	b.ready("Quiet")
	openGear(b)
	seen := `(document.querySelector('aside[data-drawer] [data-seen-by]')?.textContent || '')`
	if !b.waitFor(seen + ` !== ''`) {
		t.Fatalf("who sees Quiet: %s", b.eval(`document.querySelector('[data-facts]').innerText`))
	}
	before := b.eval(seen)
	b.eval(`window.asked = 0; const f = window.fetch; window.fetch = (u, o) => { if (String(u).endsWith('/facts')) window.asked++; return f(u, o); };`)
	b.clickOn(`[data-act="rights"]`, 1)
	if !b.waitFor(`document.getElementById('udrights')?.open && !!document.querySelector('#udrights [data-rform="grant"]')`) {
		t.Fatalf("the dialog opens: %s", b.eval(`document.getElementById('udrights')?.innerText`))
	}
	b.submit(`#udrights [data-rform="grant"]`, map[string]string{"who": "tenant:", "role": "read"})
	if !b.waitFor(seen + ` !== '' && ` + seen + ` !== ` + strconv.Quote(before)) {
		t.Errorf("who sees Quiet after sharing it: before %q, now %q", before, b.eval(seen))
	}
	time.Sleep(500 * time.Millisecond)
	if got := b.eval(`String(window.asked)`); got != "1" {
		t.Errorf("one change of the rights asks for the details %s times", got)
	}
	// A folder of the database says what there is of it and leaves no row empty (B-54).
	b.open(base + "/")
	b.eval(`window.made = null; fetch('/api/folders', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({title: 'Drawer', parent: '` + team + `'})}).then(r => r.json()).then(x => { window.made = x.id; })`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the folder")
	}
	b.open(base + "/o/" + b.eval(`window.made`))
	b.ready("Drawer")
	openGear(b)
	rows := `[...document.querySelectorAll('aside[data-drawer] [data-facts] dt')].map(n => n.textContent + '=' + n.nextElementSibling.textContent.trim()).join(' | ')`
	if !b.waitFor(`!document.querySelector('[data-facts][aria-busy]') && ['Created=', 'Changed=', 'Visible to=', 'Owner='].every(k => (`+rows+`).includes(k))`) || strings.Contains(b.eval(rows)+" |", "= |") {
		t.Errorf("the details of a folder: %s", b.eval(rows))
	}
	// New in a collection of the database offers only what is built.
	b.eval(`openNew(SID['` + team + `'] || '` + team + `', document.querySelector('[aria-label=Nav3]')); render()`)
	if !b.waitFor(`!!document.querySelector('[role=menu] [data-act="add"][data-id="page"]')`) {
		t.Fatal("New in Team")
	}
	if got := b.eval(`[...document.querySelectorAll('[role=menu] [data-act="add"]')].filter(n => !n.disabled).map(n => n.dataset.id).sort().join(' ')`); got != "folder page" {
		t.Errorf("New offers only pages and folders: %q", got)
	}
}

// The real app has no made-up part of a module (B-61): no button and drawer of the AI that answers from the mockup, no
// "Also ask AI", no recent searches of the mockup, and of bookmarks nothing while the module is off; on, only what the
// module itself brings. The AI of a module that is on answers in the search (docs/ai.md), never in a drawer.
func TestNoMadeUpModulesInTheRealApp(t *testing.T) {
	for _, on := range []bool{false, true} {
		name, modules := "modules off", "documents,files"
		if on {
			name, modules = "modules on", "documents,files,ai,bookmarks"
		}
		t.Run(name, func(t *testing.T) { noMadeUpModules(t, modules, on) })
	}
}

func noMadeUpModules(t *testing.T, modules string, on bool) {
	b, base, _ := withModules(t, modules, "")
	clean(t, "workspace", b.open(base+"/"))
	team := makeTeam(b)
	if on {
		b.eval(`window.mark = null; fetch('/api/objects', {method: 'POST', headers: {'Content-Type': 'application/json'},
			body: JSON.stringify({kind: 'bookmark', title: 'Handbook', parent: '` + team + `'})}).then(r => { window.mark = r.status; })`)
		if !b.waitFor(`window.mark === 201`) {
			t.Fatalf("a bookmark: %s", b.eval(`String(window.mark)`))
		}
	}
	clean(t, "workspace with a collection", b.open(base+"/"))
	b.clickOn(`[aria-label=Nav2] [data-act="coll"][data-id="`+team+`"]`, 1)
	// A bookmark of a module that is on stays in the tree.
	if on && !b.waitFor(`[...document.querySelectorAll('[aria-label=Nav3] [data-row]')].some(n => n.textContent.includes('Handbook'))`) {
		t.Errorf("the bookmark in the tree: %s", b.eval(`document.querySelector('[aria-label=Nav3]').textContent`))
	}
	b.clickOn(probe(b, `[aria-label=Nav3] button[data-act="open"]`, "A"), 1)
	b.ready("A")
	page := b.eval(`D[at(S.focus).d].sid`)
	count := func(selector string) string {
		return b.eval(`String(document.querySelectorAll(` + strconv.Quote(selector) + `).length)`)
	}
	// The head of the last window carries the button once there is more than one window.
	b.eval(`S.wins.push({tabs: [newTab(null, true)], a: 0, hist: []}); render()`)
	if !b.waitFor(`document.querySelectorAll('[data-win]').length === 2`) {
		t.Fatal("a second window")
	}
	if got := count(`[data-act="aid"]`); got != "0" {
		t.Errorf("the button of the made-up AI drawer shows %s times", got)
	}
	b.eval(`S.wins.pop(); render()`)
	b.eval(`S.ctx = {kind: 'win', x: 10, y: 10}; render()`)
	if !b.waitFor(`!!document.querySelector('[role=menu] [data-act]')`) {
		t.Fatal("the menu of the window")
	}
	if got := count(`[role=menu] [data-act="aid"]`); got != "0" {
		t.Errorf("the menu of the window offers the made-up AI: %s", got)
	}
	b.eval(`S.ctx = null; openNew(SID['` + team + `'] || '` + team + `', document.querySelector('[aria-label=Nav3]')); render()`)
	if !b.waitFor(`!!document.querySelector('[data-menu="new"] [data-act="add"][data-id="page"]')`) {
		t.Fatal("New in Team")
	}
	made := "0"
	if on {
		made = "1"
	}
	for selector, want := range map[string]string{
		`[data-menu="new"] [data-act="addmod"][data-id="bookmark"]`: made,
		`[data-menu="new"] [data-act="add"][data-id="bookmark"]`:    "0",
		`[data-menu="new"] [data-act="open"][data-id="bm:import"]`:  "0",
	} {
		if got := count(selector); got != want {
			t.Errorf("%s: %s, want %s", selector, got, want)
		}
	}
	b.eval(`S.addIn = null; render()`)
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="search"]`, 1)
	if !b.waitFor(`!!document.querySelector('[aria-label=Nav2] [data-act="strat"]')`) {
		t.Fatal("the search")
	}
	for _, selector := range []string{`[data-act="ai"]`, `[data-act="recent"]`} {
		if got := count(selector); got != "0" {
			t.Errorf("the search shows %s %s times", selector, got)
		}
	}
	if got := b.eval(`document.getElementById('root').innerText`); strings.Contains(got, "radio link") || strings.Contains(got, "on-call") {
		t.Errorf("the search shows recent searches of the mockup: %s", got)
	}
	// The sheet behind More on a phone offers no drawer either.
	b.phone(360, 740)
	b.open(base + "/o/" + page)
	b.ready("A")
	b.clickOn(`[data-act="phsheet"][data-id="more"]`, 1)
	if !b.waitFor(`!!document.querySelector('[role=menu] [data-act="copypath"]')`) {
		t.Fatal("the sheet of the window on a phone")
	}
	if got := count(`[data-act="aid"]`); got != "0" {
		t.Errorf("the phone offers the made-up AI: %s", got)
	}
}

// An entry of a person's own feed is not "visible to everyone", and the details have no row without a value (B-54).
func TestTheDetailsOfAFeedEntry(t *testing.T) {
	b, base, database := withModules(t, "documents,files,news", "news.example.com")
	b.open(base + "/")
	b.ready("")
	b.eval(`window.sub = null; fetch('/api/feeds', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({url: 'https://news.example.com/feed', title: 'Daily news'})}).then(() => { window.sub = 1; })`)
	if !b.waitFor(`!!window.sub`) {
		t.Fatal("a subscription")
	}
	ctx := tenant.With(context.Background(), tenant.Main)
	due, err := database.DueFeeds(ctx, time.Now(), 10)
	if err != nil || len(due) != 1 {
		t.Fatalf("%+v %v", due, err)
	}
	if err := database.FeedFetched(ctx, due[0], []db.FeedItem{{ID: "2", Title: "Second", Summary: "The other one."}}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	b.open(base + "/")
	b.ready("")
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="news"]`, 1)
	b.clickOn(probe(b, `[aria-label=Nav2] [data-act="sec"]`, "Daily news (1)"), 1)
	b.clickOn(probe(b, `[aria-label=Nav3] li`, "• Second"), 1)
	openGear(b)
	rows := b.eval(`[...document.querySelectorAll('aside[data-drawer] [data-facts] dt')].map(n => n.textContent + '=' + n.nextElementSibling.textContent.trim()).join(' | ')`)
	if strings.Contains(rows, "Visible to") || strings.Contains(rows+" |", "= |") {
		t.Errorf("the details of a feed entry: %s", rows)
	}
}

// Without any collection the real app opens one empty window, never the page the mockup starts with (T-106).
func TestWithoutACollectionTheWindowIsEmpty(t *testing.T) {
	b, base := setupWithDatabase(t)
	// The state names no collection, as for someone who may see none.
	b.call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `(() => { const f = window.fetch;
		window.fetch = async (u, o) => { const r = await f(u, o); if (String(u).endsWith('/api/state')) { const j = await r.json(); j.collections = [];
			return new Response(JSON.stringify(j), {status: 200, headers: {'Content-Type': 'application/json'}}); } return r; }; })()`}, nil)
	clean(t, "workspace", b.open(base+"/"))
	if !b.waitFor(`typeof S !== 'undefined' && S.booted`) {
		t.Fatal("the workspace")
	}
	if got := b.eval(`S.wins.map(w => w.tabs.map(x => x.d === null ? '-' : x.d).join(',')).join('|')`); got != "-" {
		t.Errorf("the window holds %q", got)
	}
}

// TestTheMockupKeepsItsViews: /dev/ui still shows every view of the mockup with its made-up content.
func TestTheMockupKeepsItsViews(t *testing.T) {
	b, base := setup(t)
	clean(t, "gallery of the workspace", b.open(base+"/dev/ui"))
	for _, v := range notBuilt {
		if got := b.eval(`(() => { const n = document.querySelector('[aria-label=Nav1] [data-act="view"][data-id="` + v + `"]'); return n ? String(n.disabled) : 'none'; })()`); got != "false" {
			t.Errorf("/dev/ui has the view %s: %s", v, got)
		}
	}
	if !strings.Contains(b.eval(`[...document.querySelectorAll('[aria-label=Nav2] [data-act="coll"]')].map(n => n.textContent).join(' ')`), "Operations") {
		t.Error("/dev/ui has the collections of the mockup")
	}
	// The made-up collections are marked beside their names, not in them: the entry of nav2 and, once open, its section of
	// nav3 carry data-demo and a badge.
	entry := `[aria-label=Nav2] [data-act="coll"][data-id="ops"]`
	if got := b.eval(`(() => { const n = document.querySelector('` + entry + `'); return n.hasAttribute('data-demo') + ' | ' + n.querySelector(':scope > span').textContent + ' | ' + n.querySelector(':scope > .badge[data-variant="outline"]')?.textContent; })()`); got != "true | Operations | Demo" {
		t.Errorf("the demo collection in nav2: %q", got)
	}
	b.clickOn(entry, 1)
	section := `[aria-label=Nav3] section[data-demo] > header`
	if !b.waitFor(`document.querySelector('` + section + ` > a')?.textContent === 'Operations' && document.querySelector('` + section + ` > .badge[data-variant="outline"]')?.textContent === 'Demo'`) {
		t.Errorf("the demo collection in nav3: %s", b.eval(`document.querySelector('[aria-label=Nav3]')?.innerHTML.slice(0, 500)`))
	}
	// C22 frames both; the word stands beside the name in the row.
	if got := b.eval(`getComputedStyle(document.querySelector('` + entry + `')).outlineStyle + ' ' + getComputedStyle(document.querySelector('[aria-label=Nav3] section[data-demo]')).borderTopStyle`); got != "dashed dashed" {
		t.Errorf("the frames of the demo: %q", got)
	}
	b.shot("demo-mark")
	// On a phone the badge of nav2 keeps the width of its word, not that of the row.
	b.phone(360, 740)
	b.open(base + "/dev/ui")
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="workspace"]`, 1)
	if !b.waitFor(`document.querySelector('` + entry + ` > .badge')?.getBoundingClientRect().width > 0`) {
		t.Fatalf("no nav2 on the phone: %s", b.eval(`document.querySelector('#root .workspace')?.dataset.screen`))
	}
	if got := b.eval(`(() => { const n = document.querySelector('` + entry + `'), w = e => Math.round(e.getBoundingClientRect().width); const badge = w(n.querySelector(':scope > .badge')); return badge < w(n) / 4 ? 'own width' : badge + ' of ' + w(n); })()`); got != "own width" {
		t.Errorf("the demo badge on a phone: %s", got)
	}
	b.shot("demo-phone")
}

// What is typed into the tag and description fields of a page stays when the workspace draws anew, as in the fields of
// a page (T-76); a tag taken in leaves its field empty.
func TestTagAndDescriptionKeepWhatIsTyped(t *testing.T) {
	b, base := setupWithDatabase(t)
	clean(t, "workspace", b.open(base+"/"))
	team := makeTeam(b)
	clean(t, "a page of Team", b.open(base+"/"))
	b.clickOn(`[aria-label=Nav2] [data-act="coll"][data-id="`+team+`"]`, 1)
	b.clickOn(probe(b, `[aria-label=Nav3] button[data-act="open"]`, "A"), 1)
	b.ready("A")
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	b.typeInto(`[data-addtag="0"]`, "half")
	b.typeInto(`[data-desc="0"]`, "Typed")
	b.drain()
	b.eval(`(() => { window.drawn = false; setTimeout(() => { render(); window.drawn = true; }); return 1; })()`)
	if !b.waitFor(`window.drawn`) {
		t.Fatal("the redraw did not finish")
	}
	if got := b.eval(`document.querySelector('[data-addtag="0"]').value + '|' + document.querySelector('[data-desc="0"]').value`); got != "half|Typed" {
		t.Errorf("a redraw took what was typed: %q", got)
	}
	if got := b.eval(`document.activeElement?.dataset?.desc ?? '-'`); got != "0" {
		t.Errorf("a redraw took the focus: %q", got)
	}
	b.eval(`(() => { const n = document.querySelector('[data-addtag="0"]'); n.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true})); return 1; })()`)
	if !b.waitFor(`[...document.querySelectorAll('[data-tags] .badge')].some(n => n.textContent.includes('half')) && document.querySelector('[data-addtag="0"]').value === ''`) {
		t.Errorf("the tag is taken in and its field empty: %q", b.eval(`document.querySelector('[data-addtag="0"]')?.value`))
	}
}

// A view that a module on brings is built, even where the mockup has one of that name: News, on, is a view of nav1 to
// open, not a greyed entry of the mockup, and it shows once.
func TestTheViewOfAModuleOnIsNotGreyed(t *testing.T) {
	b, base := setupWithSources(t, "documents,files,news")
	clean(t, "workspace with News", b.open(base+"/"))
	if !b.waitFor(`!!document.querySelector('[aria-label=Nav1] [data-act="view"][data-id="news"]')`) {
		t.Fatalf("News in nav1: %s", b.eval(`document.querySelector('[aria-label=Nav1]')?.textContent`))
	}
	if got := b.eval(`(() => { const n = document.querySelectorAll('[aria-label=Nav1] [data-act="view"][data-id="news"]'); return n.length + ' ' + n[0].disabled + ' ' + (n[0].dataset.later || '-'); })()`); got != "1 false -" {
		t.Errorf("News once and not greyed: %s", got)
	}
	// Its sections and lists come from the module, never the made-up feeds of the mockup.
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="news"]`, 1)
	if !b.waitFor(`document.querySelector('[aria-label=Nav1] [data-act="view"][data-id="news"]').getAttribute('aria-current') === 'page'`) {
		t.Fatal("News opens")
	}
	if got := b.eval(`String(/Security notes|Made-up|Add a feed/.test(document.querySelector('[aria-label=Nav2]').textContent + document.querySelector('[aria-label=Nav3]').textContent))`); got != "false" {
		t.Errorf("News shows the mockup: %s | %s", b.eval(`document.querySelector('[aria-label=Nav2]').textContent`), b.eval(`document.querySelector('[aria-label=Nav3]').textContent`))
	}
	if _, errors := b.drain(); len(errors) != 0 {
		t.Errorf("the page: %v", errors)
	}
}
