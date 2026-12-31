//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strings"
	"testing"
	"time"
)

// The network plan of a page (T-65): its fields, set in the settings of the page, name the YAML files of the actual and
// the target plan; the page shows the section with the diagram drawn as an image and the rows of the target marked in
// words, and the fields of an idea under its title.
func TestNetworkPlanSection(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/")
	b.ready("")
	b.openMyFiles()
	b.choose(`[aria-label=Nav3] [data-act="fup"]`, writeTemp(t, "ist.yaml", []byte("standorte:\n  - id: hq\n    name: Head office\n    firewall: {name: fw-hq}\n"+
		"    netze:\n      - {name: office, ip: 192.0.2.0/24, gw: 192.0.2.1}\n      - {name: guests, ip: 198.51.100.0/24}\n")))
	b.filesSettled()
	b.choose(`[aria-label=Nav3] [data-act="fup"]`, writeTemp(t, "soll.yaml", []byte("basis: ist.yaml\nstandorte:\n  - id: hq\n    netze:\n"+
		"      - {name: office, gw: 192.0.2.2}\n      - {name: guests, entfaellt: true}\n")))
	b.filesSettled()
	// Each file opened once, as the data page does (T-30): then the workspace holds its ID.
	id := func(name string) string {
		b.clickOn(probe(b, `[aria-label=Nav3] [data-act="fopen"]`, name), 1)
		b.ready(name)
		return b.eval(`D[Object.keys(D).find(k => D[k]?.n === '` + name + `' && D[k].sid)].sid`)
	}
	actual, target := id("ist.yaml"), id("soll.yaml")
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const state = await (await fetch('/api/state')).json(), notes = state.collections[0].id;
		const page = await post('/api/pages', {title: 'Netz', parent: notes});
		await post('/api/pages/' + page.id + '/blocks', {after: '', md: 'Unser Netz.'});
		window.made = page.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the page for the test was not made")
	}
	page := b.eval(`window.made`)
	b.open(base + "/o/" + page)
	b.ready("Netz")

	// The fields, set in the settings of the page.
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	b.typeInto(`[data-fieldin="status"]`, "active")
	b.typeInto(`[data-fieldin="netplan"]`, "underdoc:"+actual)
	b.typeInto(`[data-fieldin="netplan_target"]`, "underdoc:"+target)
	// Who does what (T-194): the next step is longer than a short field.
	step := "Ask EF: the #2 switch, " + strings.Repeat("then wait ", 10) + "end"
	b.typeInto(`[data-fieldin="owner"]`, "CD")
	b.typeInto(`[data-fieldin="next_step"]`, step)
	// What is typed stays when an answer of the server draws the workspace anew, as the versions of the settings do, also
	// in the field with the focus. Plus names people, apart by commas (B-19).
	b.typeInto(`[data-fieldin="plus"]`, "AB, CD")
	b.drain()
	b.eval(`(() => { window.drawn = false; setTimeout(() => { render(); window.drawn = true; }); return 1; })()`)
	if !b.waitFor(`window.drawn`) {
		t.Errorf("the redraw did not finish")
	}
	typed := "plus=AB, CD status=active owner=CD next_step=" + step + " netplan=underdoc:" + actual + " netplan_target=underdoc:" + target
	if got := b.eval(`[...document.querySelectorAll('[data-fieldin]')].filter(n => n.value).map(n => n.dataset.fieldin + '=' + n.value).join(' ')`); got != typed {
		t.Errorf("a redraw took what was typed: %q", got)
	}
	if got := b.eval(`document.activeElement?.dataset?.fieldin || '-'`); got != "plus" {
		t.Errorf("a redraw took the focus: %q", got)
	}
	if _, errors := b.drain(); len(errors) != 0 {
		t.Errorf("the redraw: %v", errors)
	}
	b.pressOn(`[data-fieldsave]`) // scrolls to it: after the redraw it may be out of view
	if !b.waitFor(`document.querySelector('.workspace-main > header [data-field="status"]')?.textContent === 'Status: active'
		&& document.querySelector('.workspace-main > header [data-field="plus"]')?.textContent === 'Plus: 2 (AB, CD)'
		&& document.querySelector('.workspace-main > header [data-field="owner"]')?.textContent === 'Owner: CD'
		&& document.querySelector('.workspace-main > header [data-field="next_step"]')?.textContent === 'Next step: ` + step + `'`) {
		t.Fatalf("the fields under the title: %s", b.eval(`document.querySelector('.workspace-main > header')?.innerText`))
	}
	if !b.waitFor(`(() => { const s = document.querySelector('article.typeset [data-auto="netplan"]'); return !!s && s.querySelector('h2')?.textContent.startsWith('Network plan')
		&& !!s.querySelector('figure[data-mermaid] img[data-diagram]') && s.querySelector('figure[data-mermaid] img[data-diagram]').naturalWidth > 0
		&& s.querySelector('tr[data-change="changed"] td')?.textContent === '~ changed' && s.querySelector('tr[data-change="removed"] td')?.textContent === '− removed'
		&& s.querySelector('tr[data-change="changed"] s')?.textContent === '192.0.2.1'; })()`) {
		t.Fatalf("the section of the plan: %s", b.eval(`(document.querySelector('article.typeset [data-auto="netplan"]')?.innerText || 'none').slice(0, 600)`))
	}
	b.shot("network-plan")

	// The search terms (T-63): typed apart by commas, kept as a list beside the other fields, and removed by emptying.
	stored := func(terms string) bool {
		t.Helper()
		var result struct{ Result struct{ Value any } }
		b.call("Runtime.evaluate", map[string]any{"expression": `fetch('/api/doc/` + page + `').then((r) => r.json()).then((d) => (d.fields.search_terms || []).join('|') + ' ' + d.fields.status)`,
			"awaitPromise": true, "returnByValue": true}, &result)
		return result.Result.Value == terms+" active"
	}
	keep := func(typed, want string) {
		t.Helper()
		b.eval(`(() => { const x = document.querySelector('[data-fieldin="search_terms"]'); x.value = ''; return 1; })()`)
		b.typeInto(`[data-fieldin="search_terms"]`, typed)
		b.pressOn(`[data-fieldsave]`)
		for deadline := time.Now().Add(evalPatience); !stored(want); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("the search terms %q are not kept as %q", typed, want)
			}
		}
	}
	b.open(base + "/o/" + page)
	b.ready("Netz")
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	keep("Netzplan ,  NWP,", "Netzplan|NWP")
	b.open(base + "/o/" + page)
	b.ready("Netz")
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	if got := b.eval(`document.querySelector('[data-fieldin="search_terms"]')?.value`); got != "Netzplan, NWP" {
		t.Errorf("the search terms in the settings: %q", got)
	}
	keep("", "")
}
