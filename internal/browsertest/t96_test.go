//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strconv"
	"strings"
	"testing"
)

// middleClickOn clicks an element with the middle button, as a hand opening a tab of its own does.
func (b *browser) middleClickOn(selector string) {
	b.t.Helper()
	r := b.rect(selector)
	b.mouse("mouseMoved", r.X, r.Y, 0, 0)
	for _, kind := range []string{"mousePressed", "mouseReleased"} {
		b.call("Input.dispatchMouseEvent", map[string]any{"type": kind, "x": r.X, "y": r.Y, "button": "middle", "buttons": 4, "clickCount": 1}, nil)
	}
}

// windowsOf tells the windows as the workspace holds them: per window its active tab and the names of its tabs, the
// general tab first ("-" while it is empty), the active window marked with a star.
const windowsOf = `S.wins.map((w, i) => (i === S.focus ? '*' : '') + w.a + ':' + w.tabs.map(t => t.d ? D[t.d].n : '-').join(',')).join(' | ')`

// TestFourWindowsSideBySide is the acceptance of M-15 (T-96) with real pointer input: four windows, one document in
// two of them, tabs sorted by dragging, a general tab dragged into another window, each window scrolling and opening on
// its own, and the layout in the address (T-95): a reload and a link sent to someone else open the same windows.
func TestFourWindowsSideBySide(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.call("Emulation.setDeviceMetricsOverride", map[string]any{"width": 1600, "height": 900, "deviceScaleFactor": 1, "mobile": false}, nil)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const c = await post('/api/collections', {title: 'Desk'});
		await fetch('/api/objects/' + c.id + '/grants', {method: 'PUT', headers: json, body: JSON.stringify({kind: 'tenant', role: 'read'})});
		const ids = [];
		for (const title of ['A', 'B', 'C', 'D', 'Long']) ids.push((await post('/api/pages', {title, parent: c.id})).id);
		let after = '';
		for (let i = 0; i < 60; i++) after = (await post('/api/pages/' + ids[4] + '/blocks', {after, md: 'Line ' + i + ' of a long page.'})).id;
		window.made = ids.join(' ');
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the pages for the test were not made")
	}
	ids := strings.Fields(b.eval(`window.made`))
	b.open(base + "/o/" + ids[0])
	b.ready("A")
	open := func(name string) string { return rowNamed(b, name) + ` > [data-act="open"]` }
	wins := func() string { return b.eval(windowsOf) }
	want := func(what, layout string) {
		t.Helper()
		if !b.waitFor(windowsOf + ` === ` + strconv.Quote(layout)) {
			t.Fatalf("%s: %s", what, wins())
		}
	}

	// A middle click opens a tab of its own, loaded.
	for _, name := range []string{"B", "C", "D"} {
		b.middleClickOn(open(name))
	}
	want("three tabs of their own", "*3:A,B,C,D")
	if !b.waitFor(`document.querySelector('[data-win="0"] .workspace-main > header > h1')?.textContent === 'D' && !!D[S.wins[0].tabs[3].d].loaded`) {
		t.Errorf("the tab opened with the middle button shows its document: %s", b.eval(`document.querySelector('[data-win="0"] article.typeset')?.textContent.trim().slice(0, 60)`))
	}

	// Each tab dragged to the right third of the last window opens a column there, up to four.
	tab := func(w, k string) string { return `.workspace-tab[data-dw="` + w + `"][data-dt="` + k + `"]` }
	toRight := func(from, win string) {
		r := b.rect(`[data-win="` + win + `"]`)
		b.dragToX(from, `[data-win="`+win+`"]`, 0.5, r.Width*0.4, nil)
	}
	toRight(tab("0", "1"), "0")
	want("a second column", "2:A,C,D | *1:-,B")
	toRight(tab("0", "1"), "1")
	want("a third column", "1:A,D | 1:-,B | *1:-,C")
	toRight(tab("0", "1"), "2")
	want("a fourth column", "0:A | 1:-,B | 1:-,C | *1:-,D")
	if got := b.eval(`String(document.querySelectorAll('section.workspace-window[data-win]').length)`); got != "4" {
		t.Errorf("four windows side by side: %s", got)
	}

	// One document in two windows: A opens in the general tab of the fourth window, as it is in the first.
	b.clickOn(open("A"), 1)
	want("A twice", "0:A | 1:-,B | 1:-,C | *0:A,D")

	// Tabs sort by dragging: in the first window, Long goes before B.
	b.clickOn(`[data-win="0"] .workspace-main`, 1)
	b.middleClickOn(open("B"))
	b.middleClickOn(open("Long"))
	want("two tabs in the first window", "*2:A,B,Long | 1:-,B | 1:-,C | 0:A,D")
	b.dragToX(tab("0", "2")+` > [role="tab"]`, tab("0", "1"), 0.5, -b.rect(tab("0", "1")).Width*0.4, nil)
	want("Long sorted before B", "*1:A,Long,B | 1:-,B | 1:-,C | 0:A,D")

	// The general tab of the fourth window, dragged onto the second, keeps A there as a tab; the general tab stays,
	// empty.
	b.dragTo(`.workspace-tab[data-dw="3"][data-general] > [role="tab"]`, `[data-win="1"] .workspace-main`, 0.5, nil)
	want("the general tab moved", "1:A,Long,B | *2:-,B,A | 1:-,C | 1:-,D")

	// Each window scrolls on its own: Long scrolled in the first window, opened in the third, starts at its top.
	b.clickOn(tab("0", "1"), 1)
	scroller := func(w string) string {
		return `document.querySelector('[data-sc="` + w + `"]')`
	}
	if !b.waitFor(`document.querySelector('[data-win="0"] .workspace-main > header > h1')?.textContent === 'Long' && document.querySelectorAll('[data-win="0"] article.typeset p').length >= 60`) {
		t.Fatalf("Long in the first window: %s", wins())
	}
	b.eval(`(() => { const s = ` + scroller("0") + `; s.scrollTop = 600; s.dispatchEvent(new Event('scroll')); return 1; })()`)
	b.clickOn(`[data-win="2"] .workspace-main`, 1)
	b.clickOn(open("Long"), 1)
	want("Long in the third window too", "1:A,Long,B | 2:-,B,A | *0:Long,C | 1:-,D")
	if got := b.eval(`String(Math.round((` + scroller("2") + `).scrollTop)) + ' ' + String((` + scroller("0") + `).scrollTop > 300)`); got != "0 true" {
		t.Errorf("each window scrolls on its own: %s", got)
	}

	// The layout is in the address: the path is the document of the active tab, and a reload opens the same windows.
	if got := b.eval(`location.pathname`); got != "/o/"+ids[4] {
		t.Errorf("the path is the document opened last: %s", got)
	}
	// Choosing a tab in another window puts its document into the path.
	b.clickOn(tab("1", "1")+` > [role="tab"]`, 1)
	if !b.waitFor(`location.pathname === '/o/` + ids[1] + `'`) {
		t.Errorf("the path follows the tab chosen: %s, %s", b.eval(`location.pathname`), wins())
	}
	address := b.eval(`location.pathname + location.search`)
	if !strings.Contains(address, "?w=") {
		t.Fatalf("the windows are in the address: %s", address)
	}
	layout := wins()
	b.eval(`location.reload()`)
	b.collect()
	want("after a reload", layout)
	// A link to it, opened in another browser, shows the same windows to someone who may read them.
	b.signInWith("bob", "Bob", "")
	b.open(base + address)
	want("a sent link", layout)
	if !b.waitFor(`document.querySelector('[data-win="2"] .workspace-main > header > h1')?.textContent === 'Long'`) {
		t.Errorf("the active window of the link shows its document: %s", b.eval(`location.pathname`))
	}
	b.signIn(true)
}
