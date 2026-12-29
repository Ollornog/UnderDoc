//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"fmt"
	"strings"
	"testing"
)

// The phone in variant A of T-10 (T-105, ADR-16): screens instead of columns, nav1 as a bar at the bottom, the menus as
// sheets, a long press for the ways that replace dragging, and a round plus for New. Every test runs at the width of a
// common phone and of a small one; reach fails on a row below 48px and on anything that scrolls sideways.

// onScreen is the screen the phone shows: nav2, nav3 or window.
const onScreen = `document.querySelector('.workspace').dataset.screen`

// The bar at the bottom replaces nav1: it holds the views of nav1 (the rest under More, a view not switched on greyed
// out), Open n opens a sheet of the open documents with a way to close each, and there is one window without a tab row.
func TestTheBarAtTheBottomOfAPhone(t *testing.T) {
	for _, size := range phoneSizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			b, base := setupWithDatabase(t)
			b.phone(size[0], size[1])
			b.open(base + "/o/~ops/plain.md?w=0:plain,plan")
			b.ready("plain")
			if got := b.eval(`[document.querySelectorAll('nav.workspace-nav[data-level="1"]').length, document.querySelectorAll('[role=tablist]').length, document.querySelectorAll('.workspace-window').length].join(' ')`); got != "0 0 1" {
				t.Errorf("no nav1 column and no tab row, one window (nav1, tab rows, windows): %q", got)
			}
			bar := b.rect(`nav.tab-bar[aria-label=Nav1]`)
			if bar.Bottom < float64(size[1])-1 || bar.Width < float64(size[0])-1 {
				t.Errorf("the bar lies along the bottom edge over the whole width: %+v", bar)
			}
			want := map[string]string{"true": "Workspace,Files,Search,Open 2,More", "false": "Workspace,Search,Open 2,More"}[b.eval(`!!S.files`)]
			if got := b.eval(`[...document.querySelectorAll('.tab-bar > button')].map(n => n.textContent.trim()).join(',')`); got != want {
				t.Errorf("the bar holds three views, the open documents and the rest: %q", got)
			}
			b.reach("bar")

			// Open 2: the two documents of the address, the one shown marked; closing one keeps the sheet open.
			b.tap(`.tab-bar [data-id="open"]`)
			if got := b.eval(`[...document.querySelectorAll('[data-cm-panel] [data-act="sel"]')].map(n => n.textContent.trim() + (n.getAttribute('aria-current') ? '*' : '')).join(',')`); got != "plain*,Network plan" {
				t.Errorf("the sheet lists the open documents, the one shown marked: %q", got)
			}
			if got := b.eval(sheetAtTheBottom); got != "true" {
				t.Errorf("Open n is a sheet: %s", got)
			}
			b.reach("open-sheet")
			b.tap(`[data-cm-panel] [data-act="close"][data-t="1"]`)
			if !b.waitFor(`document.querySelector('.tab-bar [data-id="open"]')?.textContent.trim() === 'Open 1' && !!document.querySelector('[data-cm-panel]')`) {
				t.Errorf("closing a document counts it out and keeps the sheet: %s", b.eval(`document.querySelector('.tab-bar [data-id="open"]')?.textContent + ' ' + !!document.querySelector('[data-cm-panel]')`))
			}
			b.press("Escape", "Escape", 27, 0)

			// More: the other views of nav1, the profile last; a view that is not switched on is greyed out, as in nav1.
			b.tap(`.tab-bar [data-id="views"]`)
			got := b.eval(`JSON.stringify([...document.querySelectorAll('[data-cm-panel] [data-act="view"]')].map(n => n.dataset.id + (n.disabled ? '-' : '')))`)
			for _, want := range []string{`"todo`, `"profile"`} {
				if !strings.Contains(got, want) {
					t.Errorf("More holds the other views of nav1 (%s): %s", want, got)
				}
			}
			if strings.Contains(got, `"workspace"`) || strings.Contains(got, `"search"`) {
				t.Errorf("More holds only what the bar does not: %s", got)
			}
			if wrong := b.eval(`[...document.querySelectorAll('[data-cm-panel] [data-act="view"]')].filter(n => n.disabled !== later('view', n.dataset.id)).map(n => n.dataset.id).join(',')`); wrong != "" {
				t.Errorf("a view not built yet is greyed out, as in nav1: %s", wrong)
			}
			b.reach("views-sheet")
			// The names are read from the markup of nav1 and go back into markup: escaped again, as nav1 has them.
			if got := b.eval(`JSON.stringify(UDPhone.views('<nav><button data-act="view" data-id="x" title="a&quot;b"><svg></svg><span>R&amp;D &lt;b&gt;</span></button></nav>')[0])`); !strings.Contains(got, `"name":"R&amp;D &lt;b&gt;"`) || !strings.Contains(got, `"title":"a&quot;b"`) {
				t.Errorf("the views of the bar keep their text escaped: %s", got)
			}
			b.tap(`[data-cm-panel] [data-id="profile"]`)
			if got := b.eval(onScreen + ` + ' ' + S.view + ' ' + !!document.querySelector('.tab-bar [data-id="views"][aria-current]')`); got != "nav2 profile true" {
				t.Errorf("a view of More opens its first screen, and More is marked: %q", got)
			}
		})
	}
}

