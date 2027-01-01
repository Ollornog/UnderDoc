//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import "testing"

// What the server names and says in English for programs is German in a German browser (T-202): UnderDoc's own
// templates, the kinds of sources with their settings, why a source is refused, and the notes of the log. The sentences
// themselves are checked in tests/i18n.test.mjs; this is that the scripts ask for them.
func TestWhatTheServerNamesInGerman(t *testing.T) {
	b, base := setupWithSources(t, "documents,files,sources")
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.eval(`window.made = null; (async () => {
		const c = await (await fetch('/api/collections', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: '{"title":"Team"}'})).json();
		const h = await fetch('/admin/history', {method: 'POST', body: new URLSearchParams({later_readers: 'on'})});
		if (h.ok) window.made = c.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the collection and the setting for the test were not made")
	}
	team := b.eval(`window.made`)
	speakGerman(b)
	clean(t, "the workspace in German", b.open(base+"/o/"+team))
	b.ready("Team")

	b.clickOn(`section > header[data-cdrop="`+team+`"] .btn`, 1)
	names := `[...document.querySelectorAll('[data-menu="new"] [data-act="addtpl"] > div > span')].map(x => x.textContent).join(',')`
	if !b.waitFor(names + ` === 'Besprechungsnotizen,Anleitung,Runbook,Entscheidung,Regeln für Agenten'`) {
		t.Errorf("UnderDoc's templates: %q", b.eval(names))
	}
	// A page made from one is written in German too (T-203).
	b.clickOn(`[data-menu="new"] [data-act="addtpl"][data-id="builtin:meeting"]`, 1)
	if !b.waitFor(`(EDS[at(0)?.d]?.ed.text() || '').includes('## Tagesordnung')`) {
		t.Errorf("the page from a template in German: %q", b.eval(`EDS[at(0)?.d]?.ed.text()`))
	}

	b.clickOn(`[data-act="view"][data-id="rights"]`, 1)
	b.clickOn(`[data-act="sec"][data-id="log"]`, 1)
	log := `(document.querySelector('[data-log]')?.textContent || '')`
	if !b.waitFor(log + `.includes('ohne Verlauf → mit Verlauf')`) {
		t.Errorf("the note of the log: %q", b.eval(log))
	}

	b.clickOn(`[data-act="view"][data-id="profile"]`, 1)
	b.clickOn(`[data-act="sec"][data-id="src"]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-src-act="add"]')`) {
		t.Fatalf("no sources: %s", b.eval(sourcesText))
	}
	b.pressOn(`[data-src-act="add"]`)
	// The people to choose from come on their own and the form is drawn again, longer: a button reached before that has
	// moved out of view by the click.
	if !b.waitFor(`!!document.querySelector('form[data-src-form] input[name=persons]')`) {
		t.Fatalf("no form with the people to choose from: %s", b.eval(sourcesText))
	}
	b.setField(`form[data-src-form] [data-src-kind]`, "records")
	form := `(document.querySelector('form[data-src-form]')?.textContent || '')`
	if !b.waitFor(form + `.includes('Datensätze') && ` + form + `.includes('Eine JSON-Liste von Datensätzen')`) {
		t.Errorf("the kind of a source: %q", b.eval(form))
	}
	b.setField(`form[data-src-form] input[name=name]`, "underdoc")
	b.setField(`form[data-src-form] textarea[name="setting:records"]`, `[]`)
	b.pressOn(`form[data-src-form] button[type=submit]`)
	refusal := `(document.querySelector('form[data-src-form] [data-src-error]')?.textContent || '')`
	if !b.waitFor(refusal + `.includes('ungültige Quelle: der Name hat 2 bis 31')`) {
		t.Errorf("why a source is refused: %q", b.eval(refusal))
	}
}
