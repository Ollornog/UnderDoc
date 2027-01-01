//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// drawnTabs tells the tab rows as the screen shows them: per window the names on its tabs, with the selected one marked.
const drawnTabs = `[...document.querySelectorAll('section.workspace-window')].map(s => [...s.querySelectorAll('.workspace-tab [role="tab"]')].map(t => (t.getAttribute('aria-selected') === 'true' ? '>' : '') + t.textContent.trim()).join(',')).join(' | ')`

// tabSet is a workspace with a database and pages of one collection, to set up window layouts by their address (T-215).
type tabSet struct {
	*browser
	base string
	ids  map[string]string
}

// newTabSet makes a collection with the pages named and opens the first of them.
func newTabSet(t *testing.T, names ...string) *tabSet {
	t.Helper()
	b, base := setupWithDatabase(t)
	b.call("Emulation.setDeviceMetricsOverride", map[string]any{"width": 1600, "height": 900, "deviceScaleFactor": 1, "mobile": false}, nil)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const c = await post('/api/collections', {title: 'Desk'});
		const ids = [];
		for (const title of '` + strings.Join(names, " ") + `'.split(' ')) ids.push((await post('/api/pages', {title, parent: c.id})).id);
		window.made = ids.join(' ');
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the pages for the test were not made")
	}
	s := &tabSet{browser: b, base: base, ids: map[string]string{}}
	for k, id := range strings.Fields(b.eval(`window.made`)) {
		s.ids[names[k]] = id
	}
	b.open(base + "/o/" + s.ids[names[0]])
	b.ready(names[0])
	return s
}

// lay opens a layout as a sent link does: windows as windowsOf tells them ("1:G,A | *0:-,B"), the star on the active one.
func (s *tabSet) lay(layout string) {
	s.t.Helper()
	var wins []string
	focus, path := 0, ""
	for i, w := range strings.Split(layout, " | ") {
		starred := strings.HasPrefix(w, "*")
		active, names, _ := strings.Cut(strings.TrimPrefix(w, "*"), ":")
		var ids []string
		for _, n := range strings.Split(names, ",") {
			ids = append(ids, s.ids[n]) // "-" has no ID: the empty general tab
		}
		wins = append(wins, active+":"+strings.Join(ids, ","))
		if starred {
			k, err := strconv.Atoi(active)
			if err != nil {
				s.t.Fatal(err)
			}
			focus, path = i, ids[k]
		}
	}
	address := s.base + "/o/" + path + "?w=" + strings.Join(wins, ";")
	if focus > 0 {
		address += "&f=" + strconv.Itoa(focus)
	}
	s.open(address)
	s.want("the layout of the address", layout)
	// The rows of the collection stand in the list, and every window has drawn its document.
	if !s.waitFor(`!!document.querySelector('[aria-label=Nav3] [data-row]') && ![...document.querySelectorAll('article.typeset')].some(a => /^Loading/.test(a.textContent.trim()))`) {
		s.t.Fatalf("the workspace did not finish drawing %q", layout)
	}
}

// want waits for the windows to be as told, and for the screen to show the same tabs.
func (s *tabSet) want(what, layout string) {
	s.t.Helper()
	if !s.waitFor(windowsOf + ` === ` + strconv.Quote(layout)) {
		s.t.Fatalf("%s: %s, want %s", what, s.eval(windowsOf), layout)
	}
	var rows []string
	wins := strings.Split(layout, " | ")
	for _, w := range wins {
		active, names, _ := strings.Cut(strings.TrimPrefix(w, "*"), ":")
		var tabs []string
		for k, n := range strings.Split(names, ",") {
			if n == "-" {
				continue
			}
			if strconv.Itoa(k) == active {
				n = ">" + n
			}
			tabs = append(tabs, n)
		}
		rows = append(rows, strings.Join(tabs, ","))
	}
	// A single window with nothing but its general tab draws no tab row (ADR-16).
	if len(wins) == 1 && !strings.Contains(wins[0], ",") {
		rows = []string{""}
	}
	if !s.waitFor(drawnTabs + ` === ` + strconv.Quote(strings.Join(rows, " | "))) {
		s.t.Errorf("%s: the screen shows %q, want %q", what, s.eval(drawnTabs), strings.Join(rows, " | "))
	}
}

// tabAt is the tab k of the window w.
func tabAt(w, k int) string { return fmt.Sprintf(`.workspace-tab[data-dw="%d"][data-dt="%d"]`, w, k) }

