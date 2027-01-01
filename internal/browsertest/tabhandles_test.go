//go:build browser

// SPDX-License-Identifier: MIT

// The remaining handles of windows and tabs of M-15 (T-224), each in the real app with real pointer and keyboard input:
// a double click on the tab row, the status line, the preview of a drag to the edge, tabs that shrink, the scroll
// position of each tab, and Find on the page.
package browsertest

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// write adds paragraphs as blocks to a page of the set, through the API, as a setup.
func (s *tabSet) write(page string, paragraphs ...string) {
	s.t.Helper()
	quoted := make([]string, len(paragraphs))
	for k, p := range paragraphs {
		quoted[k] = strconv.Quote(p)
	}
	s.eval(`window.written = null; (async () => {
		let after = '';
		for (const md of [` + strings.Join(quoted, ",") + `]) {
			const r = await fetch('/api/pages/` + s.ids[page] + `/blocks', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({after, md})});
			if (!r.ok) { window.written = 'failed ' + r.status; return; }
			after = (await r.json()).id;
		}
		window.written = 'done';
	})()`)
	if !s.waitFor(`!!window.written`) || s.eval(`window.written`) != "done" {
		s.t.Fatalf("the blocks of %s were not written: %s", page, s.eval(`window.written`))
	}
}

// longList is one block, a list, long enough for a window to scroll far.
func longList(name string) string {
	var list strings.Builder
	for i := range 150 {
		fmt.Fprintf(&list, "- Line %d of %s.\n", i, name)
	}
	return list.String()
}

// TestADoubleClickOnTheEmptyTabRowOpensNew: the empty part of a tab row, in the active window and in another one.
func TestADoubleClickOnTheEmptyTabRowOpensNew(t *testing.T) {
	s := newTabSet(t, "A", "B")
	s.lay("*1:-,A | 1:-,B")

	for _, w := range []int{0, 1} {
		s.lay("*1:-,A | 1:-,B") // window 1 is not the active one
		if got := s.eval(`String(!!document.querySelector('[data-menu="quick"]'))`); got != "false" {
			t.Fatalf("New is closed before the double click: %s", got)
		}
		win := fmt.Sprintf(`[data-win="%d"]`, w)
		row, last := s.rect(win+` .workspace-tabs`), s.rect(win+` .workspace-tab[data-dt="1"]`)
		x, y := last.Right+24, last.Y
		if x >= row.Right {
			t.Fatalf("window %d has no empty part of its tab row: last tab ends at %.0f, the row at %.0f", w, last.Right, row.Right)
		}
		at := s.eval(fmt.Sprintf(`(() => { const n = document.elementFromPoint(%f, %f); return n.closest('%s .workspace-tabs') && !n.closest('.workspace-tab,button') ? 'empty' : n.outerHTML.slice(0, 160); })()`, x, y, win))
		if at != "empty" {
			t.Fatalf("window %d: the point is not the empty part of the row: %s", w, at)
		}
		s.mouse("mouseMoved", x, y, 0, 0)
		for n := 1; n <= 2; n++ {
			s.mouse("mousePressed", x, y, n, 0)
			s.mouse("mouseReleased", x, y, n, 0)
		}
		if !s.waitFor(`!!document.querySelector('` + win + ` [data-menu="quick"]') && document.activeElement?.matches('[data-quick]')`) {
			t.Fatalf("a double click on the empty tab row of window %d opens New there, ready to type: menu %s, focus %s", w,
				s.eval(`String(document.querySelector('[data-menu="quick"]')?.closest('[data-win]')?.dataset.win)`), s.eval(`document.activeElement?.outerHTML.slice(0, 120)`))
		}
		if got := s.eval(`String(document.querySelectorAll('[data-menu="quick"]').length) + ' ' + S.focus`); got != "1 "+strconv.Itoa(w) {
			t.Errorf("one New, and window %d is the active one: %q", w, got)
		}
		s.press("Escape", "Escape", 27, 0)
	}
}

