//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strconv"
	"strings"
	"testing"
)

// picker returns the people the picker of @ offers, the chosen one marked, or "none".
const picker = `([...document.querySelectorAll('[data-mentions] [role=menuitem]')].map(b => (b.dataset.selected ? '*' : '') + b.children[0].textContent + ' ' + b.children[1].textContent).join(', ') || 'none')`

// toastText returns the toast the workspace shows, or "".
const toastText = `(document.querySelector('.workspace > .toaster')?.textContent.trim() || '')`

// @ in a comment and in the editor (T-217) with the keyboard: the picker offers only people who read the page, arrows
// choose, Enter takes and does not send, Escape closes; a name typed by hand of someone who cannot read is said so; the
// one named finds it in their inbox.
func TestMentionsByKeyboard(t *testing.T) {
	b, base := setupWithDatabase(t)
	// Bob, Bert and Carl have accounts once they have been here.
	// Bert is none of signInAs' people, so he comes with an ID of his own.
	signIn := func(login, name string) {
		t.Helper()
		id := remoteID(login)
		if id == "" {
			id = "1004"
		}
		b.call("Network.setExtraHTTPHeaders", map[string]any{"headers": map[string]string{"Remote-Auth": "session", "Remote-Kind": "user", "Remote-User": login, "Remote-Id": id, "Remote-Name": name}}, nil)
	}
	for _, who := range [][2]string{{"bob", "Bob"}, {"bert", "Bert"}, {"carl", "Carl"}} {
		signIn(who[0], who[1])
		b.open(base + "/o/plan")
		b.ready("Network plan")
	}
	b.signIn(true)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const team = await post('/api/collections', {title: 'Team'});
		const page = await post('/api/pages', {title: 'Notes', parent: team.id});
		await post('/api/pages/' + page.id + '/blocks', {md: 'Two in the rack.', after: ''});
		const people = (await (await fetch('/api/people')).json()).people;
		for (const login of ['bob', 'bert']) {
			const r = await fetch('/api/objects/' + team.id + '/grants', {method: 'PUT', headers: json, body: JSON.stringify({kind: 'person', who: people.find(p => p.login === login).id, role: 'comment'})});
			if (!r.ok) throw new Error('grant ' + r.status);
		}
		window.made = page.id;
	})().catch(e => { window.made = 'failed ' + e.message; })`)
	if !b.waitFor(`!!window.made`) || strings.HasPrefix(b.eval(`window.made`), "failed") {
		t.Fatalf("the page for the test: %s", b.eval(`String(window.made)`))
	}
	notes := b.eval(`window.made`)
	b.open(base + "/o/" + notes)
	b.ready("Notes")

	// A comment: @b offers Bert and Bob, never Carl, who cannot read; the arrows choose, Enter takes.
	b.clickOn(`[data-win="0"] [role=toolbar] [data-act="cmt"]`, 1)
	if !b.waitFor(`document.activeElement?.dataset?.addcmt === '0'`) {
		t.Fatalf("the drawer opens with its field: %s", b.eval(drawer))
	}
	b.typeText("Ask @b")
	if !b.waitFor(picker + ` === '*Bert @bert, Bob @bob'`) {
		t.Fatalf("the picker: %s", b.eval(picker))
	}
	b.shot("mentions-comment")
	b.press("ArrowDown", "ArrowDown", 40, 0)
	if !b.waitFor(picker + ` === 'Bert @bert, *Bob @bob'`) {
		t.Fatalf("the arrows choose: %s", b.eval(picker))
	}
	b.press("Enter", "Enter", 13, 0)
	if !b.waitFor(`document.activeElement?.value === 'Ask @bob ' && ` + picker + ` === 'none'`) {
		t.Fatalf("Enter takes the name and sends nothing: %q %s", b.eval(`document.activeElement?.value`), b.eval(drawer))
	}
	if got := b.eval(`String(document.querySelectorAll('aside[data-drawer] [data-cmt]').length)`); got != "0" {
		t.Errorf("sent while choosing: %s", got)
	}
	b.typeText("and @c")
	b.typeText("")
	if !b.waitFor(picker + ` === 'none'`) {
		t.Errorf("who cannot read is not offered: %s", b.eval(picker))
	}
	// Escape closes the picker and leaves the field.
	b.typeText(" or @be")
	if !b.waitFor(picker + ` === '*Bert @bert'`) {
		t.Fatalf("the picker: %s", b.eval(picker))
	}
	b.press("Escape", "Escape", 27, 0)
	if !b.waitFor(picker + ` === 'none' && document.activeElement?.dataset?.addcmt === '0'`) {
		t.Fatalf("Escape: %s", b.eval(picker))
	}
	// A name typed by hand of someone who cannot read is said, and the comment says on sending who is told.
	b.eval(`document.activeElement.select()`)
	b.typeText("Ask @bob and @carl now")
	b.press("Enter", "Enter", 13, 0)
	if !b.waitFor(toastText + ` === 'Mentioned: Bob. Carl cannot read this and will not be told.'`) {
		t.Fatalf("who is told: %q %s", b.eval(toastText), b.eval(drawer))
	}
	if !b.waitFor(`!!document.querySelector('aside[data-drawer] [data-cmt]')`) {
		t.Fatalf("the comment was sent: %s", b.eval(drawer))
	}

	// The editor: the same picker at the cursor.
	b.clickOn(`[data-win="0"] [data-act="cmt"]`, 1)
	b.clickOn(`[data-win="0"] [data-mode]`, 1)
	if !b.waitFor(`!!document.querySelector('.cm-content')`) {
		t.Fatal("no editor")
	}
	b.eval(`(() => { const v = EDS[at(0).d].ed.view; v.focus(); v.dispatch({selection: {anchor: v.state.doc.length}}); return 1; })()`)
	b.typeKeys("\n\nSee @be")
	if !b.waitFor(picker + ` === '*Bert @bert'`) {
		t.Fatalf("the picker in the editor: %s", b.eval(picker))
	}
	b.shot("mentions-editor")
	b.press("Enter", "Enter", 13, 0)
	if !b.waitFor(`EDS[at(0).d].ed.text().endsWith('See @bert ') && ` + picker + ` === 'none'`) {
		t.Fatalf("Enter takes the name: %q", b.eval(`EDS[at(0).d].ed.text()`))
	}
	b.typeKeys("and @carl, done.")
	if !b.waitFor(toastText + ` === 'Carl cannot read this and will not be told.'`) {
		t.Errorf("typed by hand in the editor: %q", b.eval(toastText))
	}
	// The toast drew the workspace again while the text went on: nothing of it is lost.
	if !b.waitFor(`EDS[at(0).d].ed.text().endsWith('See @bert and @carl, done.') && document.querySelector('[data-edstatus]')?.textContent === 'Saved'`) {
		t.Fatalf("typed and saved: %q", b.eval(`EDS[at(0).d].ed.text() + ' | ' + document.querySelector('[data-edstatus]')?.textContent`))
	}
	// A new paragraph at the end of the editor, with the cursor where | stands in it.
	paragraph := func(text string) {
		t.Helper()
		before, after, _ := strings.Cut(text, "|")
		if !b.waitFor(toastText + ` === ''`) {
			t.Fatalf("the toast stays: %q", b.eval(toastText))
		}
		b.eval(`(() => { const v = EDS[at(0).d].ed.view; v.focus(); const from = v.state.doc.length;
			v.dispatch({changes: {from, insert: ` + strconv.Quote("\n\n"+before+after) + `}});
			v.dispatch({selection: {anchor: from + 2 + ` + strconv.Itoa(len(before)) + `}}); return 1; })()`)
	}
	// In a formula a name mentions nobody, and nothing says it does.
	const asked = `performance.getEntriesByType('resource').filter(e => e.name.endsWith('/mentions')).length`
	paragraph("$x | y$")
	count := b.eval(`String(` + asked + `)`)
	b.typeKeys("@bob ")
	if !b.waitFor(asked + ` > ` + count) {
		t.Fatal("the name in a formula was not asked about")
	}
	b.eval(`window.later = false; setTimeout(() => { window.later = true; }, 500)`)
	if !b.waitFor(`window.later`) || b.eval(toastText) != "" {
		t.Errorf("a name in a formula: %q", b.eval(toastText))
	}
	// The 51st name of one block, typed or taken from the list: the writer hears that the others are not told, and
	// nothing says that this one is.
	var many strings.Builder
	for i := range 50 {
		many.WriteString("@n" + strconv.Itoa(i) + " ")
	}
	const more = `'More than 50 names: the others are not told.'`
	paragraph(many.String() + "|")
	b.typeKeys("@bob ")
	if !b.waitFor(toastText + ` === ` + more) {
		t.Errorf("the 51st name, typed: %q", b.eval(toastText))
	}
	paragraph(many.String() + "|")
	b.typeKeys("@be")
	if !b.waitFor(picker + ` === '*Bert @bert'`) {
		t.Fatalf("the picker behind 50 names: %s", b.eval(picker))
	}
	b.press("Enter", "Enter", 13, 0)
	if !b.waitFor(toastText + ` === ` + more) {
		t.Errorf("the 51st name, taken from the list: %q", b.eval(toastText))
	}

	// The ones named find it in their inbox; Carl finds nothing.
	for _, want := range []struct{ login, name, notices string }{
		{"bob", "Bob", "Anna Berg mentioned you on Notes"},
		{"bert", "Bert", "Anna Berg mentioned you on Notes"},
		{"carl", "Carl", ""},
	} {
		signIn(want.login, want.name)
		b.open(base + "/o/plan")
		b.ready("Network plan")
		b.eval(`window.got = null; fetch('/api/inbox').then(r => r.json()).then(j => { window.got = j.notices.map(n => n.text).join('; '); })`)
		if !b.waitFor(`window.got !== null`) {
			t.Fatal("no inbox")
		}
		if got := b.eval(`window.got`); got != want.notices {
			t.Errorf("%s: %q, want %q", want.login, got, want.notices)
		}
	}
}