// entries are the labels of the menu that matches a selector, in their order.
func (s *tabSet) entries(menu string) string {
	s.t.Helper()
	if !s.waitFor(`!!document.querySelector(` + strconv.Quote(menu+` [role^="menuitem"]`) + `)`) {
		s.t.Fatalf("the menu %s did not open", menu)
	}
	return s.eval(`[...document.querySelectorAll(` + strconv.Quote(menu+` [role^="menuitem"]`) + `)].map(n => n.textContent.trim()).join('; ')`)
}

// tabTo presses Tab until the focus is on what matches the selector.
func (s *tabSet) tabTo(selector string) {
	s.t.Helper()
	for range 400 {
		if s.eval(`String(!!document.activeElement?.matches(`+strconv.Quote(selector)+`))`) == "true" {
			return
		}
		s.press("Tab", "Tab", 9, 0)
	}
	s.t.Fatalf("Tab does not reach %s", selector)
}

// contextKey opens the menu of a tab as the menu key of a keyboard does: the focus on the tab, which gets the contextmenu
// event. Headless Chrome makes no such event of a key sent to it (neither the menu key nor Shift and F10), so the event
// is sent here, without a pointer position.
func (s *tabSet) contextKey(w, k int) {
	s.t.Helper()
	tab := tabAt(w, k) + ` > [role="tab"]`
	s.exists(tab)
	s.eval(`(() => { const t = document.querySelector(` + strconv.Quote(tab) + `); t.focus(); t.dispatchEvent(new MouseEvent('contextmenu', {bubbles: true, cancelable: true})); })()`)
}

const tabMenu = `[data-menu="tab"]`

// TestEveryEntryOfTheTabMenu chooses each entry of the menu of a tab, by right click and by the keyboard (T-215, M-15).
// Where the tab chosen is not the selected one, the entry has to act on the one chosen.
func TestEveryEntryOfTheTabMenu(t *testing.T) {
	s := newTabSet(t, "G", "A", "B", "C", "D")
	const five = "*4:G,A,B,C,D"
	for _, c := range []struct {
		name, from string
		win, tab   int
		act        string // the entry, and for two of a kind the side it leads to
		want       string
	}{
		{"close", five, 0, 2, `[data-act="close"]`, "*3:G,A,C,D"},
		{"clear the general tab", five, 0, 0, `[data-act="close"]`, "*4:-,A,B,C,D"},
		{"close others", five, 0, 2, `[data-act="closeothers"]`, "*1:-,B"},
		{"close others of the general tab", five, 0, 0, `[data-act="closeothers"]`, "*0:G"},
		{"close to the right", five, 0, 2, `[data-act="closeright"]`, "*2:G,A,B"},
		{"close to the left", five, 0, 2, `[data-act="closeleft"]`, "*3:-,B,C,D"},
		{"close all", five, 0, 2, `[data-act="closeall"]`, "*0:-"},
		{"keep the general tab", five, 0, 0, `[data-act="keep"]`, "*5:-,A,B,C,D,G"},
		{"duplicate", five, 0, 2, `[data-act="dup"]`, "*3:G,A,B,B,C,D"},
		{"new column on the left", five, 0, 2, `[data-act="newwin"][data-id="0"]`, "*1:-,B | 3:G,A,C,D"},
		{"new column on the right", five, 0, 2, `[data-act="newwin"][data-id="1"]`, "3:G,A,C,D | *1:-,B"},
		{"move to the window on the right", "*1:G,A,B | 1:-,C", 0, 2, `[data-act="move"]`, "1:G,A | *2:-,C,B"},
		{"move to the window on the left", "1:G,A | *1:-,C", 1, 1, `[data-act="move"]`, "*2:G,A,C"},
		{"close others in one of two windows", "*1:G,A,B | 2:-,C,D", 1, 1, `[data-act="closeothers"]`, "1:G,A,B | *1:-,C"},
		{"close to the right in one of two windows", "*1:G,A,B | 1:-,C,D", 1, 1, `[data-act="closeright"]`, "1:G,A,B | *1:-,C"},
		{"close to the left in one of two windows", "1:G,A,B | *1:-,C,D", 0, 2, `[data-act="closeleft"]`, "*1:-,B | 1:-,C,D"},
		{"close all in one of two windows", "*1:G,A,B | 1:-,C,D", 1, 2, `[data-act="closeall"]`, "*1:G,A,B"},
		{"close window", "*1:G,A,B | 1:-,C,D", 1, 1, `[data-act="closewin"]`, "*1:G,A,B"},
		{"close the other window", "1:G,A,B | *1:-,C,D", 0, 1, `[data-act="closewin"]`, "*1:-,C,D"},
	} {
		for _, hand := range []string{"mouse", "keyboard"} {
			t.Run(c.name+" by "+hand, func(t *testing.T) {
				outer := s.t
				s.t = t
				defer func() { s.t = outer }()
				s.lay(c.from)
				entry := tabMenu + " " + c.act
				if hand == "mouse" {
					s.rightClickOn(tabAt(c.win, c.tab))
					s.clickOn(entry, 1)
				} else {
					s.contextKey(c.win, c.tab)
					if !s.exists(entry) {
						t.Fatalf("the menu key does not open the menu of the tab")
					}
					s.tabTo(entry)
					s.enter()
				}
				s.want(c.name, c.want)
				if !s.waitFor(`!document.querySelector('` + tabMenu + `')`) {
					t.Error("the menu stays open after its entry was chosen")
				}
			})
		}
	}
}

