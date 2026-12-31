//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"fmt"
	"testing"
)

// typeAndRedraw types into the field of the selector, draws the workspace anew as an answer of the server or a timer
// would, and reads the field back: what stands in it, whether it has the focus and where the caret is.
func (b *browser) typeAndRedraw(selector, text string) string {
	b.t.Helper()
	if !b.waitFor(fmt.Sprintf(`!!document.querySelector(%q)`, selector)) {
		b.t.Fatalf("no field %s", selector)
	}
	b.eval(fmt.Sprintf(`(() => { const f = document.querySelector(%q); f.focus(); f.value = %q; f.setSelectionRange && f.type !== 'number' && f.type !== 'email' && f.setSelectionRange(2, 2); render(); })()`, selector, text))
	return b.eval(fmt.Sprintf(`(() => { const f = document.querySelector(%q); return f.value + '|' + (f === document.activeElement) + '|' + (f.type === 'number' || f.type === 'email' ? 2 : f.selectionStart); })()`, selector))
}

// TestTypingSurvivesARedraw (T-180): what is typed into a field of the workspace stays, with the focus and the caret,
// when the view draws again; two fields of one form keep their own text; a field that was sent is empty afterwards.
func TestTypingSurvivesARedraw(t *testing.T) {
	b, base := setupAsAdmin(t)
	b.open(base + "/")
	b.ready("")
	kept := func(where, selector, text string) {
		t.Helper()
		if got := b.typeAndRedraw(selector, text); got != text+"|true|2" {
			t.Errorf("%s: after a redraw %s holds %q, want %q", where, selector, got, text+"|true|2")
		}
	}

	// The quick field of New.
	b.clickOn(`.workspace-top [data-act=newmenu]`, 1)
	kept("New", `[data-quick]`, "a thought")
	b.clickOn(`.workspace-top [data-act=newmenu]`, 1)

	// The rights: the form of a new group has two fields, each keeps its own text, and both empty once the group is made.
	b.clickOn(`[data-level="1"] [data-act=view][data-id=rights]`, 1)
	form := `form[data-rform=group]:not([data-parent])`
	kept("Rights", form+` [name=name]`, "Crew")
	kept("Rights", form+` [name=description]`, "Who climbs")
	if got := b.eval(fmt.Sprintf(`document.querySelector(%q).value`, form+` [name=name]`)); got != "Crew" {
		t.Errorf("the name after typing the description: %q", got)
	}
	b.clickOn(form+` [type=submit]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-group="Crew"]')`) {
		t.Fatal("the group was not made")
	}
	if !b.waitFor(fmt.Sprintf(`(() => { const f = document.querySelector(%q); return !!f && f.elements.name.value === '' && f.elements.description.value === ''; })()`, form)) {
		t.Errorf("the form after the group was made: %s", b.eval(fmt.Sprintf(`document.querySelector(%q).elements.name.value`, form)))
	}
}

// TestAChoiceOfARightsFormSurvivesARedraw (T-180): a group or person chosen in a form of the tab Rights stays chosen
// when the view draws again; falling back to the first entry would give a right to the wrong one.
func TestAChoiceOfARightsFormSurvivesARedraw(t *testing.T) {
	b, base := setupAsAdmin(t)
	b.open(base + "/")
	b.ready("")
	b.clickOn(`[data-level="1"] [data-act=view][data-id=rights]`, 1)
	for _, name := range []string{"Crew", "Aunts", "Zoo"} {
		b.submit(`[data-rights="groups"] form[data-rform="group"]:not([data-parent])`, map[string]string{"name": name, "description": ""})
		if !b.waitFor(`!!document.querySelector('[data-group="` + name + `"]')`) {
			t.Fatalf("the group %s was not made", name)
		}
	}
	b.clickOn(`[data-group="Crew"] [data-ract="members"]`, 1)
	choice := `[data-group-detail="Crew"] form[data-rform="subgroup"] select`
	if !b.waitFor(`document.querySelector('` + choice + `')?.options.length >= 2`) {
		t.Fatalf("Crew opens with the choice of a group inside: %s", b.eval(`document.querySelector('[data-group-detail="Crew"]')?.innerHTML`))
	}
	want := b.eval(`(() => { const s = document.querySelector('` + choice + `'); s.selectedIndex = 1; const v = s.value; render(); return v; })()`)
	if got := b.eval(`document.querySelector('` + choice + `').value`); got != want {
		t.Errorf("after a redraw the chosen group is %q, was %q", got, want)
	}
}

// TestTheFieldsOfABookmarkSurviveARedraw (T-180): the address and the description of a bookmark are two fields of a
// module, each keeps what is typed into it.
func TestTheFieldsOfABookmarkSurviveARedraw(t *testing.T) {
	b, base, _ := withModules(t, "documents,files,bookmarks", "")
	b.open(base + "/")
	team := makeTeam(b)
	b.eval(`window.bm = null; (async () => {
		const made = await (await fetch('/api/objects', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({kind: 'bookmark', title: 'The manual', parent: '` + team + `'})})).json();
		window.bm = made.id;
	})()`)
	if !b.waitFor(`!!window.bm`) {
		t.Fatal("a bookmark")
	}
	bm := b.eval(`window.bm`)
	b.open(base + "/")
	b.eval(`openByID('` + bm + `'); 1`)
	note, address := `[data-bookmark-form] [name=note]`, `[data-bookmark-form] [name=url]`
	for _, c := range [][2]string{{note, "what it is"}, {address, "https://example.org/a"}} {
		if got := b.typeAndRedraw(c[0], c[1]); got != c[1]+"|true|2" {
			t.Errorf("after a redraw %s holds %q", c[0], got)
		}
	}
	if got := b.eval(`document.querySelector('` + note + `').value + ' ' + document.querySelector('` + address + `').value`); got != "what it is https://example.org/a" {
		t.Errorf("the two fields after both were typed: %q", got)
	}
}
