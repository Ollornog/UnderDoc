//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strconv"
	"testing"
)

// wantViewed waits until the server keeps exactly these names, newest first.
func (b *browser) wantViewed(what, names string) {
	b.t.Helper()
	if !b.waitFor(`(fetch('/api/recent').then(r => r.json()).then(a => { window.seen = a.entries.map(f => f.title).join(', '); }), window.seen === ` + strconv.Quote(names) + `)`) {
		b.t.Fatalf("%s: the server keeps %q, want %q", what, b.eval(`window.seen`), names)
	}
}

func (b *browser) clearViewed() {
	b.t.Helper()
	b.eval(`window.cleared = false; fetch('/api/recent', {method: 'DELETE'}).then(() => { window.cleared = true; }); 1`)
	if !b.waitFor(`window.cleared === true`) {
		b.t.Fatal("the list was not cleared")
	}
	b.wantViewed("cleared", "")
}

// TestRecentlyViewed (T-220): what the person opens is kept, newest first; a reload, the panel and a move of a tab keep
// nothing; the view of nav1 lists it; the profile clears it and switches it off.
func TestRecentlyViewed(t *testing.T) {
	s := newTabSet(t, "G", "A", "B", "C")
	b := s.browser
	open := func(name string) {
		t.Helper()
		b.clickOn(rowNamed(b, name), 1)
		b.ready(name)
	}
	// The instance of the tests has the default, optin: the person switches the list on first.
	b.eval(`window.on = false; fetch('/api/recent', {method: 'PUT', headers: {'Content-Type': 'application/json'}, body: '{"off":false}'}).then(r => { window.on = r.ok; }); 1`)
	if !b.waitFor(`window.on === true`) {
		t.Fatal("the list was not switched on")
	}
	s.lay("*0:G")
	b.wantViewed("a visit of the address", "G")

	b.clearViewed()
	b.call("Page.reload", nil, nil)
	b.collect()
	b.ready("G")
	open("A")
	b.wantViewed("after a reload, only what was opened", "A")

	b.clearViewed()
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	b.clickOn(`[data-win="0"] [data-act="rights"]`, 1)
	b.clickOn(`#udrights [data-ract="close"]`, 1)
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	open("B")
	b.wantViewed("after the panel", "B")

	// Settings of a menu is a panel too, of a page and of a collection.
	b.clearViewed()
	b.rightClickOn(rowNamed(b, "C"))
	b.clickOn(`.context-menu [data-act="opengear"]`, 1)
	b.ready("C")
	b.rightClickOn(`[aria-label=Nav2] #clist [data-act="coll"][aria-current]`)
	b.clickOn(`.context-menu [data-act="cgear"]`, 1)
	b.ready("Desk")
	open("B")
	b.wantViewed("after the settings of the menus", "B")

	s.lay("*1:G,A | 1:-,C")
	b.wantViewed("the visit of the layout", "A, B")
	b.clearViewed()
	s.contextKey(0, 1)
	b.clickOn(`[data-act="move"]`, 1)
	if !b.waitFor(`S.wins[1].tabs.length === 3`) {
		t.Fatal("the tab did not move")
	}
	// Two windows now: the row opens in the second, so the server's list says it came. Then turning to a tab counts.
	b.clickOn(rowNamed(b, "B"), 1)
	b.wantViewed("after the move", "B")
	b.clickOn(tabAt(1, 2)+` > [role="tab"]`, 1)
	b.wantViewed("turned to a tab", "A, B")
	b.clearViewed()
	b.clickOn(rowNamed(b, "B"), 1)
	b.wantViewed("one again", "B")

	b.open(s.base + "/o/" + s.ids["G"])
	b.ready("G")
	b.wantViewed("a visit again", "G, B")

	list := `[...document.querySelectorAll('[aria-label=Nav3] [data-act="recentopen"]')].map(n => n.textContent.trim()).join(', ')`
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="recent"]`, 1)
	if !b.waitFor(list + ` === 'G, B'`) {
		t.Fatalf("the view lists %q", b.eval(list))
	}
	b.clickOn(`[aria-label=Nav3] [data-act="recentopen"][data-id="`+s.ids["B"]+`"]`, 1)
	b.ready("B")
	if !b.waitFor(list + ` === 'B, G'`) {
		t.Fatalf("the view after opening from it %q", b.eval(list))
	}
	// By the keyboard.
	b.eval(`document.querySelector('[aria-label=Nav3] [data-act="recentopen"][data-id="` + s.ids["G"] + `"]').focus()`)
	b.enter()
	b.ready("G")
	b.wantViewed("by keyboard", "G, B")

	b.clickOn(`[aria-label=Nav3] [data-act="recentclear"]`, 1)
	b.wantViewed("the button of the view", "")
	if !b.waitFor(`/Nothing here yet/.test(document.querySelector('[aria-label=Nav3]').textContent)`) {
		t.Errorf("the empty view says %q", b.eval(`document.querySelector('[aria-label=Nav3]').textContent`))
	}

	// The switch of the profile.
	sw := `[data-viewed-switch]`
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="profile"]`, 1)
	b.clickOn(sw, 1)
	off := `(fetch('/api/recent').then(r => r.json()).then(a => { window.off = String(a.off); }), window.off === `
	if !b.waitFor(off+`'true')`) || !b.waitFor(`!document.querySelector('`+sw+`').checked`) {
		t.Fatal("not switched off")
	}
	b.open(s.base + "/o/" + s.ids["A"])
	b.ready("A")
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="recent"]`, 1)
	if !b.waitFor(`/Switched off/.test(document.querySelector('[aria-label=Nav3]').textContent)`) {
		t.Fatalf("the view while off says %q", b.eval(`document.querySelector('[aria-label=Nav3]').textContent`))
	}
	b.wantViewed("while off", "")
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="profile"]`, 1)
	b.clickOn(sw, 1)
	if !b.waitFor(off + `'false')`) {
		t.Fatal("not switched on again")
	}
}