// TestTheTabMenuOffersWhatFits: which entries the menu holds for a tab, the same from the dots as from a right click,
// and Escape closes it (T-215).
func TestTheTabMenuOffersWhatFits(t *testing.T) {
	s := newTabSet(t, "G", "A", "B")
	open := func(layout string, w, k int) string {
		s.lay(layout)
		s.rightClickOn(tabAt(w, k))
		return s.entries(tabMenu)
	}
	for _, c := range []struct {
		what, layout string
		win, tab     int
		want         string
	}{
		{"the general tab, first of three", "*2:G,A,B", 0, 0, "Clear; Close others; Close to the right; Close all; Keep as a tab of its own; Copy path; Move to new column, left; Move to new column, right"},
		{"a tab in the middle", "*2:G,A,B", 0, 1, "Close; Close others; Close to the right; Close to the left; Close all; Duplicate; Copy path; Move to new column, left; Move to new column, right"},
		{"the last tab", "*2:G,A,B", 0, 2, "Close; Close others; Close to the left; Close all; Duplicate; Copy path; Move to new column, left; Move to new column, right"},
		{"a tab of the left of two windows", "*1:G,A | 1:-,B", 0, 1, "Close; Close others; Close to the left; Close all; Duplicate; Copy path; Move to new column, left; Move to new column, right; Move to the window on the right; Close window"},
		{"a tab of the right of two windows", "1:G,A | *1:-,B", 1, 1, "Close; Close others; Close to the left; Close all; Duplicate; Copy path; Move to new column, left; Move to new column, right; Move to the window on the left; Close window"},
		{"a tab of one of four windows", "*1:-,A | 1:-,B | 1:-,A | 1:-,B", 0, 1, "Close; Close others; Close to the left; Close all; Duplicate; Copy path; Move to the window on the right; Close window"},
	} {
		if got := open(c.layout, c.win, c.tab); got != c.want {
			t.Errorf("%s: %s\nwant %s", c.what, got, c.want)
		}
	}

	// Escape closes the menu, and nothing happens to the tabs.
	open("*2:G,A,B", 0, 1)
	s.press("Escape", "Escape", 27, 0)
	if !s.waitFor(`!document.querySelector('` + tabMenu + `')`) {
		t.Error("Escape does not close the menu of a tab")
	}
	s.want("after Escape", "*2:G,A,B")

	// The dots offer for the selected tab what a right click on it offers, and their entries act.
	for _, layout := range []string{"*1:G,A,B", "*1:G,A,B | 1:-,B"} {
		right := open(layout, 0, 1)
		s.press("Escape", "Escape", 27, 0)
		s.clickOn(`[data-win="0"] [data-act="menu"]`, 1)
		const dots = `[data-win="0"] .dropdown-menu [role="menu"]`
		if got := s.entries(dots); got != right {
			t.Errorf("the dots in %s: %s\nwant %s", layout, got, right)
		}
	}
	s.clickOn(`[data-win="0"] .dropdown-menu [data-act="closeothers"]`, 1)
	s.want("close others from the dots", "*1:-,A | 1:-,B")

	// The dots by the keyboard: Enter opens them, and Tab reaches an entry that Enter chooses.
	s.lay("*1:G,A,B")
	s.eval(`document.querySelector('[data-win="0"] [data-act="menu"]').focus()`)
	s.enter()
	s.tabTo(`[data-win="0"] .dropdown-menu [data-act="closeright"]`)
	s.enter()
	s.want("close to the right from the dots by keyboard", "*1:G,A")
}

