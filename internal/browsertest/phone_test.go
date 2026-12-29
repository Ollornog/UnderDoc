//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// phone makes the page a phone of this size: a narrow viewport, touch instead of a mouse, and no hover.
func (b *browser) phone(width, height int) {
	b.t.Helper()
	b.call("Emulation.setDeviceMetricsOverride", map[string]any{"width": width, "height": height, "deviceScaleFactor": 1, "mobile": true}, nil)
	b.call("Emulation.setTouchEmulationEnabled", map[string]any{"enabled": true, "maxTouchPoints": 5}, nil)
	b.call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "hover", "value": "none"}, {"name": "pointer", "value": "coarse"}}}, nil)
}

// tap touches the middle of an element with a finger, briefly.
func (b *browser) tap(selector string) {
	b.t.Helper()
	r := b.rect(selector)
	b.pressAt(r.X, r.Y, 60*time.Millisecond)
}

// pressAt holds a finger still on a point for a while and lifts it.
func (b *browser) pressAt(x, y float64, hold time.Duration) {
	b.t.Helper()
	b.call("Input.dispatchTouchEvent", map[string]any{"type": "touchStart", "touchPoints": []map[string]any{{"x": x, "y": y}}}, nil)
	time.Sleep(hold)
	b.call("Input.dispatchTouchEvent", map[string]any{"type": "touchEnd", "touchPoints": []map[string]any{}}, nil)
}

// longPress holds a finger on the middle of an element for most of a second.
func (b *browser) longPress(selector string) {
	b.t.Helper()
	r := b.rect(selector)
	b.pressAt(r.X, r.Y, 800*time.Millisecond)
}

// longPressFreeNav2 holds a finger on the free part of nav2, below its entries.
func (b *browser) longPressFreeNav2() {
	b.t.Helper()
	r := b.rect("[aria-label=Nav2]")
	b.pressAt(r.X, r.Bottom-6, 800*time.Millisecond)
}

