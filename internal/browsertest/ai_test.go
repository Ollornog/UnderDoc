//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/ai/aitest"
	"github.com/Ollornog/UnderDoc/internal/connector"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/vault"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// The answer of AI in the search (T-113, docs/ai.md), against the test model of the tests, never a real API.

func setupWithAI(t *testing.T, modules string) (*browser, string, *aitest.Server) {
	t.Helper()
	model := aitest.New(t)
	// The test model listens on loopback, which the operator has to let the gateway reach, port and all (T-99).
	targets, err := connector.ParseTargets(strings.TrimSuffix(strings.TrimPrefix(model.URL(), "http://"), "/v1"))
	if err != nil {
		t.Fatal(err)
	}
	connector.SetTargets(targets)
	t.Cleanup(func() { connector.SetTargets(connector.Targets{}) })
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
	b, base := setupWith(t, web.Options{DevUI: true, DB: database, Vault: keys, Modules: policy, GateClient: gateWithRole(t, "ops")}, nil)
	return b, base, model
}

// await reads an expression that gives a promise, once it is settled.
func (b *browser) await(expression string) string {
	b.t.Helper()
	var result struct {
		Result           struct{ Value any }
		ExceptionDetails *struct{ Text string }
	}
	b.call("Runtime.evaluate", map[string]any{"expression": expression, "awaitPromise": true, "returnByValue": true}, &result)
	if result.ExceptionDetails != nil {
		b.t.Fatalf("%s: %s", expression, result.ExceptionDetails.Text)
	}
	return fmt.Sprint(result.Result.Value)
}

// aiPage makes a space with a page about the pump, through the API as the person in the browser, and sets the test
// model up as the administrator, if model is given.
func aiPage(b *browser, model *aitest.Server) string {
	b.t.Helper()
	setup := ""
	if model != nil {
		setup = `const f = new URLSearchParams({url: ` + quote(model.URL()) + `, model: 'test-model', key: '', timeout_s: '10', max_tokens: '400', per_person_hour: '30', per_tenant_day: '1000'});
		const saved = await fetch('/admin/ai', {method: 'POST', body: f});
		if (!saved.ok) return 'setup ' + saved.status;`
	}
	got := b.await(`(async () => {
		const j = async (m, u, body) => { const r = await fetch(u, {method: m, headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)}); return r.status === 204 ? {} : r.json(); };
		const team = await j('POST', '/api/collections', {title: 'Team'});
		const page = await j('POST', '/api/pages', {title: 'Pump manual', parent: team.id});
		await j('POST', '/api/pages/' + page.id + '/blocks', {after: '', md: 'The pump is red.'});
		` + setup + `
		return page.id;
	})()`)
	if strings.Contains(got, " ") || got == "" {
		b.t.Fatalf("making the page: %s", got)
	}
	return got
}

func (b *browser) searchFor(q string) {
	b.t.Helper()
	b.press("/", "Slash", 191, 0)
	b.typeText(q)
	b.waitFor(`!!document.getElementById('sres') && !/Searching/.test(document.getElementById('sres').innerText)`)
}

const aiText = `(document.querySelector('[data-ai-view]')?.innerText || '')`

// A person asks the AI below the hits of a search: nothing is asked before the button, the answer is text, even where
// the model sends markup, and its source opens the page.
func TestAIAnswersInTheSearch(t *testing.T) {
	b, base, model := setupWithAI(t, "documents,ai")
	model.Reply = func(aitest.Request) (int, string) {
		return http.StatusOK, `The pump is red [1]. <img src=x onerror="window.injected=1" data-injected>`
	}
	b.open(base + "/")
	b.ready("")
	page := aiPage(b, model)
	b.open(base + "/")
	b.ready("")
	b.searchFor("pump")
	if !b.waitFor(`!!document.querySelector('[data-ai-answer] [data-ai-ask]')`) {
		t.Fatalf("no button to ask: %s", b.eval(`document.getElementById('sres')?.innerText || 'none'`))
	}
	if n := len(model.Requests()); n != 0 {
		t.Fatalf("%d questions went to the model before the button", n)
	}
	b.clickOn(`[data-ai-answer] [data-ai-ask]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-ai-text]')`) {
		t.Fatalf("no answer: %s", b.eval(aiText))
	}
	if got := b.eval(`document.querySelector('[data-ai-text]').textContent`); !strings.HasPrefix(got, "The pump is red [1]. <img") {
		t.Errorf("the answer: %q", got)
	}
	if got := b.eval(`String(!!document.querySelector('[data-ai-view] img, [data-injected]') || !!window.injected)`); got != "false" {
		t.Error("the markup of the model became part of the page")
	}
	if got := b.eval(`[...document.querySelectorAll('[data-ai-sources] button')].map(x => x.dataset.sid + ' ' + x.textContent).join('|')`); got != page+" [1] Pump manual · cited" {
		t.Errorf("the sources: %q", got)
	}
	if n := len(model.Requests()); n != 1 {
		t.Errorf("%d questions went to the model for one press", n)
	}
	b.clickOn(`[data-ai-sources] button`, 1)
	b.ready("Pump manual")
}