// folderTabSet is a workspace over the folder source, whose pages have a path.
func folderTabSet(t *testing.T) *tabSet {
	t.Helper()
	b, base := setup(t)
	b.call("Emulation.setDeviceMetricsOverride", map[string]any{"width": 1600, "height": 900, "deviceScaleFactor": 1, "mobile": false}, nil)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	return &tabSet{browser: b, base: base, ids: map[string]string{"Start page": "start", "Network plan": "plan"}}
}

// TestCopyPathNamesTheTabChosen: Copy path speaks of the document of the tab chosen, not of the selected one, and leaves
// the tabs as they are.
func TestCopyPathNamesTheTabChosen(t *testing.T) {
	s := folderTabSet(t)
	const layout = "*0:Start page,Network plan"
	for _, hand := range []string{"mouse", "keyboard"} {
		s.lay(layout)
		path := s.eval(`D[S.wins[0].tabs[1].d].path`)
		if path == "" || path == s.eval(`D[S.wins[0].tabs[0].d].path`) {
			t.Fatalf("the two tabs have no paths of their own: %q", path)
		}
		entry := tabMenu + ` [data-act="copypath"]`
		if hand == "mouse" {
			s.rightClickOn(tabAt(0, 1))
			s.clickOn(entry, 1)
		} else {
			s.contextKey(0, 1)
			s.tabTo(entry)
			s.enter()
		}
		if !s.waitFor(`!!document.querySelector('.toaster h2')?.textContent.includes(` + strconv.Quote(path) + `)`) {
			t.Errorf("by %s: the message names %q: %s", hand, path, s.eval(`document.querySelector('.toaster h2')?.textContent`))
		}
		s.want("copy path by "+hand, layout)
		s.waitFor(`!document.querySelector('.toaster')`)
	}
}

// recordClipboard keeps what the page writes to the clipboard, in window.copied.
func (s *tabSet) recordClipboard() {
	s.t.Helper()
	s.eval(`window.copied = []; navigator.clipboard.writeText = t => { window.copied.push(t); return Promise.resolve(); };`)
}

// TestCopyPathOfATabNotShownYet: after a reload or a sent link the tabs behind are not loaded yet (B-57), and Copy
// path names their place all the same, without fetching the page, which the log of access would take as an opening.
func TestCopyPathOfATabNotShownYet(t *testing.T) {
	s := newTabSet(t, "G", "A", "B")
	s.lay("*2:G,A,B")
	s.recordClipboard()
	s.rightClickOn(tabAt(0, 1))
	s.clickOn(tabMenu+` [data-act="copypath"]`, 1)
	if !s.waitFor(`window.copied.join('|') === 'Desk › A'`) {
		t.Errorf("the clipboard got %q", s.eval(`window.copied.join('|')`))
	}
	if !s.waitFor(`document.querySelector('.toaster h2')?.textContent === 'Path copied: Desk › A'`) {
		t.Errorf("the message: %s", s.eval(`document.querySelector('.toaster h2')?.textContent`))
	}
	if got := s.eval(`String(!!D[S.wins[0].tabs[1].d].loaded || performance.getEntriesByType('resource').some(e => e.name.includes('/api/doc/' + D[S.wins[0].tabs[1].d].sid)))`); got != "false" {
		t.Error("the page of the tab was fetched")
	}
	// Loaded, the page names the same place.
	s.clickOn(tabAt(0, 1)+` > [role="tab"]`, 1)
	if !s.waitFor(`!!D[S.wins[0].tabs[1].d].loaded`) {
		t.Fatal("the tab chosen was not loaded")
	}
	s.recordClipboard()
	s.rightClickOn(tabAt(0, 1))
	s.clickOn(tabMenu+` [data-act="copypath"]`, 1)
	if !s.waitFor(`window.copied.join('|') === 'Desk › A'`) {
		t.Errorf("of the loaded page the clipboard got %q", s.eval(`window.copied.join('|')`))
	}
}