// unreachable lists everything of the workspace a hand cannot get to on this screen: a control outside the window and
// not in a list that scrolls to it, cut off by something that does not scroll, covered by something that is not a menu
// or drawer opened over it, or not to be seen at all (shown only to a pointer that hovers); text cut off without the
// dots that say there is more; a column, window, drawer or menu that scrolls sideways; and the page itself scrolling
// sideways. Lists that scroll are scrolled to each control in turn, as a finger would.
const unreachable = `(() => {
	const W = innerWidth, H = innerHeight, bad = [];
	if (document.documentElement.scrollWidth > W || document.body.scrollWidth > W) bad.push('the page scrolls sideways: ' + document.documentElement.scrollWidth + ' > ' + W);
	const name = e => (e.dataset.act ? e.dataset.act + (e.dataset.id ? ':' + e.dataset.id : '') + ' ' : '') + JSON.stringify((e.getAttribute('aria-label') || e.title || e.textContent || e.placeholder || '').trim().replace(/\s+/g, ' ').slice(0, 30)) + ' ' + e.tagName.toLowerCase() + (typeof e.className === 'string' && e.className.trim() ? '.' + e.className.trim().split(/\s+/).join('.') : '');
	const scrolls = s => /(auto|scroll)/.test(s);
	// Columns, windows, drawers and menus do not scroll sideways: what is wider than they are is cut off for a hand.
	for (const p of document.querySelectorAll('#root :is([aria-label=Nav1], [aria-label=Nav2], [aria-label=Nav3], #tree, [data-sc], [data-drawer], aside.card, [data-cm-panel], [data-menu], .editor-handle [role=menu], .cm-editor .command, .workspace-windows, .workspace-window)')) {
		if (p.getClientRects().length && getComputedStyle(p).overflowX !== 'visible' && p.scrollWidth > p.clientWidth + 1) bad.push('scrolls sideways (' + p.scrollWidth + ' > ' + p.clientWidth + '): ' + name(p));
	}
	// Text cut by an edge that does not scroll, without the dots that say there is more.
	const walk = document.createTreeWalker(document.getElementById('root'), NodeFilter.SHOW_TEXT);
	for (let n = walk.nextNode(); n; n = walk.nextNode()) {
		const el = n.parentElement;
		if (!n.textContent.trim() || !el.getClientRects().length || getComputedStyle(el).visibility === 'hidden') continue;
		const range = document.createRange(); range.selectNodeContents(n);
		const t = range.getBoundingClientRect();
		if (t.width < 1) continue;
		for (let p = el; p && p !== document.documentElement; p = p.parentElement) { const s = getComputedStyle(p);
			if (s.textOverflow === 'ellipsis' || scrolls(s.overflowX)) break;
			if (s.overflowX === 'visible') continue;
			const q = p.getBoundingClientRect();
			// Two pixels: the letter spacing after the last letter of a label in capitals is no ink.
			if (t.left < q.left - 2 || t.right > q.right + 2) bad.push('text cut off by ' + name(p) + ' (' + Math.round(t.left) + '-' + Math.round(t.right) + ' in ' + Math.round(q.left) + '-' + Math.round(q.right) + '): ' + JSON.stringify(n.textContent.trim().slice(0, 30)));
			break; }
	}
	// A finger hits a row: every row of a list, of a sheet and of the bar is at least 48px high (T-105).
	if (document.querySelector('.workspace[data-form=phone]')) for (const e of document.querySelectorAll('#root :is([aria-label=Nav2] .workspace-item, #tree li > div:not(:has(> hr:only-child)), [data-cm-panel] [role=menuitem], .tab-bar > *)')) {
		const h = e.getBoundingClientRect().height;
		if (e.getClientRects().length && h > 0 && h < 47.5) bad.push('a row lower than 48px (' + Math.round(h) + '): ' + name(e));
	}
	// On a phone a sheet dims the whole screen behind it.
	const layer = '[data-popover], [data-cm-panel], .workspace[data-form=phone] .context-menu, [data-menu], [data-drawer], .editor-handle [role=menu], .cm-editor .command, .editor-bar, .toaster, [aria-label=Nav2], [aria-label=Nav3]';
	for (const e of document.querySelectorAll('#root :is(button, input, textarea, select, a[href], [role=menuitem]):not([data-grip])')) {
		if (!e.getClientRects().length || getComputedStyle(e).visibility === 'hidden') continue;
		let r = e.getBoundingClientRect();
		if (r.width < 1 || r.height < 1) continue;
		let opacity = 1;
		for (let p = e; p; p = p.parentElement) opacity *= +getComputedStyle(p).opacity;
		if (opacity < 0.2) { bad.push('not to be seen: ' + name(e)); continue; }
		// A finger scrolls what scrolls, nothing else.
		const fixed = [];
		for (let p = e.parentElement; p; p = p.parentElement) { const s = getComputedStyle(p); if (!scrolls(s.overflowX) || !scrolls(s.overflowY)) fixed.push([p, p.scrollLeft, p.scrollTop, scrolls(s.overflowX), scrolls(s.overflowY)]); }
		e.scrollIntoView({block: 'nearest', inline: 'nearest'});
		let hidden = false;
		for (const [p, x, y, sx, sy] of fixed) { if ((!sx && p.scrollLeft !== x) || (!sy && p.scrollTop !== y)) hidden = true; if (!sx) p.scrollLeft = x; if (!sy) p.scrollTop = y; }
		r = e.getBoundingClientRect();
		if (hidden) { bad.push('only behind something that does not scroll: ' + name(e)); continue; }
		if (r.left < -1 || r.right > W + 1 || r.top < -1 || r.bottom > H + 1) { bad.push('outside the screen (' + Math.round(r.left) + ',' + Math.round(r.top) + ' ' + Math.round(r.width) + 'x' + Math.round(r.height) + '): ' + name(e)); continue; }
		let cut = false;
		for (let p = e.parentElement; p && p !== document.documentElement; p = p.parentElement) { const s = getComputedStyle(p); if (s.overflowX === 'visible' && s.overflowY === 'visible') continue;
			const q = p.getBoundingClientRect(); if (r.left < q.left - 1 || r.right > q.right + 1 || r.top < q.top - 1 || r.bottom > q.bottom + 1) { cut = true; bad.push('cut off by ' + name(p) + ': ' + name(e)); break; } }
		if (cut) continue;
		const top = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
		if (!top || top === e || e.contains(top) || top.contains(e)) continue;
		// A menu, a drawer, or nav2 and nav3 opened over the window cover what lies below them on purpose.
		const over = top.closest(layer);
		if (!over || over.contains(e)) bad.push('covered by ' + name(top) + ': ' + name(e));
	}
	return JSON.stringify(bad);
})()`

