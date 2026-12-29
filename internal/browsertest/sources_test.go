//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/connector"
	_ "github.com/Ollornog/UnderDoc/internal/connector/builtin"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/vault"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// setupWithSources starts the handler with a database, a vault and the modules given; anna administers.
func setupWithSources(t *testing.T, modules string) (*browser, string) {
	t.Helper()
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	keys, err := vault.New(base64.StdEncoding.EncodeToString(raw))
	if err != nil {
		t.Fatal(err)
	}
	policy, err := module.ParsePolicy(modules)
	if err != nil {
		t.Fatal(err)
	}
	return setupWith(t, web.Options{DevUI: true, DB: database, Vault: keys, Modules: policy, GateClient: gateWithRole(t, "ops")}, nil)
}

// deskService is an outside system of the protocol of the kind remote: it finds its ticket only for a call that carries
// the credential, and tells nothing else.
func deskService(t *testing.T, credential string) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits := []map[string]any{}
		if r.Header.Get("Authorization") == "Bearer "+credential {
			hits = append(hits, map[string]any{"ref": "77", "title": "Desk ticket", "excerpt": "The pump is broken."})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"hits": hits})
	}))
	t.Cleanup(s.Close)
	// It listens on loopback, which the operator has to let sources reach (T-99).
	targets, err := connector.ParseTargets(strings.TrimPrefix(s.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	connector.SetTargets(targets)
	t.Cleanup(func() { connector.SetTargets(connector.Targets{}) })
	return s
}

// setField sets a field of a form as typing would, and tells the form.
func (b *browser) setField(selector, value string) {
	b.t.Helper()
	quoted, _ := json.Marshal(value)
	if got := b.eval(`(f => { if (!f) return 'none'; f.value = ` + string(quoted) + `; f.dispatchEvent(new Event('input', {bubbles: true})); f.dispatchEvent(new Event('change', {bubbles: true})); return 'set'; })(document.querySelector('` + selector + `'))`); got != "set" {
		b.t.Fatalf("no field %s", selector)
	}
}

const sourcesText = `(document.querySelector('[aria-label=Nav3]')?.innerText || '')`

// Sources in the browser (T-61): an administrator sets up a source of records and one of an outside system that takes a
// credential per person; the search finds the records, a record opens in place; a person gives their own credential in
// the profile, which never shows again, and the outside system finds its ticket with it; a source is removed.
func TestSourcesByHand(t *testing.T) {
	secret := "desk-" + base64.RawURLEncoding.EncodeToString([]byte(t.Name()))
	desk := deskService(t, secret)
	b, base := setupWithSources(t, "documents,files,sources")
	b.open(base + "/")
	b.ready("")
	b.clickOn(`[data-act="view"][data-id="profile"]`, 1)
	// The view of the first build greys out what is not built yet; with the module on, Sources is built.
	if got := b.eval(`(() => { S.first = true; render(); const e = document.querySelector('[data-act="sec"][data-id="src"]'); const out = String(!!e && !e.disabled); S.first = false; render(); return out; })()`); got != "true" {
		t.Errorf("Sources is greyed out in the first build while the module is on: %s", got)
	}
	// The people to choose from are held back until the hand has typed, as on a slow line: what it typed must stay.
	b.eval(`(() => { const f = window.fetch; let go; const held = new Promise(r => { go = r; }); window.releasePeople = go;
		window.fetch = (u, o) => String(u).startsWith('/api/people') ? held.then(() => f(u, o)) : f(u, o); return 'held'; })()`)
	b.clickOn(`[data-act="sec"][data-id="src"]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-sources-view="admin"]') && ` + sourcesText + `.includes('No source is set up yet.')`) {
		t.Fatalf("the administration of sources: %s", b.eval(sourcesText))
	}
	// A source of records.
	b.pressOn(`[data-src-act="add"]`)
	if !b.waitFor(`!!document.querySelector('form[data-src-form] [data-src-kind]')`) {
		t.Fatalf("no form: %s", b.eval(sourcesText))
	}
	b.setField(`form[data-src-form] [data-src-kind]`, "records")
	if !b.waitFor(`!!document.querySelector('form[data-src-form] textarea[name="setting:records"]')`) {
		t.Fatalf("the kind records has no field of records: %s", b.eval(sourcesText))
	}
	// A name the server refuses (UnderDoc's own scheme): the form says why and the name stays open to be corrected.
	b.setField(`form[data-src-form] input[name=name]`, "underdoc")
	b.setField(`form[data-src-form] input[name=title]`, "Customers")
	// The second record carries markup: what an outside system says is text, never HTML of the page.
	b.setField(`form[data-src-form] textarea[name="setting:records"]`, `[{"id": "4711", "title": "Pump offer", "text": "Offer for the pump."}, {"id": "4713", "title": "<img src=x data-injected> Pump mark", "text": "<b data-injected>pump</b>"}]`)
	b.eval(`window.releasePeople(); 'released'`)
	if !b.waitFor(`!!document.querySelector('form[data-src-form] input[name=persons]')`) {
		t.Fatalf("the people to choose from did not come: %s", b.eval(sourcesText))
	}
	if got := b.eval(`document.querySelector('form[data-src-form] input[name=name]').value + ' ' + document.querySelector('form[data-src-form] input[name=title]').value + ' ' + document.querySelector('form[data-src-form] textarea[name="setting:records"]').value.length`); got != "underdoc Customers 171" {
		t.Errorf("the people coming in wiped what was typed: %s", got)
	}
	b.pressOn(`form[data-src-form] button[type=submit]`)
	if !b.waitFor(`!!document.querySelector('form[data-src-form] [data-src-error]')`) {
		t.Fatalf("a refused name says nothing: %s", b.eval(sourcesText))
	}
	if got := b.eval(`String(document.querySelector('form[data-src-form] input[name=name]').readOnly) + ' ' + document.querySelector('form[data-src-form] textarea[name="setting:records"]').value.length`); got != "false 171" {
		t.Errorf("after a refusal the name is closed or the form lost what was typed: %s", got)
	}
	b.setField(`form[data-src-form] input[name=name]`, "crm")
	b.shot("sources-form")
	b.pressOn(`form[data-src-form] button[type=submit]`)
	if !b.waitFor(`!!document.querySelector('[data-source-setup="crm"]')`) {
		t.Fatalf("crm is not listed: %s", b.eval(sourcesText))
	}
	// An outside system with a credential per person.
	b.pressOn(`[data-src-act="add"]`)
	b.waitFor(`!!document.querySelector('form[data-src-form] [data-src-kind]')`)
	b.setField(`form[data-src-form] [data-src-kind]`, "remote")
	if !b.waitFor(`!!document.querySelector('form[data-src-form] input[name="setting:url"]')`) {
		t.Fatalf("the kind remote has no address: %s", b.eval(sourcesText))
	}
	b.setField(`form[data-src-form] input[name=name]`, "desk")
	b.setField(`form[data-src-form] input[name="setting:url"]`, desk.URL)
	b.setField(`form[data-src-form] select[name=credential]`, "person")
	b.pressOn(`form[data-src-form] input[name=persons]`)
	b.pressOn(`form[data-src-form] button[type=submit]`)
	if !b.waitFor(`!!document.querySelector('[data-source-setup="desk"]')`) {
		t.Fatalf("desk is not listed: %s", b.eval(sourcesText))
	}
	b.shot("sources-admin")
	// The search finds the record and opens it in place; desk waits for the credential.
	b.press("/", "Slash", 191, 0)
	b.typeText("pump")
	if !b.waitFor(`!!document.querySelector('[data-source-hit="crm:4711"]')`) {
		t.Fatalf("no hit of the source: %s", b.eval(sourcesText))
	}
	if b.exists(`[data-source-hit="desk:77"]`) {
		t.Error("desk found its ticket without the credential")
	}
	b.pressOn(`[data-src-act="read"][data-uri="crm:4711"]`)
	if !b.waitFor(`document.querySelector('[data-source-record="crm:4711"]')?.innerText === 'Offer for the pump.'`) {
		t.Fatalf("the record does not open: %s", b.eval(sourcesText))
	}
	b.pressOn(`[data-src-act="read"][data-uri="crm:4713"]`)
	if !b.waitFor(`document.querySelector('[data-source-record="crm:4713"]')?.innerText === '<b data-injected>pump</b>'`) {
		t.Fatalf("the record with markup does not open as text: %s", b.eval(sourcesText))
	}
	if got := b.eval(`String(document.querySelectorAll('[data-injected]').length) + ' ' + document.querySelector('[data-source-hit="crm:4713"] h4').textContent`); got != "0 <img src=x data-injected> Pump mark" {
		t.Errorf("the markup of an outside system went into the page: %s", got)
	}
	b.shot("sources-search")
	// The own credential in the profile: sealed, never shown again.
	b.clickOn(`[data-act="view"][data-id="profile"]`, 1)
	b.clickOn(`[data-act="sec"][data-id="acct"]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-source-mine="desk"] [data-source-state="waiting"]') && !!document.querySelector('[data-source-mine="crm"] [data-source-state="ready"]')`) {
		t.Fatalf("the sources of the profile: %s", b.eval(sourcesText))
	}
	b.pressOn(`form[data-src-secret="desk"] input[name=value]`)
	b.typeText(secret)
	b.pressOn(`form[data-src-secret="desk"] button[type=submit]`)
	if !b.waitFor(`!!document.querySelector('[data-source-mine="desk"] [data-source-state="ready"]')`) {
		t.Fatalf("the credential did not make desk ready: %s", b.eval(sourcesText))
	}
	if got := b.eval(`String(document.documentElement.outerHTML.includes(` + quote(secret) + `)) + ' ' + document.querySelector('form[data-src-secret="desk"] input[name=value]').value.length`); got != "false 0" {
		t.Errorf("the credential shows again: %s", got)
	}
	if got := b.eval(`fetch('/api/sources').then(r => r.text()).then(x => { window.listed = x; }); 'asked'`); got != "asked" || !b.waitFor(`typeof window.listed === 'string'`) {
		t.Fatal("the list of sources")
	}
	if strings.Contains(b.eval(`window.listed`), secret) {
		t.Error("the list of sources answers the credential")
	}
	b.shot("sources-mine")
	// With the credential, desk finds its ticket.
	b.press("/", "Slash", 191, 0)
	b.typeText("pumps")
	if !b.waitFor(`!!document.querySelector('[data-source-hit="desk:77"]')`) {
		t.Fatalf("desk does not find its ticket with the credential: %s", b.eval(sourcesText))
	}
	// A source goes.
	b.clickOn(`[data-act="view"][data-id="profile"]`, 1)
	b.clickOn(`[data-act="sec"][data-id="src"]`, 1)
	b.waitFor(`!!document.querySelector('[data-source-setup="crm"]')`)
	b.eval(`window.confirm = () => true`)
	b.pressOn(`[data-src-act="remove"][data-name="crm"]`)
	if !b.waitFor(`!document.querySelector('[data-source-setup="crm"]') && !!document.querySelector('[data-source-setup="desk"]')`) {
		t.Fatalf("crm did not go: %s", b.eval(sourcesText))
	}
	// Changed and saved before the people to choose from came: the persons of the source stay as they were.
	persons := `fetch('/api/sources').then(r => r.json()).then(a => { window.persons = JSON.stringify((a.setup.find(s => s.name === 'desk') || {}).persons || []); }); 'asked'`
	b.eval(`window.persons = null; ` + persons)
	if !b.waitFor(`window.persons !== null`) || b.eval(`window.persons`) == "[]" {
		t.Fatalf("desk has no person: %s", b.eval(`window.persons`))
	}
	before := b.eval(`window.persons`)
	b.open(base + "/")
	b.ready("")
	b.clickOn(`[data-act="view"][data-id="profile"]`, 1)
	b.eval(`(() => { const f = window.fetch; window.fetch = (u, o) => String(u).startsWith('/api/people') ? new Promise(() => {}) : f(u, o); return 'held'; })()`)
	b.clickOn(`[data-act="sec"][data-id="src"]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-source-setup="desk"]')`) {
		t.Fatalf("desk is not listed after a reload: %s", b.eval(sourcesText))
	}
	b.pressOn(`[data-src-act="edit"][data-name="desk"]`)
	if !b.waitFor(`document.querySelector('form[data-src-form] input[name=name]')?.value === 'desk'`) {
		t.Fatalf("desk does not open to be changed: %s", b.eval(sourcesText))
	}
	b.pressOn(`form[data-src-form] button[type=submit]`)
	if !b.waitFor(`!document.querySelector('form[data-src-form]') && !!document.querySelector('[data-source-setup="desk"]')`) {
		t.Fatalf("desk was not saved: %s", b.eval(sourcesText))
	}
	b.eval(`window.persons = null; ` + persons)
	if !b.waitFor(`window.persons !== null`) || b.eval(`window.persons`) != before {
		t.Errorf("saving before the people came changed the persons: %s, was %s", b.eval(`window.persons`), before)
	}
}

// Without the module Sources nothing of it shows: no administration, nothing in the profile, nothing in the search.
func TestSourcesOffShowNothing(t *testing.T) {
	b, base := setupWithSources(t, "documents,files")
	b.open(base + "/")
	b.ready("")
	b.clickOn(`[data-act="view"][data-id="profile"]`, 1)
	b.clickOn(`[data-act="sec"][data-id="src"]`, 1)
	if !b.waitFor(sourcesText + `.includes('Switch on the module Sources')`) {
		t.Fatalf("the administration says nothing of the module: %s", b.eval(sourcesText))
	}
	b.clickOn(`[data-act="sec"][data-id="acct"]`, 1)
	b.waitFor(sourcesText + `.includes('Sign out')`)
	b.press("/", "Slash", 191, 0)
	b.typeText("pump")
	b.waitFor(`!!document.getElementById('sres') && !/Searching/.test(document.getElementById('sres').innerText)`)
	if got := b.eval(`String(!!document.querySelector('[data-sources-admin],[data-sources-mine],[data-source-hits],[data-sources-view]'))`); got != "false" {
		t.Errorf("something of the sources shows while the module is off")
	}
}

func quote(s string) string {
	q, _ := json.Marshal(s)
	return string(q)
}
