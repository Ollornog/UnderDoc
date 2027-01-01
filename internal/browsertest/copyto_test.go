//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestCopyToAnotherPlace (T-214): the menu of a page, folder or collection has "Copy to…", which offers exactly the
// places the person may write into, never the entry itself or what lies below it. It works by mouse and by keys, and a
// source the person only reads can be copied into a place of theirs.
func TestCopyToAnotherPlace(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/")
	b.ready("")
	team := makeTeam(b)
	b.open(base + "/o/" + team)
	b.ready("Team")
	pageA := strings.TrimPrefix(rowNamed(b, "A"), `[aria-label=Nav3] div[data-row="`)
	pageA = strings.TrimSuffix(pageA, `"]`)
	// Lib is read only for the others, Mine is Anna's alone, Sub lies below A, Drawer is a folder of Team.
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const lib = await post('/api/collections', {title: 'Lib'});
		await fetch('/api/objects/' + lib.id + '/grants', {method: 'PUT', headers: json, body: JSON.stringify({kind: 'tenant', role: 'read'})});
		await post('/api/pages', {title: 'Ref', parent: lib.id});
		await post('/api/collections', {title: 'Mine'});
		await post('/api/pages', {title: 'Sub', parent: '` + pageA + `'});
		await post('/api/folders', {title: 'Drawer', parent: '` + team + `'});
		window.made = lib.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the places of the test")
	}
	lib := b.eval(`window.made`)

	places := `[...document.querySelectorAll('[data-menu="copyto"] [role="menuitem"] span')].map(n => n.textContent)`
	offered := func() []string {
		t.Helper()
		if !b.waitFor(`!!document.querySelector('[data-menu="copyto"]')`) {
			t.Fatal("the places to copy to")
		}
		return strings.Split(b.eval(places+`.join('|')`), "|")
	}
	menuOf := func(row string) {
		t.Helper()
		b.rightClickOn(row)
		if !b.waitFor(`!!document.querySelector('[role=menu] [data-act="copyto"]')`) {
			t.Fatalf("Copy to in the menu: %s", b.eval(`document.querySelector('[role=menu]')?.textContent`))
		}
	}
	kidsOf := func(title string) string {
		t.Helper()
		b.open(base + "/")
		b.ready("")
		return b.eval(`Object.values(D).find(d => d.real && d.db && d.n === ` + strconv.Quote(title) + `).kids.map(k => D[k].n).join('|')`)
	}
	openTeam := func() {
		t.Helper()
		b.open(base + "/o/" + team)
		b.ready("Team")
	}
	has := func(list []string, want, unwanted []string) {
		t.Helper()
		for _, w := range want {
			if !slices.Contains(list, w) {
				t.Errorf("%q is not offered: %q", w, list)
			}
		}
		for _, w := range unwanted {
			if slices.Contains(list, w) {
				t.Errorf("%q is offered: %q", w, list)
			}
		}
	}

	b.signInAs("bob", "Bob")
	openTeam()
	// By keys: Tab goes to the entry of the menu and Enter opens the places. The menu itself is opened with the event the
	// menu key sends, which Chrome does not make from a key sent over the protocol.
	row := rowNamed(b, "A")
	b.eval(`(() => { const n = document.querySelector(` + strconv.Quote(row+` button:not([data-toggle])`) + `), r = n.getBoundingClientRect(); n.focus();
		n.dispatchEvent(new MouseEvent('contextmenu', {bubbles: true, cancelable: true, clientX: r.left, clientY: r.bottom})); return 1; })()`)
	if !b.waitFor(`!!document.querySelector('[role=menu] [data-act="copyto"]')`) {
		t.Fatal("the menu of the row")
	}
	for i := 0; i < 400 && b.eval(`document.activeElement?.dataset.act || ''`) != "copyto"; i++ {
		b.press("Tab", "Tab", 9, 0)
	}
	b.call("Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13, "text": "\r"}, nil)
	b.call("Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13}, nil)
	has(offered(), []string{"Team", "B", "C", "Drawer"}, []string{"A", "Sub", "Lib", "Ref", "Mine"})
	// A right click while the places are open closes them.
	b.rightClickOn(row)
	if !b.waitFor(`!document.querySelector('[data-menu="copyto"]') && !!document.querySelector('[role=menu] [data-act="copyto"]')`) {
		t.Fatal("a right click replaces the places with the menu")
	}
	b.clickOn(`[role=menu] [data-act="copyto"]`, 1)
	offered()
	if got := b.eval(`[...document.querySelectorAll('[data-menu="copyto"] [role="menuitem"]')].find(n => n.querySelector('span').textContent === 'Drawer').querySelector('small').textContent`); got != "Team" {
		t.Errorf("the path of Drawer: %q", got)
	}
	if !b.waitFor(`document.activeElement?.matches('[data-cfilter]')`) {
		t.Fatalf("the search field has the focus: %s", b.eval(`document.activeElement?.outerHTML`))
	}
	b.press("Escape", "Escape", 27, 0)
	if !b.waitFor(`!document.querySelector('[data-menu="copyto"]')`) {
		t.Fatal("Escape closes it")
	}
	menuOf(rowNamed(b, "A"))
	b.clickOn(`[role=menu] [data-act="copyto"]`, 1)
	offered()
	b.typeText("draw")
	if !b.waitFor(`document.querySelector('[data-menu="copyto"] [role="menuitem"].active span')?.textContent === 'Drawer'`) {
		t.Fatalf("the search narrows to Drawer: %s", b.eval(places+`.join('|')`))
	}
	b.press("ArrowDown", "ArrowDown", 40, 0)
	b.press("Enter", "Enter", 13, 0)
	if !b.waitFor(`document.querySelector('.toaster')?.textContent.includes('Drawer')`) {
		t.Fatalf("the copy is told: %s", b.eval(`document.querySelector('.toaster')?.textContent`))
	}
	if got := kidsOf("Drawer"); got != "A (copy)" {
		t.Errorf("Drawer holds %q", got)
	}
	if got := kidsOf("A (copy)"); got != "Sub" {
		t.Errorf("the copy takes what is below A along: %q", got)
	}

	// By mouse: a page Bob only reads is copied into Team.
	b.open(base + "/o/" + lib)
	b.ready("Lib")
	menuOf(rowNamed(b, "Ref"))
	b.clickOn(`[role=menu] [data-act="copyto"]`, 1)
	has(offered(), []string{"Team", "Drawer"}, []string{"Lib", "Ref"})
	b.clickOn(probe(b, `[data-menu="copyto"] [role="menuitem"] span`, "Team"), 1)
	if !b.waitFor(`document.querySelector('.toaster')?.textContent.includes('Team')`) {
		t.Fatalf("the copy into Team: %s", b.eval(`document.querySelector('.toaster')?.textContent`))
	}
	if got := kidsOf("Team"); !strings.Contains("|"+got+"|", "|Ref (copy)|") {
		t.Errorf("Team holds %q", got)
	}

	// A collection is offered nothing of its own, and a top collection no second top.
	b.signIn(true)
	openTeam()
	collMenu := func(id string) {
		t.Helper()
		menuOf(`[aria-label=Nav2] [data-act="coll"][data-id="` + id + `"]`)
		b.clickOn(`[role=menu] [data-act="copyto"]`, 1)
	}
	collMenu(team)
	got := offered()
	has(got, []string{"Lib", "Mine"}, []string{"Team", "A", "B", "C", "Drawer", "Sub", "Workspace"})
	b.clickOn(probe(b, `[data-menu="copyto"] [role="menuitem"] span`, "Lib"), 1)
	if !b.waitFor(`document.querySelector('.toaster')?.textContent.includes('Lib')`) {
		t.Fatalf("the copy of the collection: %s", b.eval(`document.querySelector('.toaster')?.textContent`))
	}
	if got := kidsOf("Lib"); !strings.Contains("|"+got+"|", "|Team (copy)|") {
		t.Errorf("Lib holds %q", got)
	}
	// A nested collection may go to the top again.
	b.open(base + "/o/" + lib)
	b.ready("Lib")
	menuOf(rowNamed(b, "Team (copy)"))
	b.clickOn(`[role=menu] [data-act="copyto"]`, 1)
	has(offered(), []string{"Workspace", "Team"}, []string{"Team (copy)"})
	b.clickOn(probe(b, `[data-menu="copyto"] [role="menuitem"] span`, "Workspace"), 1)
	if !b.waitFor(`document.querySelector('.toaster')?.textContent.includes('Workspace')`) {
		t.Fatalf("the copy to the top: %s", b.eval(`document.querySelector('.toaster')?.textContent`))
	}
	b.open(base + "/")
	b.ready("")
	if !b.waitFor(`C.some(c => D[c.id] && D[c.id].n === 'Team (copy) (copy)')`) {
		t.Errorf("the top of the workspace: %s", b.eval(`C.map(c => D[c.id].n).join('|')`))
	}

	// On a phone: a long press on a row, the places within the screen, a tap chooses.
	b.phone(360, 740)
	b.open(base + "/")
	b.ready("")
	b.tap(`[data-act="view"][data-id="workspace"]`)
	b.tap(`[aria-label=Nav2] [data-act="coll"][data-id="` + team + `"]`)
	b.longPress(rowNamed(b, "B"))
	if !b.waitFor(`!!document.querySelector('[role=menu] [data-act="copyto"]')`) {
		t.Fatal("the menu of a long press")
	}
	b.tap(`[role=menu] [data-act="copyto"]`)
	offered()
	if got := b.eval(`(() => { const r = document.querySelector('[data-menu="copyto"]').getBoundingClientRect(); return String(r.left >= 0 && r.top >= 0 && r.right <= innerWidth && r.bottom <= innerHeight); })()`); got != "true" {
		t.Errorf("the places stand within the screen: %s", b.eval(`JSON.stringify(document.querySelector('[data-menu="copyto"]').getBoundingClientRect())`))
	}
	b.tap(probe(b, `[data-menu="copyto"] [role="menuitem"] span`, "C"))
	if !b.waitFor(`document.querySelector('.toaster')?.textContent.includes('C')`) {
		t.Fatalf("the copy on a phone: %s", b.eval(`document.querySelector('.toaster')?.textContent`))
	}
	if got := kidsOf("C"); got != "B (copy)" {
		t.Errorf("C holds %q", got)
	}
}