// reach fails the test for everything of this state a hand cannot get to, and keeps a picture of it.
func (b *browser) reach(state string) {
	b.t.Helper()
	time.Sleep(250 * time.Millisecond) // the bar of a block fades in
	var bad []string
	if err := json.Unmarshal([]byte(b.eval(unreachable)), &bad); err != nil {
		b.t.Fatal(err)
	}
	if len(bad) > 0 {
		b.t.Errorf("%s: %d things out of reach:\n\t%s", state, len(bad), strings.Join(bad, "\n\t"))
	}
	b.shot(fmt.Sprintf("phone-%d-%s", int(b.rect("html").Width), state))
}

// phoneSizes are a common phone and a small one.
var phoneSizes = [][2]int{{390, 844}, {360, 740}}

// sheetAtTheBottom says whether the open menu is a sheet: its panel lies along the bottom edge over the whole width, and
// the screen behind it is dimmed.
const sheetAtTheBottom = `(() => {
	const m = document.querySelector('.context-menu'), p = m && m.querySelector(':scope > [data-cm-panel]');
	if (!p) return 'no menu is open';
	const r = p.getBoundingClientRect(), back = getComputedStyle(m).backgroundColor;
	if (Math.abs(r.bottom - innerHeight) > 1 || r.left > 1 || Math.abs(r.right - innerWidth) > 1) return 'the panel lies at ' + JSON.stringify(r);
	if (/rgba\(0, 0, 0, 0\)|transparent/.test(back)) return 'nothing behind the sheet is dimmed: ' + back;
	return 'true';
})()`

// rackPage makes a collection with a page of two blocks through the API, as a setup, and returns the ID of the page.
func rackPage(b *browser) string {
	b.t.Helper()
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const team = await post('/api/collections', {title: 'Team'});
		const page = await post('/api/pages', {title: 'Rack', parent: team.id});
		const b1 = await post('/api/pages/' + page.id + '/blocks', {md: '## Switches', after: ''});
		await post('/api/pages/' + page.id + '/blocks', {md: 'Two in the rack, with a line of text long enough to wrap on a phone.', after: b1.id});
		window.made = page.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		b.t.Fatal("the page for the test was not made")
	}
	return b.eval(`window.made`)
}

