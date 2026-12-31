//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"testing"
)

// TestNetworkPlanOfSeveralSites (T-78): a plan of the devices of an export shows an overview and a view per site, the
// picked one stays through a redraw, and each diagram is saved as SVG and as PNG.
func TestNetworkPlanOfSeveralSites(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/")
	b.ready("")
	b.openMyFiles()
	b.choose(`[aria-label=Nav3] [data-act="fup"]`, writeTemp(t, "devices.json", []byte(`{"format": "underdoc-devices/1", "devices": [
		{"name": "fw-north", "interfaces": [{"name": "lan", "alias": "office", "ip": "192.0.2.1/24"}], "vpn": [{"name": "north-south", "peer": "fw-south"}]},
		{"name": "fw-south", "interfaces": [{"name": "lan", "alias": "shop", "ip": "198.51.100.1/24"}]}]}`)))
	b.filesSettled()
	b.choose(`[aria-label=Nav3] [data-act="fup"]`, writeTemp(t, "ist.yaml", []byte("device_export: devices.json\ndevices: [fw-north, fw-south]\n")))
	b.filesSettled()
	b.clickOn(probe(b, `[aria-label=Nav3] [data-act="fopen"]`, "ist.yaml"), 1)
	b.ready("ist.yaml")
	plan := b.eval(`D[Object.keys(D).find(k => D[k]?.n === 'ist.yaml' && D[k].sid)].sid`)
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, send = async (m, u, v) => (await fetch(u, {method: m, headers: json, body: JSON.stringify(v)})).json();
		const state = await (await fetch('/api/state')).json();
		const page = await send('POST', '/api/pages', {title: 'Netz', parent: state.collections[0].id});
		await send('PUT', '/api/pages/' + page.id + '/fields', {netplan: 'underdoc:` + plan + `'});
		window.made = page.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the page for the test was not made")
	}
	b.open(base + "/o/" + b.eval(`window.made`))
	b.ready("Netz")

	section := `document.querySelector('article.typeset [data-auto="netplan"]')`
	// shown names the picked view and whether its diagram is drawn.
	shown := `(() => { const s = ` + section + `; if (!s) return ''; const p = [...s.querySelectorAll('[data-netpanel]')].filter(p => !p.hidden);
		const img = p[0]?.querySelector('figure[data-netdiagram] img[data-diagram]');
		return p.length + ' ' + s.querySelector('[data-netpick][aria-pressed="true"]')?.textContent + ' ' + (img?.naturalWidth > 0) + ' ' + [...p[0].querySelectorAll('[data-nettable]')].map(t => t.dataset.nettable).join(','); })()`
	want := func(state string) {
		t.Helper()
		if !b.waitFor(shown + ` === '` + state + `'`) {
			t.Fatalf("the view is %q, want %q: %s", b.eval(shown), state, b.eval(`[...`+section+`.querySelectorAll('[data-netpanel]:not([hidden]) figure[data-netdiagram]')].map(f => f.innerHTML.replace(/src="[^"]*"/, 'src').slice(0, 500)).join()`))
		}
	}
	want("1 Overview true sites,tunnels")
	b.clickOn(`[data-netpick="2"]`, 1)
	want("1 fw-south true sites,nets,boxes,tunnels")
	b.eval(`(() => { render(); return 1; })()`)
	want("1 fw-south true sites,nets,boxes,tunnels")

	// What a button saves is caught where it leaves the page.
	b.eval(`(() => { window.saved = []; const make = URL.createObjectURL; URL.createObjectURL = (x) => { window.blob = x; return make(x); };
		HTMLAnchorElement.prototype.click = function () { window.saved.push({name: this.download, href: this.href}); }; return 1; })()`)
	panel := `[data-netpanel="2"] `
	b.clickOn(panel+`[data-save="svg"]`, 1)
	if !b.waitFor(`window.saved.length === 1`) {
		t.Fatal("no SVG was saved")
	}
	if got := b.eval(`(() => { const s = window.saved[0], svg = decodeURIComponent(s.href.slice(s.href.indexOf(',') + 1)); return s.name + ' ' + svg.startsWith('<svg') + ' ' + svg.includes('shop'); })()`); got != "network-plan-fw-south.svg true true" {
		t.Errorf("the SVG: %q", got)
	}
	b.clickOn(panel+`[data-save="png"]`, 1)
	if !b.waitFor(`window.saved.length === 2`) {
		t.Fatalf("no PNG was saved: %s", b.eval(`document.querySelector('`+panel+`[data-save="png"]')?.textContent`))
	}
	b.eval(`window.got = null; (async () => { const bytes = new Uint8Array(await window.blob.arrayBuffer()); const bitmap = await createImageBitmap(window.blob);
		window.got = window.saved[1].name + ' ' + String.fromCharCode(...bytes.slice(1, 4)) + ' ' + (bitmap.width > 100) + ' ' + (bitmap.height > 50); })()`)
	if !b.waitFor(`!!window.got`) || b.eval(`window.got`) != "network-plan-fw-south.png PNG true true" {
		t.Errorf("the PNG: %q", b.eval(`String(window.got)`))
	}
	b.shot("network-plan-sites")
}