// Screens instead of columns laid over the window: nav2, a collection (nav3) and the document are each a screen; Back
// goes one level up; addresses mean what they do on the desktop.
func TestTheScreensOfAPhone(t *testing.T) {
	for _, size := range phoneSizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			b, base := setupWithDatabase(t)
			b.phone(size[0], size[1])
			b.open(base + "/o/plan")
			b.ready("Network plan")
			if got := b.eval(onScreen); got != "window" {
				t.Fatalf("an address opens the document as its screen: %q", got)
			}
			b.tap(`.workspace-top [data-act="phback"]`)
			if got := b.eval(onScreen + ` + ' ' + document.querySelector('.workspace-top h2').textContent + ' ' + [...document.querySelectorAll('#tree [data-coll], #tree > ul, #tree section')].length`); !strings.HasPrefix(got, "nav3 ops") {
				t.Errorf("Back from a document shows its collection: %q", got)
			}
			if got := b.eval(`[...document.querySelectorAll('#tree [data-act="open"]')].some(n => n.textContent.trim() === 'Network plan')`); got != "true" {
				t.Errorf("the collection lists the document: %q", got)
			}
			b.reach("nav3")
			b.tap(`.workspace-top [data-act="phback"]`)
			if got := b.eval(onScreen + ` + ' ' + !document.querySelector('.workspace-top [data-act="phback"]')`); got != "nav2 true" {
				t.Errorf("Back from a collection shows nav2, which has no Back: %q", got)
			}
			nav2 := b.rect(`[aria-label=Nav2]`)
			if nav2.Width < float64(size[0])-1 {
				t.Errorf("a screen takes the whole width: %+v", nav2)
			}
			b.reach("nav2")
			b.tap(probe(b, `[aria-label=Nav2] .workspace-item`, "ops"))
			if got := b.eval(onScreen); got != "nav3" {
				t.Fatalf("a collection is a screen of its own: %q", got)
			}
			b.tap(probe(b, `#tree [data-act="open"]`, "plain"))
			b.ready("plain")
			if got := b.eval(onScreen + ` + ' ' + location.pathname`); got != "window /o/~ops/plain.md" {
				t.Errorf("a document opens as its screen at the address of the desktop: %q", got)
			}
			// The history goes back the way the desktop's does: the document before, in the window.
			b.eval(`history.back()`)
			if !b.waitFor(`location.pathname === '/o/plan' && document.querySelector('.workspace').dataset.screen === 'window'`) {
				t.Errorf("Back of the browser shows the document before: %s", b.eval(`location.pathname + ' ' + `+onScreen))
			}
			// A layout of the desktop (?w=) comes as the open documents of the one window.
			b.open(base + "/o/plan?w=0:plan,~ops%2Fplain.md;0:plan")
			b.ready("Network plan")
			if got := b.eval(`document.querySelector('.tab-bar [data-id="open"]').textContent.trim()`); got != "Open 3" {
				t.Errorf("the windows of ?w= are the open documents: %q", got)
			}
			if got := b.eval(`[...document.querySelectorAll('.workspace-window')].filter(n => n.getClientRects().length).map(n => n.dataset.win).join(',') + ' ' + S.wins.length`); got != "0 2" {
				t.Errorf("a phone shows one window, the active one, and keeps the others: %q", got)
			}
			b.reach("two-windows")
		})
	}
}