// At phone width nothing is cut off and everything can be reached in the phone's own layout (variant A of T-10, T-105):
// the page never scrolls sideways, and every control of the workspace in its main states lies on the screen or in a list
// that scrolls to it, can be seen without hovering, and is not covered, at the width of a common phone and of a small
// one; every row is at least 48px high.
func TestNothingIsCutOffOnAPhone(t *testing.T) {
	for _, size := range phoneSizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			b, base := setupWithDatabase(t)
			b.phone(size[0], size[1])
			b.open(base + "/o/plan")
			b.ready("Network plan")
			page := rackPage(b)
			b.open(base + "/o/plan")
			b.ready("Network plan")
			b.reach("plan")
			for _, sheet := range []string{`.workspace-top [data-act="phsheet"][data-id="more"]`, `[aria-label=Nav1] [data-id="open"]`, `[aria-label=Nav1] [data-id="views"]`, `[data-fab]`} {
				b.tap(sheet)
				b.waitFor(`!!document.querySelector('.context-menu > [data-cm-panel]')`)
				b.reach(b.eval(`document.querySelector('.context-menu > [data-cm-panel]').getAttribute('aria-label').toLowerCase().replace(/\W+/g, '-')`))
				b.press("Escape", "Escape", 27, 0)
			}
			b.tap(`[aria-label=Nav1] [data-id="workspace"]`)
			b.reach("nav2")
			b.longPressFreeNav2()
			b.reach("nav2-menu")
			b.tap(probe(b, `[data-cm-panel] button`, "Problems"))
			b.ready("Problems")
			b.reach("problems")
			b.tap(`[aria-label=Nav1] [data-id="workspace"]`)
			b.longPressFreeNav2()
			b.tap(probe(b, `[data-cm-panel] button`, "Trash"))
			b.ready("Trash")
			b.reach("trash")
			b.tap(`[aria-label=Nav1] [data-id="workspace"]`)
			b.tap(probe(b, `[aria-label=Nav2] .workspace-item`, "Team"))
			b.reach("collection")
			b.tap(`[aria-label=Nav3] section > header .btn:not(:disabled)`)
			b.reach("new-in-a-collection")
			b.press("Escape", "Escape", 27, 0)
			b.longPress(`[aria-label=Nav3] li > div [data-act="open"]`)
			b.reach("entry-menu")
			b.press("Escape", "Escape", 27, 0)
			b.tap(`[aria-label=Nav1] [data-id="search"]`)
			b.reach("search")
			b.tap(`[aria-label=Nav1] [data-id="views"]`)
			b.tap(`[data-cm-panel] [data-id="profile"]`)
			b.reach("profile")

			b.open(base + "/o/" + page)
			b.ready("Rack")
			b.reach("page")
			b.tap(`.workspace-top [data-act="phsheet"][data-id="more"]`)
			b.tap(`[data-cm-panel] [data-act="cmt"]`)
			b.reach("comments")
			// reach scrolled the drawer to its last control: a finger scrolls back up to its close button.
			b.eval(`document.querySelector('[data-win="0"] aside[data-drawer]').scrollTop = 0`)
			b.clickOn(`[data-win="0"] aside[data-drawer] [data-act="cmt"]`, 1)
			b.tap(`.workspace-top [data-act="phsheet"][data-id="more"]`)
			b.tap(`[data-cm-panel] [data-act="gear"]`)
			b.reach("gear")
			// reach scrolled the drawer to its last control: a finger scrolls back up to its close button.
			b.eval(`document.querySelector('[data-win="0"] aside[data-drawer]').scrollTop = 0`)
			b.clickOn(`[data-win="0"] aside[data-drawer] [data-act="gear"]`, 1)
			b.tap(`article.typeset [data-block="b2"] > .editor-handle > button`)
			b.reach("block-menu")
			b.press("Escape", "Escape", 27, 0)
			// The drawer lies over the whole window, its head too (as C22's drawer does): it closes first.
			if b.eval(`!!document.querySelector('aside[data-drawer]')`) == "true" {
				t.Fatalf("the drawer of the metadata closes: %s", b.eval(`document.querySelector('aside[data-drawer]').getAttribute('aria-label')`))
			}
			b.tap(`[data-win="0"] [data-mode]`)
			b.waitFor(`!!document.querySelector('.cm-editor .cm-line')`)
			b.tap(`.cm-editor .cm-line`)
			b.reach("block-bar")
			b.press("End", "End", 35, 2)
			b.typeKeys("\n\n/")
			b.waitFor(`!!document.querySelector('.cm-editor .command')`)
			b.reach("kinds")
		})
	}
}

// No document of the made-up content, with its speech bubbles, tables and boards, makes its window scroll sideways on a
// phone: what is wider scrolls in its own frame, as a table does.
func TestNoDocumentScrollsSidewaysOnAPhone(t *testing.T) {
	for _, size := range [][2]int{{390, 844}, {360, 740}} {
		b, base := setup(t)
		b.phone(size[0], size[1])
		b.open(base + "/dev/ui")
		b.ready("")
		b.eval(`window.over = []; window.swept = 0; (async () => {
			for (const id of Object.keys(D).filter(k => !D[k].real && !k.startsWith('dir:'))) {
				openDoc(id); render(); await new Promise(r => setTimeout(r, 20)); window.swept++;
				for (const s of document.querySelectorAll('.workspace-window[data-focus] [data-sc]')) if (s.scrollWidth > s.clientWidth + 1) window.over.push(id + ' (' + s.scrollWidth + ' > ' + s.clientWidth + ')');
			}
			window.done = true; })()`)
		if !b.waitFor(`window.done === true`) {
			t.Fatal("the sweep did not end")
		}
		if got := b.eval(`window.swept > 40 ? window.over.join(', ') : 'only ' + window.swept + ' documents'`); got != "" {
			t.Errorf("%dx%d: windows scroll sideways: %s", size[0], size[1], got)
		}
	}
}

// inSight tells whether an element can be seen without hovering, lies inside the window of the page and is the one a
// finger on its middle would touch.
const inSight = `(sel => { const e = document.querySelector(sel), r = e.getBoundingClientRect(), w = document.querySelector('[data-win="0"] [data-sc]').getBoundingClientRect();
	let o = 1; for (let p = e; p; p = p.parentElement) o *= +getComputedStyle(p).opacity;
	return o >= 0.3 && r.left >= w.left && r.right <= w.right && document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2)?.closest(sel) === e; })`