// Without a model the search shows nothing of AI, and off the module has neither its script nor a placeholder.
func TestAIWithoutAModelShowsNothing(t *testing.T) {
	for _, modules := range []string{"documents,ai", "documents,ai:off"} {
		t.Run(modules, func(t *testing.T) {
			b, base, model := setupWithAI(t, modules)
			b.open(base + "/")
			b.ready("")
			aiPage(b, nil)
			b.open(base + "/")
			b.ready("")
			b.searchFor("pump")
			b.waitFor(`document.getElementById('sres').innerText.includes('Pump manual')`)
			// Give the check of /api/ai its turn.
			b.await(`fetch('/api/ai').then(() => new Promise(done => setTimeout(() => done('ok'), 50)))`)
			if got := b.eval(`String(!!document.querySelector('[data-ai-ask], [data-ai-view]'))`); got != "false" {
				t.Errorf("something of AI shows: %s", b.eval(aiText))
			}
			if modules == "documents,ai:off" {
				// Off, the script of the module is not in the page at all (ADR-38), so the search has no place for it.
				if got := b.eval(`String(!!document.querySelector('[data-ai-answer], script[src*="/assets/m/ai/"]') || typeof UDAI !== 'undefined')`); got != "false" {
					t.Error("off, the script of AI is loaded or the search draws its place")
				}
			}
			if n := len(model.Requests()); n != 0 {
				t.Errorf("%d questions went to a model", n)
			}
		})
	}
}

// A search without hits offers to ask the AI for other searches (T-64); of what it suggests only what finds something
// comes back, each a button that searches it.
func TestAISuggestsOtherSearches(t *testing.T) {
	b, base, model := setupWithAI(t, "documents,ai")
	model.Reply = func(aitest.Request) (int, string) { return http.StatusOK, "pump\nzzyzx nowhere" }
	b.open(base + "/")
	b.ready("")
	aiPage(b, model)
	b.open(base + "/")
	b.ready("")
	b.searchFor("pumpe")
	if !b.waitFor(`!!document.querySelector('[data-ai-answer][data-ai-none] [data-ai-ask]')`) {
		t.Fatalf("no button for other searches: %s", b.eval(`document.getElementById('sres')?.innerText || 'none'`))
	}
	if n := len(model.Requests()); n != 0 {
		t.Fatalf("%d requests before the button", n)
	}
	b.clickOn(`[data-ai-answer] [data-ai-ask]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-ai-suggestions] button')`) {
		t.Fatalf("no suggestions: %s", b.eval(aiText))
	}
	if got := b.eval(`[...document.querySelectorAll('[data-ai-suggestions] button')].map(x => x.textContent).join('|')`); got != "pump" {
		t.Errorf("the suggestions: %q", got)
	}
	if req := model.Requests(); len(req) != 1 || !strings.Contains(req[0].Body, "pumpe") || strings.Contains(req[0].Body, "The pump is red") {
		t.Errorf("what went to the model: %+v", req)
	}
	b.clickOn(`[data-ai-suggestions] button`, 1)
	if !b.waitFor(`document.getElementById('sres').innerText.includes('Pump manual')`) {
		t.Errorf("the suggestion does not search: %s", b.eval(`document.getElementById('sres')?.innerText || 'none'`))
	}
}
