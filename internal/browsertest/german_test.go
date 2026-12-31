//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// speakGerman chooses German for the pages this browser opens from here on (T-32, kept in the browser as the theme is).
func speakGerman(b *browser) {
	b.t.Helper()
	b.eval(`localStorage.setItem('ud.lang', 'de'); 1`)
}

// The grid of a list in German (T-141): the grid, its form and the types of a field; back to English when chosen.
func TestTheListGridInGerman(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	policy, err := module.ParsePolicy("documents,files,lists")
	if err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DB: database, Modules: policy}, nil)
	clean(t, "workspace", b.open(base+"/o/plan"))
	b.ready("Network plan")
	team := makeTeam(b)
	b.eval(`window.list = null; fetch('/api/objects', {method: 'POST', headers: {'Content-Type': 'application/json'},
		body: JSON.stringify({kind: 'list', title: 'Inventory', parent: '` + team + `'})}).then(r => r.json()).then(x => { window.list = x.id; })`)
	if !b.waitFor(`!!window.list`) {
		t.Fatal("a list")
	}
	list := b.eval(`window.list`)
	speakGerman(b)
	clean(t, "a list in German", b.open(base+"/o/"+list))
	b.ready("Inventory")
	grid := `(document.querySelector('[data-list]')?.textContent || '')`
	if !b.waitFor(grid + `.includes('Diese Liste hat noch keine Felder.') && ` + grid + `.includes('Feld hinzufügen') && document.documentElement.lang === 'de'`) {
		t.Fatalf("the grid: %s", b.eval(grid))
	}
	b.pressOn(`[data-list] [data-name="addField"]`)
	if !b.waitFor(`[...document.querySelectorAll('#udlists [data-field-type] option')].map(o => o.textContent).join(',') === 'Text,Zahl,Datum,Kontrollkästchen,Bewertung 0 bis 10,Eine Auswahl,Mehrere Auswahlen,Person'`) {
		t.Fatalf("the form: %s", b.eval(`document.getElementById('udlists')?.textContent`))
	}

	// The account adopted the choice of this browser, so English is chosen there.
	b.eval(`window.chosen = false; fetch('/api/language', {method: 'PUT', headers: {'Content-Type': 'application/json'},
		body: JSON.stringify({language: 'en'})}).then(r => { window.chosen = r.ok; })`)
	if !b.waitFor(`window.chosen`) {
		t.Fatal("English at the account")
	}
	clean(t, "a list in English", b.open(base+"/o/"+list))
	b.ready("Inventory")
	if !b.waitFor(grid + `.includes('This list has no fields yet.') && document.documentElement.lang === 'en'`) {
		t.Fatalf("the grid in English: %s", b.eval(grid))
	}
	if _, errors := b.drain(); len(errors) != 0 {
		t.Errorf("the page: %v", errors)
	}
}

// The language is chosen in the profile: the page loads again in it, and keeps it.
func TestTheLanguageIsChosenInTheProfile(t *testing.T) {
	b, base := setupWithDatabase(t)
	clean(t, "the workspace", b.open(base+"/"))
	b.ready("")
	openLanguage := func() {
		b.clickOn(`[data-act="view"][data-id="profile"]`, 1)
		b.clickOn(`[aria-label=Nav2] [data-act="sec"][data-id="lang"]`, 1)
	}
	openLanguage()
	chosen := `document.documentElement.lang + ' ' + (document.querySelector('[data-act="lang"][aria-pressed="true"]')?.textContent || '')`
	if !b.waitFor(chosen + ` === 'en English'`) {
		t.Fatalf("English at the start: %s", b.eval(chosen))
	}
	// The choice loads the page again, in the chosen language, and it stays chosen.
	choose := func(id, want string) {
		b.clickOn(`[data-act="lang"][data-id="`+id+`"]`, 1)
		if !b.waitFor(`document.documentElement.lang === '` + id + `' && !document.querySelector('[data-act="lang"]')`) {
			t.Fatalf("the page does not load again in %s: %s", id, b.eval(chosen))
		}
		b.ready("")
		openLanguage()
		if !b.waitFor(chosen + ` === '` + want + `'`) {
			t.Fatalf("after the choice: %s", b.eval(chosen))
		}
	}
	choose("de", "de Deutsch")
	if !b.waitFor(`(document.querySelector('[aria-label=Nav2]')?.textContent || '').includes('Sprache')`) {
		t.Fatalf("nav2: %s", b.eval(`document.querySelector('[aria-label=Nav2]')?.textContent`))
	}
	// The account keeps it: a browser that has forgotten it, as another one would, speaks it too.
	b.eval(`localStorage.removeItem('ud.lang'); 1`)
	clean(t, "the workspace of the account in German", b.open(base+"/"))
	b.ready("")
	if got := b.eval(`document.documentElement.lang + ' ' + (document.querySelector('[aria-label=Nav1]')?.textContent || '')`); !strings.HasPrefix(got, "de ") {
		t.Errorf("the account's choice: %s", got)
	}
	openLanguage()
	choose("en", "en English")
}