// On a touch screen there is no hover: the handle of a block and its speech bubble are in sight, and a tap on the handle
// opens its menu; in the editor, the handles are in sight, and "/" on an empty line opens the list of kinds inside the
// window.
func TestTouchReachesTheHandleAndTheKinds(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.phone(390, 844)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	page := rackPage(b)
	b.open(base + "/o/" + page)
	b.ready("Rack")
	if got := b.eval(inSight + `('article.typeset [data-block="b2"] > .editor-handle > button') + ' ' + ` + inSight + `('article.typeset [data-comment][data-id="b2"]')`); got != "true true" {
		t.Errorf("the handle and the speech bubble are in sight and inside the window without hovering: %q", got)
	}
	b.tap(`article.typeset [data-block="b2"] > .editor-handle > button`)
	if !b.waitFor(`!!document.querySelector('.editor-handle [role=menu] [data-act="blkedit"]')`) {
		t.Fatal("a tap on the handle opens the menu of the block")
	}
	b.tap(`.editor-handle [role=menu] [data-act="blkedit"]`)
	if !b.waitFor(editorAt("b2")) {
		t.Fatalf("Edit this block opens the editor at b2: %s", b.eval(`document.activeElement?.outerHTML.slice(0, 100)`))
	}
	if got := b.eval(inSight + `('.cm-ud-marker[data-edb="b2"] .editor-handle > button') + ' ' + ` + inSight + `('.cm-ud-marker[data-edb="b1"] .editor-handle > button')`); got != "true true" {
		t.Errorf("the handle of each block is in sight and inside the window: %q", got)
	}
	b.press("End", "End", 35, 2) // Ctrl+End: the end of the page
	b.typeKeys("\n\n/")
	if !b.waitFor(`!!document.querySelector('.cm-editor .command')`) {
		t.Fatal("/ on an empty line opens the list of kinds")
	}
	if got := b.eval(inSight + `('.cm-editor .command')`); got != "true" {
		t.Errorf("the list of kinds is inside the window")
	}
	b.shot("phone-touch-kinds")
}

// A long press is the right click (ADR-17): it opens the menu of an entry as a sheet from the bottom, and lifting the
// finger opens nothing; on the free part of nav2 it reaches the problems and the trash. A short tap stays a tap.
func TestLongPressIsTheRightClick(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.phone(390, 844)
	b.open(base + "/o/~ops/plain.md")
	b.ready("plain")
	b.tap(`[aria-label=Nav1] [data-id="workspace"]`)
	b.tap(probe(b, `[aria-label=Nav2] .workspace-item`, "ops"))
	b.longPress(probe(b, `[aria-label=Nav3] li > div > button:not([data-toggle])`, "Network plan"))
	if !b.waitFor(`document.querySelector('[data-cm-panel] > [role=heading]')?.textContent === 'Network plan'`) {
		t.Fatalf("a long press opens the menu of the entry: %s", b.eval(`document.querySelector('[data-cm-panel]')?.innerText`))
	}
	time.Sleep(200 * time.Millisecond)
	if got := b.eval(`document.querySelector('.workspace').dataset.screen + ' ' + !!document.querySelector('[data-cm-panel]')`); got != "nav3 true" {
		t.Errorf("lifting the finger opens nothing and keeps the menu: %q", got)
	}
	if got := b.eval(sheetAtTheBottom); got != "true" {
		t.Errorf("the menu is a sheet along the bottom edge, over the whole width: %s", got)
	}
	b.shot("phone-long-press")
	b.press("Escape", "Escape", 27, 0)
	b.tap(`[aria-label=Nav1] [data-id="workspace"]`)
	b.longPressFreeNav2()
	if got := b.eval(`[...document.querySelectorAll('[data-cm-panel] button')].map(n => n.textContent.trim()).join(', ')`); !strings.Contains(got, "Problems") || !strings.Contains(got, "Trash") {
		t.Errorf("the free part of nav2 offers the problems and the trash: %q", got)
	}
	b.press("Escape", "Escape", 27, 0)
	b.tap(probe(b, `[aria-label=Nav2] .workspace-item`, "ops"))
	b.tap(probe(b, `[aria-label=Nav3] li > div > button:not([data-toggle])`, "Network plan"))
	b.ready("Network plan")
}
