//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"testing"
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
	b.openSettings()
	b.typeInto(`[data-fieldin="status"]`, "active")
	b.typeInto(`[data-fieldin="netplan"]`, "underdoc:"+actual)
	b.typeInto(`[data-fieldin="netplan_target"]`, "underdoc:"+target)
	b.clickOn(`[data-fieldsave]`, 1)
	if !b.waitFor(`document.querySelector('.workspace-main > header [data-field="status"]')?.textContent === 'Status: active'`) {
		t.Fatalf("the fields under the title: %s", b.eval(`document.querySelector('.workspace-main > header')?.innerText`))
	}
	if !b.waitFor(`(() => { const s = document.querySelector('article.typeset [data-auto="netplan"]'); return !!s && s.querySelector('h2')?.textContent.startsWith('Network plan')
		&& !!s.querySelector('figure[data-mermaid] img[data-diagram]') && s.querySelector('figure[data-mermaid] img[data-diagram]').naturalWidth > 0
		&& s.querySelector('tr[data-change="changed"] td')?.textContent === '~ changed' && s.querySelector('tr[data-change="removed"] td')?.textContent === '− removed'
		&& s.querySelector('tr[data-change="changed"] s')?.textContent === '192.0.2.1'; })()`) {
		t.Fatalf("the section of the plan: %s", b.eval(`(document.querySelector('article.typeset [data-auto="netplan"]')?.innerText || 'none').slice(0, 600)`))
	}
	b.shot("network-plan")
}