// The head of a document: Back, the title and ⋯. The path, the sections and the tags stand at the start of the page and
// scroll with it; the sheet ⋯ holds the width (tried, as T-104), find, the source, comments, metadata and edit.
func TestTheHeadOfADocumentOnAPhone(t *testing.T) {
	for _, size := range phoneSizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			b, base := setupWithDatabase(t)
			b.phone(size[0], size[1])
			b.open(base + "/o/plan")
			b.ready("Network plan")
			page := rackPage(b)
			b.open(base + "/o/" + page)
			b.ready("Rack")
			if got := b.eval(`[...document.querySelector('.workspace-top').children].map(n => n.dataset.act || n.tagName.toLowerCase()).join(',') + ' ' + document.querySelector('.workspace-top h2').textContent`); got != "phback,h2,phsheet Rack" {
				t.Errorf("the head holds Back, the title and ⋯: %q", got)
			}
			if got := b.eval(`!!document.querySelector('[data-sc="0"] > header .breadcrumb') && !!document.querySelector('[data-sc="0"] > header h1') && !document.querySelector('.workspace-main > header')`); got != "true" {
				t.Errorf("the path and the title of the page are at the start of the page: %q", got)
			}
			b.eval(`document.querySelector('[data-sc="0"]').scrollTop = 0`)
			before := b.rect(`[data-sc="0"] > header h1`).Top
			b.eval(`(() => { const s = document.querySelector('[data-sc="0"]'); s.append(Object.assign(document.createElement('div'), {className: 'h-screen'})); s.scrollTop = 120; })()`)
			if after := b.rect(`[data-sc="0"] > header h1`).Top; after > before-100 {
				t.Errorf("the head of the page scrolls with it: %v, then %v", before, after)
			}
			b.open(base + "/o/" + page)
			b.ready("Rack")
			b.tap(`.workspace-top [data-act="phsheet"][data-id="more"]`)
			got := b.eval(`[...document.querySelectorAll('[data-cm-panel] [data-act]')].map(n => n.dataset.act + (n.dataset.id ? ':' + n.dataset.id : '')).join(',')`)
			for _, want := range []string{"setw:slim", "setw:wide", "setw:full", "find", "src", "cmt", "gear", "edit"} {
				if !strings.Contains(","+got+",", ","+want+",") {
					t.Errorf("the sheet ⋯ offers %s: %s", want, got)
				}
			}
			b.reach("more-sheet")
			stored := b.eval(`D[at(0).d].w || 'slim'`)
			try := map[string]string{"full": "slim"}[stored]
			if try == "" {
				try = "full"
			}
			b.tap(`[data-cm-panel] [data-act="setw"][data-id="` + try + `"]`)
			// Whoever may change the page stores the width at once; whoever may not tries it (T-104), and the sheet says so.
			if got := b.eval(`document.querySelector('article.typeset').dataset.width + ' ' + (mayTag(at(0).d) ? /metadata: ` + try + `/ : /trying ` + try + `, stored: ` + stored + `/).test(document.querySelector('[data-cm-panel]')?.textContent)`); got != try+" true" {
				t.Errorf("a width is set as on the desktop, and the sheet stays and says what holds: %q", got)
			}
			b.press("Escape", "Escape", 27, 0)
			b.tap(`.workspace-top [data-act="phsheet"][data-id="more"]`)
			b.tap(`[data-cm-panel] [data-act="edit"]`)
			if !b.waitFor(`!!document.querySelector('.cm-editor .cm-line') && !document.querySelector('[data-fab]')`) {
				t.Errorf("Edit in ⋯ edits the page, and the plus steps aside: %s", b.eval(`!!document.querySelector('.cm-editor') + ' ' + !!document.querySelector('[data-fab]')`))
			}
			b.reach("editing")
		})
	}
}