// TestCopyPathPutsThePathOnTheClipboard: the entry says "Path copied", so the path is on the clipboard.
func TestCopyPathPutsThePathOnTheClipboard(t *testing.T) {
	s := folderTabSet(t)
	s.lay("*0:Start page,Network plan")
	s.recordClipboard()
	path := s.eval(`D[S.wins[0].tabs[1].d].path`)
	s.rightClickOn(tabAt(0, 1))
	s.clickOn(tabMenu+` [data-act="copypath"]`, 1)
	if !s.waitFor(`window.copied.join('|') === ` + strconv.Quote(path)) {
		t.Errorf("the clipboard got %q, want %q", s.eval(`window.copied.join('|')`), path)
	}
}

// TestEscapeClosesTheMenusOfTheWorkspace: every menu and popover the workspace draws itself closes on Escape.
func TestEscapeClosesTheMenusOfTheWorkspace(t *testing.T) {
	s := folderTabSet(t)
	const two = "*1:Start page,Network plan"
	click := func(selector string) func() { return func() { s.clickOn(selector, 1) } }
	for _, c := range []struct {
		name, layout string
		open         func()
		shown        string // matches while the menu is open
	}{
		{"the dots", two, click(`[data-win="0"] [data-act="menu"]`), `[data-win="0"] [data-act="menu"] + [data-popover]`},
		{"the sections of a document", two, click(`[data-win="0"] [data-act="fly"]`), `[data-act="fly"][aria-expanded="true"]`},
		{"the menu of a tab", two, func() { s.rightClickOn(tabAt(0, 1)) }, tabMenu},
		{"all tabs", two, click(`[data-win="0"] [data-act="tablist"]`), `[data-menu="tabs"]`},
		{"a row of the list", two, func() { s.rightClickOn(`[aria-label=Nav3] [data-row]`) }, `.context-menu`},
		{"New", two, click(`[data-act="newmenu"]`), `[data-menu="quick"]`},
		{"the window button", "*0:Network plan", click(`.workspace-top [data-act="winmenu"]`), `.context-menu`},
		{"the history", two, func() {
			s.eval(`(() => { openDoc(Object.keys(D).find(k => D[k].real && D[k].t === 'page' && !['Start page', 'Network plan'].includes(D[k].n))); render(); return 1; })()`) // something opened before
			s.clickOn(`[data-win="0"] [data-act="hist"]`, 1)
		}, `[data-menu="hist"]`},
		{"the search palette", two, func() { s.press("k", "KeyK", 75, 2) }, `.udpal`},
	} {
		s.lay(c.layout)
		c.open()
		query := `!!document.querySelector(` + strconv.Quote(c.shown) + `)`
		if !s.waitFor(query) {
			t.Fatalf("%s does not open", c.name)
		}
		s.press("Escape", "Escape", 27, 0)
		if !s.waitFor(`!` + query[2:]) {
			t.Errorf("Escape leaves %s open", c.name)
		}
	}
}

// focused waits for the focus to be on what matches the selector.
func (s *tabSet) focused(what, selector string) {
	s.t.Helper()
	if !s.waitFor(`!!document.activeElement?.matches(` + strconv.Quote(selector) + `)`) {
		s.t.Errorf("%s: the focus is on %s", what, s.eval(`document.activeElement?.outerHTML.slice(0, 120)`))
	}
}

// TestEscapeClosesTheMenusOfACollection: New in a collection and the places of Copy to close on Escape too.
func TestEscapeClosesTheMenusOfACollection(t *testing.T) {
	s := newTabSet(t, "G", "A")
	s.lay("*0:G")
	closes := func(name, shown string) {
		t.Helper()
		if !s.waitFor(`!!document.querySelector(` + strconv.Quote(shown) + `)`) {
			t.Fatalf("%s does not open", name)
		}
		s.press("Escape", "Escape", 27, 0)
		if !s.waitFor(`!document.querySelector(` + strconv.Quote(shown) + `)`) {
			t.Errorf("Escape leaves %s open", name)
		}
	}
	s.clickOn(`[aria-label=Nav3] [data-act="addmenu"]`, 1)
	closes("New in a collection", `[data-menu="new"]`)
	s.rightClickOn(rowNamed(s.browser, "A"))
	s.clickOn(`[role=menu] [data-act="copyto"]`, 1)
	closes("Copy to", `[data-menu="copyto"]`)
}