// The phone in German: the bar, the sheet of New and of More, and nothing cut off by the longer words.
func TestThePhoneInGerman(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.phone(360, 740)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	speakGerman(b)
	clean(t, "a page on a phone in German", b.open(base+"/o/plan"))
	b.ready("Network plan")
	bar := `(document.querySelector('.tab-bar')?.textContent || '')`
	if !b.waitFor(bar + `.includes('Offen 1') && ` + bar + `.includes('Mehr')`) {
		t.Fatalf("the bar: %s", b.eval(bar))
	}
	reached := func(what string) {
		t.Helper()
		if bad := b.eval(unreachable); bad != "[]" {
			t.Errorf("%s: %s", what, bad)
		}
	}
	reached("the page")
	b.tap(`.tab-bar [data-id="open"]`)
	sheet := `(document.querySelector('[data-cm-panel]')?.textContent || '')`
	if !b.waitFor(sheet + `.includes('Offene Dokumente') && ` + sheet + `.includes('Ein Handy hat ein Fenster.')`) {
		t.Fatalf("the open documents: %s", b.eval(sheet))
	}
	b.settled()
	reached("the open documents")
	b.press("Escape", "Escape", 27, 0)
	b.tap(`[data-fab]`)
	if !b.waitFor(sheet + `.includes('Schnellnotizen') && ` + sheet + `.includes('Speichern')`) {
		t.Fatalf("New: %s", b.eval(sheet))
	}
	b.settled()
	reached("New")
	if _, errors := b.drain(); len(errors) != 0 {
		t.Errorf("the page: %v", errors)
	}
}

// The cases of the log of reads in German: the server names them in English, the workspace has its own words by key.
func TestTheLogCasesInGerman(t *testing.T) {
	b, base := setupAsAdmin(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	speakGerman(b)
	clean(t, "a page in German", b.open(base+"/o/plan"))
	b.ready("Network plan")
	b.clickOn(`[data-act="view"][data-id="rights"]`, 1)
	b.clickOn(`[data-act="sec"][data-id="log"]`, 1)
	form := `[data-rights="log"] form[data-rform="keep"]`
	if !b.waitFor(`!!document.querySelector('` + form + ` select[data-log-case]')`) {
		t.Fatalf("no settings of the log: %s", b.eval(`document.querySelector('[aria-label=Nav3] aside.card')?.innerText`))
	}
	got := b.eval(`(() => { const f = document.querySelector('` + form + `'); f.elements.case.value = 'de-council'; f.elements.case.dispatchEvent(new Event('change', {bubbles: true})); return f.elements.case.selectedOptions[0].textContent + ' | ' + f.querySelector('[data-confirm-text]').textContent; })()`)
	if !strings.HasPrefix(got, "Deutschland, mit Betriebsrat | Eine Betriebsvereinbarung") {
		t.Errorf("the case in German: %q", got)
	}
}

// The quick search in German: its field and what it says before a word is typed.
func TestTheQuickSearchInGerman(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	speakGerman(b)
	clean(t, "a page in German", b.open(base+"/o/plan"))
	b.ready("Network plan")
	b.press("k", "KeyK", 75, 2)
	got := `((document.querySelector('[data-palq]')?.placeholder || '') + ' | ' + (document.getElementById('udpalmenu')?.textContent || ''))`
	if !b.waitFor(got + `.startsWith('Suchen oder springen zu … | Tippe einen Titel')`) {
		t.Errorf("the quick search: %q", b.eval(got))
	}
}

// The inbox and the head of a reviewed page in German: what waits is named in German.
func TestTheInboxInGerman(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	_, page := reviewedPage(b, "Restore", "This guide brings files back.", "1. Open the backup.")
	b.agentProposes("PUT", "/api/pages/"+page+"/blocks/b2", `{"md":"1. Open the backup of last night."}`)
	b.signIn(true)
	speakGerman(b)
	clean(t, "the workspace in German", b.open(base+"/"))
	b.ready("")
	inbox := `[aria-label=Nav1] [data-act="view"][data-id="inbox"]`
	if !b.waitFor(`(document.querySelector('` + inbox + `')?.textContent || '').includes('Posteingang')`) {
		t.Fatalf("the entry of the inbox: %s", b.eval(`document.querySelector('[aria-label=Nav1]')?.innerText`))
	}
	b.clickOn(inbox, 1)
	nav2 := `(document.querySelector('[aria-label=Nav2]')?.textContent || '')`
	if !b.waitFor(nav2 + `.includes('Vorschläge (1)') && ` + nav2 + `.includes('Zu prüfen (0)')`) {
		t.Fatalf("the sections: %s", b.eval(nav2))
	}
	nav3 := `[aria-label=Nav3] button[data-act="modact"]`
	b.clickOn(probe(b, nav3, "Restore: vorgeschlagen von Anna Berg"), 1)
	if !b.waitFor(`(document.querySelector('[data-ud-proposals]')?.textContent || '') === '✦ 1 Vorschlag eines Agenten wartet'`) {
		t.Fatalf("the head of the page: %s", b.eval(`document.querySelector('[data-ud-proposals]')?.textContent`))
	}
	if _, errors := b.drain(); len(errors) != 0 {
		t.Errorf("the page: %v", errors)
	}
}