// statusOf is the status line of the first window, its entries joined.
const statusOf = `[...document.querySelectorAll('[data-win="0"] footer > span')].map(n => n.textContent.trim()).filter(Boolean).join(' / ')`

// TestTheStatusLineCounts: words, characters and lines of a real page, and again after a change in the editor. The
// lines are those one sees: no front matter, no empty lines, no markers of Markdown (B-72).
func TestTheStatusLineCounts(t *testing.T) { statusAfterAChange(t, false) }

// TestTheStatusLineCountsWhileWriting: the line counts what is there, also before the page is read again (B-71).
func TestTheStatusLineCountsWhileWriting(t *testing.T) { statusAfterAChange(t, true) }

// statusAfterAChange counts a page, changes it in the editor and counts again, if asked also while still editing.
func statusAfterAChange(t *testing.T, whileEditing bool) {
	t.Helper()
	s := newTabSet(t, "Counted")
	s.write("Counted", "alpha beta gamma", "delta epsilon")
	s.open(s.base + "/o/" + s.ids["Counted"])
	s.ready("Counted")
	// counts waits for the words and lines and gives the characters.
	counts := func(what string, words, lines int) int {
		t.Helper()
		shown := fmt.Sprintf(`(() => { const m = (`+statusOf+`).match(/^(\d+) words \/ (\d+) characters \/ (\d+) lines \//); return m && m[1] === '%d' && m[3] === '%d' ? m[2] : ''; })()`, words, lines)
		if !s.waitFor(shown + ` !== ''`) {
			t.Fatalf("%s: the status line reads %q, want %d words and %d lines", what, s.eval(statusOf), words, lines)
		}
		n, err := strconv.Atoi(s.eval(shown))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	// 3 + 2 words in two lines.
	before := counts("the page as written", 5, 2)
	if before != 30 { // 16 + 13 characters of text and a line break
		t.Errorf("the characters of the text are counted: %d", before)
	}

	s.clickOn(`[data-win="0"] [data-act="edit"]`, 1)
	if !s.waitFor(`!!document.querySelector('.cm-editor .cm-line') && !!EDS[at(0).d]?.ed`) {
		t.Fatal("no editor")
	}
	s.clickOn(`.cm-content`, 1)
	s.press("End", "End", 35, 2)
	s.typeKeys("\n\nzeta eta")
	if !s.waitFor(`EDS[at(0).d]?.ed.text().endsWith('zeta eta') && document.querySelector('[data-edstatus]')?.textContent === 'Saved'`) {
		t.Fatalf("the change was not saved: %q", s.eval(`EDS[at(0).d]?.ed.text()`))
	}
	s.settled()
	// Saved, and still in the editor.
	if whileEditing {
		if after := counts("after the change, while editing", 7, 3); after != before+9 {
			t.Errorf("while editing the change adds nine characters: %d before, %d after", before, after)
		}
	}
	s.clickOn(`[data-win="0"] [data-act="edit"]`, 1)
	if !s.waitFor(`!document.querySelector('.cm-editor') && document.querySelector('[data-win="0"] article.typeset')?.textContent.includes('zeta eta')`) {
		t.Fatal("reading does not show the change")
	}
	// Two more words, eight characters and a line break, one more line.
	if after := counts("after the change", 7, 3); after != before+9 {
		t.Errorf("the change adds nine characters: %d before, %d after", before, after)
	}
}

// TestTheStatusLineOfAnEmptyPage: nothing written is nothing counted.
func TestTheStatusLineOfAnEmptyPage(t *testing.T) {
	s := newTabSet(t, "Blank")
	s.open(s.base + "/o/" + s.ids["Blank"])
	s.ready("Blank")
	if !s.waitFor(`(` + statusOf + `).startsWith('0 words / 0 characters / 0 lines / ')`) {
		t.Errorf("an empty page has no words and no characters: %q", s.eval(statusOf))
	}
	// Comments are not seen, and one without an end takes the rest.
	if got := s.eval(`JSON.stringify(['a<!-- x -->b', '<!--<!-- -->-->', 'c\n<!-- no end\nd'].map(seenLines))`); got != `[["ab"],["-->"],["c"]]` {
		t.Errorf("the lines seen around comments: %s", got)
	}
}

// TestADragToTheEdgeShowsAPreview: before the drop, a tab held at the left or right third of a window shows where the
// new column would be, and the middle shows none; the drop makes the column on the side shown.
func TestADragToTheEdgeShowsAPreview(t *testing.T) {
	s := newTabSet(t, "A", "B", "C")
	// preview tells the drop zones that are on the screen: kind, word, and the third of the window they cover.
	preview := func() string {
		return s.eval(`[...document.querySelectorAll('[data-win="0"] [data-drop-zone]')].filter(n => n.getClientRects().length && getComputedStyle(n).visibility !== 'hidden').map(n => {
			const r = n.getBoundingClientRect(), w = n.closest('[data-win]').getBoundingClientRect(), mid = (r.left + r.right) / 2 - w.left;
			return [n.dataset.dropZone, n.textContent, mid < w.width / 3 ? 'left' : mid > w.width * 2 / 3 ? 'right' : 'middle', r.width > 40 && r.height > 100 && r.width < w.width * 0.6].join(':'); }).join(' ')`)
	}
	for _, side := range []struct {
		name  string
		dx    float64 // of the window's width, from its middle
		want  string
		after string
	}{
		// B, the active tab, moves out; the window it leaves shows its next tab, C.
		{"left", -0.4, "start:New column:left:true", "*1:-,B | 2:-,A,C"},
		{"right", 0.4, "end:New column:right:true", "2:-,A,C | *1:-,B"},
	} {
		s.lay("*2:-,A,B,C")
		if got := preview(); got != "" {
			t.Fatalf("no preview without a drag: %q", got)
		}
		win := s.rect(`[data-win="0"]`)
		s.dragToX(tabAt(0, 2), `[data-win="0"]`, 0.5, win.Width*side.dx, func() {
			if got := preview(); got != side.want {
				t.Errorf("held at the %s edge: %q, want %q", side.name, got, side.want)
			}
			s.shot("drag-preview-" + side.name)
		})
		s.want("the drop at the "+side.name+" edge", side.after)
		if got := s.eval(`String([...document.querySelectorAll('[data-drop-zone]')].filter(n => n.getClientRects().length).length)`); got != "0" {
			t.Errorf("no preview after the drop at the %s edge: %s", side.name, got)
		}
	}

	// The middle of the window itself makes no column and shows none.
	s.lay("*2:-,A,B,C")
	s.dragToX(tabAt(0, 2), `[data-win="0"]`, 0.5, 0, func() {
		if got := preview(); got != "" {
			t.Errorf("held in the middle of its own window: %q", got)
		}
	})
	s.want("the drop in the middle", "*2:-,A,B,C")
}

// TestManyTabsShrink: like browser tabs, they get narrower, and with twelve of them in one window none hides beyond
// the edge of the row; past the narrowest the row scrolls (the test below).
func TestManyTabsShrink(t *testing.T) { tabsShrink(t, 12) }

// TestTwiceAsManyTabsStayInTheRow: past the narrowest tab the row scrolls sideways, and no tab is lost: the chosen one
// is in view, the keyboard reaches every one, and the wheel turns the row; in one window and in two columns (B-73).
func TestTwiceAsManyTabsStayInTheRow(t *testing.T) {
	var names []string
	for i := range 24 {
		names = append(names, fmt.Sprintf("Quarterly-report-%02d", i+1))
	}
	s := newTabSet(t, names...)
	row := func(w int) string {
		return fmt.Sprintf(`document.querySelector('[data-win="%d"] .workspace-tabs [role="tablist"]')`, w)
	}
	// shown tells whether the tab is wholly inside what its row shows, and can be clicked there.
	shown := func(w, k int) string {
		return `(() => { const t = document.querySelector('` + tabAt(w, k) + `').getBoundingClientRect(), r = ` + row(w) + `.getBoundingClientRect();
			return t.left >= r.left - 1 && t.right <= r.right + 1 && !!document.elementFromPoint(t.left + t.width / 2, t.top + t.height / 2)?.closest('` + tabAt(w, k) + `'); })()`
	}
	scrolls := func(w int) {
		t.Helper()
		if got := s.eval(`String(` + row(w) + `.scrollWidth > ` + row(w) + `.clientWidth && getComputedStyle(` + row(w) + `).overflowX === 'auto')`); got != "true" {
			t.Fatalf("window %d: the row does not scroll: %s of %s", w, s.eval(`String(`+row(w)+`.clientWidth)`), s.eval(`String(`+row(w)+`.scrollWidth)`))
		}
		if got := s.eval(`String(Math.min(...[...` + row(w) + `.querySelectorAll('.workspace-tab:not([data-general])')].map(t => t.getBoundingClientRect().width)) >= 70)`); got != "true" {
			t.Errorf("window %d: the tabs shrink below their narrowest", w)
		}
	}

	s.lay("*1:-," + strings.Join(names, ","))
	scrolls(0)
	if s.eval(shown(0, 1)) != "true" || s.eval(shown(0, 24)) == "true" {
		t.Fatalf("the first tab is chosen and in view, the last one beyond the edge: %s, %s", s.eval(shown(0, 1)), s.eval(shown(0, 24)))
	}
	// The keyboard reaches the last tab, and choosing it keeps it in view through the redraw.
	s.eval(`(() => { document.querySelector('` + tabAt(0, 24) + ` > [role="tab"]').focus(); return 1; })()`)
	s.typeKeys("\n")
	s.want("the last tab is chosen by the keyboard", "*24:-,"+strings.Join(names, ","))
	if !s.waitFor(shown(0, 24)) {
		t.Errorf("the chosen tab is not in view")
	}
	// A redraw keeps where the row was scrolled to; the wheel turns it back.
	before := s.eval(`String(` + row(0) + `.scrollLeft)`)
	s.eval(`(() => { render(); return 1; })()`)
	if got := s.eval(`String(` + row(0) + `.scrollLeft)`); got != before {
		t.Errorf("a redraw moved the row from %s to %s", before, got)
	}
	r := s.rect(`[data-win="0"] .workspace-tabs [role="tablist"]`)
	s.call("Input.dispatchMouseEvent", map[string]any{"type": "mouseWheel", "x": r.X, "y": r.Y, "deltaX": 0, "deltaY": -4000}, nil)
	if !s.waitFor(shown(0, 1)) {
		t.Errorf("the wheel does not turn the row back: %s", s.eval(`String(`+row(0)+`.scrollLeft)`))
	}
	s.eval(`(() => { render(); return 1; })()`)
	if s.eval(shown(0, 1)) != "true" {
		t.Errorf("a redraw scrolls back to the chosen tab, although nothing changed")
	}
	s.shot("many-tabs")

	// Two columns, each with its own row and its own chosen tab in view.
	s.lay("12:-," + strings.Join(names[:12], ",") + " | *7:-," + strings.Join(names[12:], ","))
	for w, k := range []int{12, 7} {
		scrolls(w)
		if !s.waitFor(shown(w, k)) {
			t.Errorf("window %d: its chosen tab %d is not in view", w, k)
		}
	}
	s.shot("many-tabs-columns")
}

// tabsShrink opens two tabs and then count of them in one window of 1600 px, with names too long to stand side by side.
func tabsShrink(t *testing.T, count int) {
	t.Helper()
	var names []string
	for i := range count {
		names = append(names, fmt.Sprintf("Quarterly-report-%02d", i+1))
	}
	s := newTabSet(t, names...)
	// measure tells the width of the first tab of its own, and whether every tab lies inside what the row shows.
	measure := func() (float64, string) {
		width, err := strconv.ParseFloat(s.eval(`String(document.querySelector('`+tabAt(0, 1)+`').getBoundingClientRect().width)`), 64)
		if err != nil {
			t.Fatal(err)
		}
		return width, s.eval(`(() => { const row = document.querySelector('[data-win="0"] .workspace-tabs').getBoundingClientRect(), w = document.querySelector('[data-win="0"]').getBoundingClientRect();
			return [...document.querySelectorAll('[data-win="0"] .workspace-tab')].map((t, k) => { const r = t.getBoundingClientRect();
				const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
				return r.width > 4 && r.left >= row.left - 1 && r.right <= Math.min(row.right, w.right) + 1 && t.contains(hit) ? '' : k + ' at ' + Math.round(r.left) + '-' + Math.round(r.right) + ' of ' + Math.round(row.left) + '-' + Math.round(row.right); }).filter(Boolean).join(', '); })()`)
	}
	s.lay("*1:-," + names[0] + "," + names[1])
	few, hidden := measure()
	if hidden != "" {
		t.Errorf("with two tabs: %s", hidden)
	}
	s.lay("*1:-," + strings.Join(names, ","))
	many, hidden := measure()
	if hidden != "" {
		t.Fatalf("with %d tabs, none hides beyond the edge: %s; the row is %s px wide for %s px of tabs (overflow %s)", len(names), hidden,
			s.eval(`String(document.querySelector('[data-win="0"] .workspace-tabs [role="tablist"]').clientWidth)`),
			s.eval(`String(document.querySelector('[data-win="0"] .workspace-tabs [role="tablist"]').scrollWidth)`),
			s.eval(`getComputedStyle(document.querySelector('[data-win="0"] .workspace-tabs [role="tablist"]')).overflowX`))
	}
	if many >= few*0.6 {
		t.Errorf("the tabs shrink: %.0f px with two, %.0f px with %d", few, many, len(names))
	}
	s.shot("many-tabs")
	s.clickOn(tabAt(0, len(names))+` > [role="tab"]`, 1)
	s.want("the last tab is chosen by a click", "*"+strconv.Itoa(len(names))+":-,"+strings.Join(names, ","))
}

// TestEachTabKeepsItsScrollPosition: the tabs of one window, two of them with the same document, each stay where they
// were scrolled to, also with a short document chosen in between.
func TestEachTabKeepsItsScrollPosition(t *testing.T) {
	s := newTabSet(t, "Long", "Other", "Short")
	s.write("Long", longList("Long"))
	s.write("Other", longList("Other"))
	s.lay("*1:-,Long,Other,Long,Short")
	const top = `String(Math.round(document.querySelector('[data-sc="0"]').scrollTop))`
	choose := func(k int, title string) {
		t.Helper()
		s.clickOn(tabAt(0, k)+` > [role="tab"]`, 1)
		if !s.waitFor(`at(0) === S.wins[0].tabs[` + strconv.Itoa(k) + `] && document.querySelector('[data-win="0"] .workspace-main > header > h1')?.textContent === ` + strconv.Quote(title)) {
			t.Fatalf("tab %d did not show %s", k, title)
		}
		if title != "Short" && !s.waitFor(`document.querySelectorAll('[data-win="0"] article.typeset li').length >= 150`) {
			t.Fatalf("%s did not load", title)
		}
	}
	// wheel turns the mouse wheel over the window and waits until the scrolling has come to rest.
	wheel := func(dy int) string {
		t.Helper()
		r := s.rect(`[data-sc="0"]`)
		s.call("Input.dispatchMouseEvent", map[string]any{"type": "mouseWheel", "x": r.X, "y": r.Y, "deltaX": 0, "deltaY": dy}, nil)
		if !s.waitFor(`(() => { const s = document.querySelector('[data-sc="0"]'), now = s.scrollTop, n = performance.now();
			if (window.rest?.top !== now) window.rest = {top: now, since: n};
			return now > 0 && n - window.rest.since > 300 && at(0).top === now; })()`) {
			t.Fatalf("the window did not scroll: %s", s.eval(top))
		}
		return s.eval(top)
	}
	choose(1, "Long")
	first := wheel(300)
	choose(2, "Other")
	second := wheel(700)
	choose(3, "Long")
	if got := s.eval(top); got != "0" {
		t.Errorf("the second tab of Long starts at its own top: %s", got)
	}
	third := wheel(1100)
	if first == second || second == third || first == third {
		t.Fatalf("the three positions are to differ: %s, %s, %s", first, second, third)
	}
	choose(4, "Short")
	for _, c := range []struct {
		k           int
		title, want string
	}{{1, "Long", first}, {2, "Other", second}, {3, "Long", third}, {1, "Long", first}, {3, "Long", third}} {
		choose(c.k, c.title)
		if got := s.eval(top); got != c.want {
			t.Errorf("tab %d (%s) keeps its scroll position: %s, want %s", c.k, c.title, got, c.want)
		}
	}
}

// TestFindOnAPageOfTheApp: the magnifier of a real page, read: the hits are counted and marked, one of them current,
// Enter and the buttons move on and back, and closing takes the marks away.
func TestFindOnAPageOfTheApp(t *testing.T) {
	s := newTabSet(t, "Rooms")
	s.write("Rooms", "The core switch stands here.", "A second core device.", "The Core room is locked.")
	s.open(s.base + "/o/" + s.ids["Rooms"])
	s.ready("Rooms")
	if got := s.eval(`String(!!document.querySelector('.cm-editor'))`); got != "false" {
		t.Fatalf("the page is read, not edited: %s", got)
	}
	const found = `[document.querySelector('[data-findc="0"]')?.textContent, [...document.querySelectorAll('[data-win="0"] article.typeset mark')].map(m => m.textContent + (m.getAttribute('aria-current') === 'true' ? '*' : '')).join(',')].join(' | ')`
	shows := func(what, want string) {
		t.Helper()
		if !s.waitFor(found + ` === ` + strconv.Quote(want)) {
			t.Fatalf("%s: %q, want %q", what, s.eval(found), want)
		}
	}
	find := `[data-win="0"] [role=toolbar] [data-act="find"]`
	s.clickOn(find, 1)
	if !s.waitFor(`document.activeElement?.matches('[data-findq="0"]')`) {
		t.Fatalf("the magnifier puts the cursor into its field: %s", s.eval(`document.activeElement?.outerHTML.slice(0, 120)`))
	}
	s.typeKeys("core")
	shows("the word typed", "1 of 3 | core*,core,Core")
	s.typeKeys("\n")
	shows("Enter", "2 of 3 | core,core*,Core")
	s.clickOn(`[data-win="0"] [data-act="findnav"][data-id="1"]`, 1)
	shows("next", "3 of 3 | core,core,Core*")
	s.clickOn(`[data-win="0"] [data-act="findnav"][data-id="1"]`, 1)
	shows("next after the last", "1 of 3 | core*,core,Core")
	s.clickOn(`[data-win="0"] [data-act="findnav"][data-id="-1"]`, 1)
	shows("previous before the first", "3 of 3 | core,core,Core*")
	s.clickOn(`[data-win="0"] [data-findq="0"]`, 1)
	s.press("End", "End", 35, 0)
	s.typeKeys("x")
	shows("no such word", s.eval(`TX.page.noHit`)+" | ")
	s.shot("find-in-the-app")
	s.clickOn(find, 1)
	if !s.waitFor(`!document.querySelector('[data-findq]') && !document.querySelector('[data-win="0"] article.typeset mark')`) {
		t.Errorf("closing Find takes field and marks away: %q", s.eval(found))
	}
}