// TestAMenuOpenedByTheKeyboardTakesTheFocus: its first entry has the focus, the arrows walk through the entries, and
// Escape gives the focus back to what opened it. Opened by the mouse, a menu takes no focus.
func TestAMenuOpenedByTheKeyboardTakesTheFocus(t *testing.T) {
	s := newTabSet(t, "G", "A")
	key := func(selector string) func() {
		return func() {
			s.exists(selector)
			s.eval(`document.querySelector(` + strconv.Quote(selector) + `).focus()`)
			s.enter()
		}
	}
	for _, c := range []struct {
		name, layout, opener, menu string
		open                       func()
	}{
		{"the menu of a tab", "*1:G,A", tabAt(0, 1) + ` > [role="tab"]`, tabMenu, func() { s.contextKey(0, 1) }},
		{"the dots", "*1:G,A", `[data-win="0"] [data-act="menu"]`, `[data-win="0"] .dropdown-menu`, key(`[data-win="0"] [data-act="menu"]`)},
		{"all tabs", "*1:G,A", `[data-win="0"] [data-act="tablist"]`, `[data-menu="tabs"]`, key(`[data-win="0"] [data-act="tablist"]`)},
		{"the window button", "*0:G", `.workspace-top [data-act="winmenu"]`, `.context-menu`, key(`.workspace-top [data-act="winmenu"]`)},
	} {
		s.lay(c.layout)
		c.open()
		s.entries(c.menu)
		all := `[...document.querySelector(` + strconv.Quote(c.menu) + `).querySelectorAll('[role^="menuitem"]')]`
		at := func(what, k string) {
			t.Helper()
			if !s.waitFor(`document.activeElement === ` + all + `.at(` + k + `)`) {
				t.Errorf("%s, %s: the focus is on %s", c.name, what, s.eval(`document.activeElement?.outerHTML.slice(0, 120)`))
			}
		}
		at("opened", "0")
		s.press("ArrowDown", "ArrowDown", 40, 0)
		at("arrow down", "1")
		s.press("ArrowUp", "ArrowUp", 38, 0)
		s.press("ArrowUp", "ArrowUp", 38, 0)
		at("arrow up from the first", "-1")
		s.press("Home", "Home", 36, 0)
		at("Home", "0")
		s.press("Escape", "Escape", 27, 0)
		s.focused(c.name+" closed", c.opener)
	}

	// A redraw of the page, as one of a message going, keeps the entry.
	s.lay("*1:G,A")
	s.contextKey(0, 1)
	s.entries(tabMenu)
	s.press("ArrowDown", "ArrowDown", 40, 0)
	s.eval(`render()`)
	s.focused("after a redraw", tabMenu+` [role="menuitem"]:nth-of-type(2)`)
	s.press("Escape", "Escape", 27, 0)

	// By the mouse the focus stays out of the menu.
	s.rightClickOn(tabAt(0, 1))
	s.entries(tabMenu)
	if got := s.eval(`String(!!document.activeElement?.closest('[role="menu"]'))`); got != "false" {
		t.Error("a right click moves the focus into the menu")
	}
}

// TestTheMenuOfABlockByTheKeyboard: the menu of the handle of a block takes the focus too, while reading and while
// writing, and Escape gives it back to the handle.
func TestTheMenuOfABlockByTheKeyboard(t *testing.T) {
	s := newTabSet(t, "G")
	s.eval(`window.written = null; (async () => { await fetch('/api/pages/` + s.ids["G"] + `/blocks', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({after: '', md: 'A paragraph.'})}); window.written = true; })()`)
	if !s.waitFor(`!!window.written`) {
		t.Fatal("the block was not written")
	}
	s.open(s.base + "/o/" + s.ids["G"])
	s.ready("G")
	const handle = `[data-win="0"] .editor-handle > [data-act="bmenu"]`
	for _, mode := range []string{"reading", "writing"} {
		if mode == "writing" {
			s.clickOn(`[data-win="0"] [data-act="edit"]`, 1)
		}
		s.exists(handle)
		s.settled()
		// The editor notices a moment later that it has lost the focus, and draws its handles again: wait as a hand would.
		s.eval(`window.calm = false; setTimeout(() => { window.calm = true; }, 300)`)
		s.waitFor(`window.calm`)
		s.eval(`document.querySelector('` + handle + `').focus()`)
		s.enter()
		if !s.waitFor(`!!document.querySelector('.editor-handle [role="menu"]')`) {
			t.Fatalf("%s: Enter on the handle opens no menu, the focus is on %s", mode, s.eval(`document.activeElement?.outerHTML.slice(0, 120)`))
		}
		s.focused(mode+": opened", `.editor-handle [role="menuitem"]`)
		if got := s.eval(`String(document.activeElement === document.querySelector('.editor-handle [role="menuitem"]'))`); got != "true" {
			t.Errorf("%s: not the first entry has the focus", mode)
		}
		s.press("ArrowDown", "ArrowDown", 40, 0)
		if !s.waitFor(`document.activeElement === [...document.querySelectorAll('.editor-handle [role="menuitem"]:not([disabled])')][1]`) {
			t.Errorf("%s: arrow down reaches %s", mode, s.eval(`document.activeElement?.outerHTML.slice(0, 120)`))
		}
		s.press("Escape", "Escape", 27, 0)
		if !s.waitFor(`!document.querySelector('.editor-handle [role="menu"]')`) {
			t.Errorf("%s: the menu stays open", mode)
		}
		s.focused(mode+": closed", handle)
	}

	// Opened by the mouse while writing, with the cursor in the text, Escape closes it too.
	s.clickOn(`[data-win="0"] .cm-content .cm-line`, 1)
	s.clickOn(handle, 1)
	if !s.waitFor(`!!document.querySelector('.editor-handle [role="menu"]')`) {
		t.Fatal("the handle does not open its menu by the mouse")
	}
	focus := s.eval(`document.activeElement?.outerHTML.slice(0, 80)`)
	s.press("Escape", "Escape", 27, 0)
	if !s.waitFor(`!document.querySelector('.editor-handle [role="menu"]')`) {
		t.Errorf("by the mouse while writing the menu stays open, the focus on %s", focus)
	}
}