// A long press opens the menu of the right click as a sheet; on a phone it has Move to … (a target from a list, moved
// the way a drop moves it) and Sort this list (arrows on the rows, Done ends it).
func TestMovingAndSortingOnAPhone(t *testing.T) {
	for _, size := range phoneSizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			b, base := setupWithDatabase(t)
			b.phone(size[0], size[1])
			b.open(base + "/o/plan")
			b.ready("Network plan")
			page := rackPage(b)
			second := makePage(b, "Shelf", "x")
			b.open(base + "/o/" + page)
			b.ready("Rack")
			b.tap(`.workspace-top [data-act="phback"]`)
			b.longPress(probe(b, `#tree [data-act="open"]`, "Rack"))
			if got := b.eval(sheetAtTheBottom); got != "true" {
				t.Fatalf("a long press opens a sheet: %s", got)
			}
			if got := b.eval(`[...document.querySelectorAll('[data-cm-panel] [role=menuitem]')].map(n => n.textContent.trim()).filter(x => /^(Open|Move to|Sort this list|Copy link)/.test(x)).join(',')`); !strings.Contains(got, "Move to …") || !strings.Contains(got, "Sort this list") {
				t.Errorf("the menu of an entry has Move to … and Sort this list: %q", got)
			}
			b.reach("entry-sheet")
			b.tap(`[data-cm-panel] [data-act="phmove"]`)
			target := b.eval(`(() => { const k = Object.keys(D).find(x => D[x].sid === '` + second + `'); return COLL[k].id; })()`)
			b.reach("move-sheet")
			b.tap(`[data-cm-panel] [data-act="phmoveto"][data-to="` + target + `"]`)
			if !b.waitFor(`(() => { const k = Object.keys(D).find(x => D[x].sid === '` + page + `'); return contOf(k) === '` + target + `'; })()`) {
				t.Errorf("Move to puts the entry into the target: %s", b.eval(`contOf(Object.keys(D).find(x => D[x].sid === '`+page+`'))`))
			}


			// Sort: the target has two entries now; the arrows swap them, Done ends.
			b.tap(probe(b, `[aria-label=Nav1] button`, "Workspace"))
			b.tap(probe(b, `[aria-label=Nav2] .workspace-item`, b.eval(`D['`+target+`'].n`)))
			b.longPress(probe(b, `#tree [data-act="open"]`, "Rack"))
			b.tap(`[data-cm-panel] [data-act="phsort"]`)
			order := `parentList(Object.keys(D).find(x => D[x].sid === '` + page + `')).map(x => D[x].n).join(',')`
			if got := b.eval(order); got != "Rack,Shelf" {
				t.Fatalf("the entry moved lands at the top: %q", got)
			}
			if got := b.eval(`document.querySelectorAll('#tree [data-act="phdown"]').length + ' ' + !!document.querySelector('.workspace-top [data-act="phsortdone"]')`); got != "2 true" {
				t.Errorf("each row of the list gets arrows, the head Done: %q", got)
			}
			b.reach("sorting")
			b.tap(probe(b, `#tree [data-act="phdown"]`, ""))
			if !b.waitFor(order + ` === 'Shelf,Rack'`) {
				t.Errorf("the arrow moves the entry down: %s", b.eval(order))
			}
			b.tap(`.workspace-top [data-act="phsortdone"]`)
			if got := b.eval(`document.querySelectorAll('#tree [data-act="phdown"]').length`); got != "0" {
				t.Errorf("Done ends sorting: %s arrows", got)
			}
			// The server keeps both: after a reload the entry is in the target, in the order the arrows gave.
			b.open(base + "/o/" + page)
			b.ready("Rack")
			if got := b.eval(`(k => contOf(k) + ' ' + parentList(k).map(x => D[x].n).join(','))(Object.keys(D).find(x => D[x].sid === '` + page + `'))`); got != target+" Shelf,Rack" {
				t.Errorf("after a reload the entry is where it was moved, in its order: %q, want %q", got, target+" Shelf,Rack")
			}
		})
	}
}

// The round plus opens a sheet with a note field that has the focus at once; it lands in Quick notes, which can be
// changed, and the types are below it.
func TestThePlusOnAPhone(t *testing.T) {
	for _, size := range phoneSizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			b, base := setupWithDatabase(t)
			b.phone(size[0], size[1])
			b.open(base + "/o/plan")
			b.ready("Network plan")
			fab, bar := b.rect(`[data-fab]`), b.rect(`.tab-bar`)
			if fab.Bottom > bar.Top || fab.Right < float64(size[0])-40 || fab.Width < 48 {
				t.Errorf("the plus is round at the bottom right, above the bar: %+v, bar %+v", fab, bar)
			}
			b.tap(`[data-fab]`)
			if got := b.eval(`document.activeElement?.matches('[data-phnote]') + ' ' + document.querySelector('[data-phinto]').value`); got != "true qn" {
				t.Fatalf("the note field has the focus, Quick notes chosen: %q", got)
			}
			if got := b.eval(`[...document.querySelectorAll('[data-cm-panel] [data-act="newdoc"]')].length > 0`); got != "true" {
				t.Errorf("the types are below the field: %q", got)
			}
			b.reach("new-sheet")
			b.typeText("Call the crane company")
			b.tap(`[data-cm-panel] [data-act="phsave"]`)
			if !b.waitFor(`D[at(0)?.d]?.t === 'notes' && document.querySelector('.workspace').dataset.screen === 'window' && [...document.querySelectorAll('article.typeset [data-notes] > .card')].some(k => k.textContent.trim() === 'Call the crane company')`) {
				t.Fatalf("the note lands in Quick notes, shown: %s", b.eval(`(D[at(0)?.d]?.n) + ' ' + document.querySelector('article.typeset')?.textContent.slice(0, 200)`))
			}
			// Another place: the types of the collection may be made there.
			b.tap(`[data-fab]`)
			coll := b.eval(`C.find(c => !isDeco(c.id) && !c.alias && !c.arch && D[c.id].n === 'ops').id`)
			b.eval(`(() => { const s = document.querySelector('[data-phinto]'); s.value = '` + coll + `'; s.dispatchEvent(new Event('change', {bubbles: true})); })()`)
			if got := b.eval(`document.activeElement?.matches('[data-phnote]') + ' ' + S.into + ' ' + [...document.querySelectorAll('[data-cm-panel] [data-act="newdoc"]')].some(n => !n.disabled)`); got != "true "+coll+" true" {
				t.Errorf("changing the place keeps the field and offers the types: %q", got)
			}
		})
	}
}
