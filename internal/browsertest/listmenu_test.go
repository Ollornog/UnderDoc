//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strconv"
	"testing"
)

// menuKeyOn opens the menu of an entry as the menu key of a keyboard does: the focus on the entry, which gets the
// contextmenu event (see contextKey).
func (s *tabSet) menuKeyOn(selector string) {
	s.t.Helper()
	s.exists(selector)
	s.eval(`(() => { const t = document.querySelector(` + strconv.Quote(selector) + `); t.focus(); t.dispatchEvent(new MouseEvent('contextmenu', {bubbles: true, cancelable: true})); })()`)
}

// walkMenu checks the keys of an open menu (the first entry has the focus, the arrows, Home and End walk, Escape gives
// the focus back to what opened it).
func (s *tabSet) walkMenu(name, menu, opener string) {
	s.t.Helper()
	s.entries(menu)
	all := `[...document.querySelector(` + strconv.Quote(menu) + `).querySelectorAll('[role^="menuitem"]')].filter(n => !n.disabled)`
	at := func(what, k string) {
		s.t.Helper()
		if !s.waitFor(`document.activeElement === ` + all + `.at(` + k + `)`) {
			s.t.Errorf("%s, %s: the focus is on %s", name, what, s.eval(`document.activeElement?.outerHTML.slice(0, 120)`))
		}
	}
	at("opened", "0")
	s.press("ArrowDown", "ArrowDown", 40, 0)
	at("arrow down", "1")
	s.press("Home", "Home", 36, 0)
	at("Home", "0")
	s.press("End", "End", 35, 0)
	at("End", "-1")
	s.press("ArrowDown", "ArrowDown", 40, 0)
	at("arrow down from the last", "0")
	s.press("Escape", "Escape", 27, 0)
	s.focused(name+" closed", opener)
}

// TestTheMenusOfTheListsByTheKeyboard: the menu of an entry of nav1, nav2 and nav3 takes the focus when the menu key
// opened it, and Escape gives it back (B-69). By the right button the focus stays out.
func TestTheMenusOfTheListsByTheKeyboard(t *testing.T) {
	s := newTabSet(t, "G", "A")
	s.lay("*0:G")
	coll := `[aria-label=Nav2] #clist [data-act="coll"][data-ctx="coll"][data-pinned], [aria-label=Nav2] #clist [data-act="coll"][aria-current]`
	row := `[aria-label=Nav3] [data-row="` + s.ids["A"] + `"] [data-act="open"]`
	view := `[aria-label=Nav1] [data-act="view"][data-id="workspace"]`
	for _, c := range []struct{ name, opener string }{{"a collection", coll}, {"a row", row}, {"a view", view}} {
		s.menuKeyOn(c.opener)
		s.walkMenu(c.name, `.context-menu [data-cm-panel]`, c.opener)
		if !s.waitFor(`!document.querySelector('.context-menu')`) {
			t.Errorf("%s: Escape leaves the menu open", c.name)
		}
	}
	s.rightClickOn(row)
	s.entries(`.context-menu`)
	if got := s.eval(`String(!!document.activeElement?.closest('[role="menu"]'))`); got != "false" {
		t.Error("a right click moves the focus into the menu")
	}
}

// TestTheJumpMenuOfTheSectionsByTheKeyboard: the menu of the sections of a document takes the focus too (B-69).
func TestTheJumpMenuOfTheSectionsByTheKeyboard(t *testing.T) {
	s := folderTabSet(t)
	s.lay("*0:Network plan")
	fly := `[data-win="0"] [data-act="fly"]`
	s.exists(fly)
	s.eval(`document.querySelector(` + strconv.Quote(fly) + `).focus()`)
	s.enter()
	s.walkMenu("the sections", `[data-win="0"] [data-act="fly"] + [data-popover]`, fly)
}