// historyPages are enough pages to fill the history of a general tab beyond its limit.
func historyPages() []string {
	var names []string
	for i := 1; i <= 17; i++ {
		names = append(names, fmt.Sprintf("H%02d", i))
	}
	return append(names, "Own")
}

// visit opens a page from the list, into the general tab of the active window.
func (s *tabSet) visit(name string) {
	s.t.Helper()
	s.pressOn(rowNamed(s.browser, name) + ` > [data-act="open"]`)
	s.ready(name)
}

// older is what the arrow of the general tab lists.
func (s *tabSet) older() string {
	s.t.Helper()
	s.clickOn(`[data-win="0"] [data-act="hist"]`, 1)
	list := s.entries(`[data-menu="hist"]`)
	s.press("Escape", "Escape", 27, 0)
	if !s.waitFor(`!document.querySelector('[data-menu="hist"]')`) {
		s.t.Fatal("Escape does not close the history")
	}
	return list
}

// fill opens H02 to H17 after H01, in the general tab of a window with a second tab.
func (s *tabSet) fill() {
	s.t.Helper()
	s.lay("*0:H01,Own")
	for _, name := range historyPages()[1:17] {
		s.visit(name)
	}
	s.want("seventeen pages in the general tab", "*0:H17,Own")
}

// numbered lists the pages from one number down to another, as a menu shows them.
func numbered(from, to int) string {
	var names []string
	for i := from; i >= to; i-- {
		names = append(names, fmt.Sprintf("H%02d", i))
	}
	return strings.Join(names, "; ")
}

// TestTheHistoryOfTheGeneralTab: the arrow lists what was opened before, newest first, and when the general tab gives up
// its document the one opened before takes its place (T-215, M-15, ADR-16).
func TestTheHistoryOfTheGeneralTab(t *testing.T) {
	s := newTabSet(t, historyPages()...)
	s.fill()
	// The list holds 15, the newest first, without the document shown.
	if list := s.older(); list != numbered(16, 2) {
		t.Errorf("the history lists %d: %s", len(strings.Split(list, "; ")), list)
	}

	// A page opened again moves to the top and stands in the list once only.
	s.visit("H10")
	s.want("an older page opened again", "*0:H10,Own")
	if list, want := s.older(), "H17; H16; H15; H14; H13; H12; H11; H09; H08"; !strings.HasPrefix(list, want) || strings.Contains(list, "H10") {
		t.Errorf("after opening H10 again: %s", list)
	}

	// An entry of the list opens its document, by mouse and by keyboard.
	s.clickOn(`[data-win="0"] [data-act="hist"]`, 1)
	s.clickOn(probe(s.browser, `[data-menu="hist"] [role="menuitem"]`, "H15"), 1)
	s.want("H15 from the list", "*0:H15,Own")
	s.eval(`document.querySelector('[data-win="0"] [data-act="hist"]').focus()`)
	s.enter()
	s.tabTo(`[data-menu="hist"] [role="menuitem"]`)
	s.enter()
	s.want("the first of the list by keyboard", "*0:H10,Own")

	// Clear, and the one before takes its place.
	s.rightClickOn(tabAt(0, 0))
	s.clickOn(tabMenu+` [data-act="close"]`, 1)
	s.want("after Clear", "*0:H15,Own")
	// A middle click closes too.
	s.middleClickOn(tabAt(0, 0))
	s.want("after a middle click", "*0:H17,Own")
	// Kept as a tab of its own, the one before takes its place, and the kept one is not listed.
	s.rightClickOn(tabAt(0, 0))
	s.clickOn(tabMenu+` [data-act="keep"]`, 1)
	s.want("after keeping", "*2:H16,Own,H17")
	if list := s.older(); strings.Contains(list, "H17") || strings.Contains(list, "H16") || strings.Contains(list, "Own") {
		t.Errorf("a document with a tab of its own, or the one shown, is listed: %s", list)
	}
	// Opening what has a tab jumps to it.
	s.visit("Own")
	s.want("a document with a tab", "*1:H16,Own,H17")
}

// TestTheHistoryListsFifteen: "its arrow lists the last 15" (M-15, ADR-16, and the hint of the arrow).
func TestTheHistoryListsFifteen(t *testing.T) {
	s := newTabSet(t, historyPages()...)
	s.fill()
	if list := s.older(); list != numbered(16, 2) {
		t.Errorf("the history lists %d: %s", len(strings.Split(list, "; ")), list)
	}
}

// TestOneWindowAndTheFrameOfTheActiveOne: a single window with its general tab alone has no tab row, and the button
// beside New holds what the tab offers (ADR-16). The frame marks the active window once there are several (T-215).
func TestOneWindowAndTheFrameOfTheActiveOne(t *testing.T) {
	s := newTabSet(t, "G", "A", "B")
	rows := `document.querySelectorAll('.workspace-tabs').length`
	// The frame C22 draws round a window: its width, per window.
	frames := `[...document.querySelectorAll('section.workspace-window')].map(w => getComputedStyle(w, '::after').content === 'none' ? '0px' : getComputedStyle(w, '::after').borderTopWidth).join(' ')`
	check := func(what, wantRows, wantFrames string) {
		t.Helper()
		if !s.waitFor(`String(`+rows+`) === `+strconv.Quote(wantRows)) || !s.waitFor(frames+` === `+strconv.Quote(wantFrames)) {
			t.Errorf("%s: %s tab rows, frames %q; want %s and %q", what, s.eval(`String(`+rows+`)`), s.eval(frames), wantRows, wantFrames)
		}
	}
	const button = `.workspace-top [data-act="winmenu"]`
	const menu = `.context-menu`

	s.lay("*0:G")
	check("one window", "0", "0px")
	s.visit("A")
	check("a second page in the general tab", "0", "0px")
	s.clickOn(button, 1)
	got := s.entries(menu)
	for _, want := range []string{"Clear; Close all; Keep as a tab of its own; Copy path; Move to new column, left; Move to new column, right", "; G"} {
		if !strings.Contains(got, want) {
			t.Errorf("the menu of the window button: %s, want %q", got, want)
		}
	}
	s.clickOn(probe(s.browser, menu+` [data-act="open"]`, "G"), 1)
	s.want("the older page from the window button", "*0:G")

	// By the keyboard: Enter on the button, Tab to the entry.
	s.eval(`document.querySelector('` + button + `').focus()`)
	s.enter()
	s.tabTo(menu + ` [data-act="keep"]`)
	s.enter()
	// The page kept becomes a tab, and the one before it takes the general tab.
	s.want("kept from the window button", "*1:A,G")
	check("one window with two tabs", "1", "0px")
	s.clickOn(tabAt(0, 1)+` [data-act="close"]`, 1)
	s.want("the kept tab closed", "*0:A")
	check("the general tab alone again", "0", "0px")

	s.lay("*1:G,A | 1:-,B")
	check("two windows", "2", "2px 0px")
	s.clickOn(`[data-win="1"] .workspace-main`, 1)
	s.want("the second window chosen", "1:G,A | *1:-,B")
	check("the frame follows", "2", "0px 2px")
	s.rightClickOn(tabAt(1, 1))
	s.clickOn(tabMenu+` [data-act="closewin"]`, 1)
	s.want("one window left", "*1:G,A")
	check("one window left", "1", "0px")
}
