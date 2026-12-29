//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"testing"
)

// TestTheChoiceForLaterReadersInTheRightsDialog: beside the entry for everyone and beside each link, the rights dialog
// shows what is kept for whoever begins to read through it later, in three states, with what the tenant sets named; a
// no is kept and taken back again, and yes is offered only to who sees all of the history (T-91).
func TestTheChoiceForLaterReadersInTheRightsDialog(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.signInWith("bob", "Bob Kern", "")
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.signIn(true)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	team := makeTeam(b)
	b.open(base + "/o/" + team)
	b.ready("Team")
	b.clickOn(rowNamed(b, "A")+` [data-act="open"]`, 1)
	b.ready("A")
	page := b.eval(`location.pathname.split('/').pop()`)
	// Everyone reads the page, with a no for later readers kept on the entry.
	if got := b.eval(`(() => { const x = new XMLHttpRequest(); x.open('PUT', '/api/objects/` + page + `/grants', false); x.setRequestHeader('Content-Type', 'application/json'); x.send(JSON.stringify({kind: 'tenant', who: '', role: 'read', history: false})); return x.status; })()`); got != "204" {
		t.Fatalf("the entry for everyone: %s", got)
	}
	kept := func(path, pick string) string {
		t.Helper()
		return b.eval(`(() => { const x = new XMLHttpRequest(); x.open('GET', '` + path + `', false); x.send(); const j = JSON.parse(x.responseText); const h = (` + pick + `)(j)?.history; return h === undefined ? 'none' : String(h); })()`)
	}
	tenantKept := func() string {
		return kept("/api/objects/"+page+"/rights", `j => j.own.find(g => g.kind === 'tenant')`)
	}
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	b.clickOn(`[data-act="rights"]`, 1)
	if !b.waitFor(`!!document.querySelector('#udrights select[data-tenant-history]')`) {
		t.Fatalf("the entry for everyone shows no choice for later readers: %s", b.eval(`document.getElementById('udrights')?.innerText`))
	}
	if got := b.eval(`(() => { const s = document.querySelector('#udrights select[data-tenant-history]'); return s.value + ' | ' + [...s.options].map(o => o.textContent + (o.disabled ? ' (off)' : '')).join(' / '); })()`); got != "no | Old versions as the tenant sets it (no) / Old versions for later readers / No old versions for later readers" {
		t.Errorf("the choice on the entry: %q", got)
	}
	// Only the entry for everyone carries it: a person granted here shows none.
	b.submit(`#udrights [data-rform="grant"]`, map[string]string{"who": "person:1002", "role": "read"})
	if !b.waitFor(`!!document.querySelector('#udrights [data-grant="person:1002"]')`) {
		t.Fatalf("bob is granted: %s", b.eval(`document.getElementById('udrights').innerText`))
	}
	if got := b.eval(`String(document.querySelectorAll('#udrights select[data-tenant-history]').length)`); got != "1" {
		t.Errorf("choices for later readers on the entries: %s, want only the one for everyone", got)
	}
	// change picks value and waits until the dialog is drawn again from what the server keeps: the select picked is
	// marked, and setting its value is at once, so only a select drawn anew tells that the change went through.
	change := func(selector, value string) {
		t.Helper()
		b.eval(`(() => { const s = document.querySelector('` + selector + `'); s.dataset.picked = '1'; s.value = '` + value + `'; s.dispatchEvent(new Event('change', {bubbles: true})); })()`)
		if !b.waitFor(`(() => { const s = document.querySelector('` + selector + `'); return !!s && !s.dataset.picked; })()`) {
			t.Fatalf("the dialog was not drawn again after %s on %s: %s", value, selector, b.eval(`document.getElementById('udrights')?.innerText`))
		}
	}
	change(`#udrights select[data-tenant-history]`, "tenant")
	if !b.waitFor(`document.querySelector('#udrights select[data-tenant-history]')?.value === 'tenant'`) || tenantKept() != "none" {
		t.Errorf("taken back, the entry keeps %s", tenantKept())
	}
	change(`#udrights select[data-tenant-history]`, "no")
	if !b.waitFor(`document.querySelector('#udrights select[data-tenant-history]')?.value === 'no'`) || tenantKept() != "false" {
		t.Errorf("a no again, the entry keeps %s", tenantKept())
	}
	if got := b.eval(`document.querySelector('#udrights [data-grant="tenant:"] [data-rform="role"] select')?.value`); got != "read" {
		t.Errorf("a choice for later readers changed the role: %s", got)
	}
	// A link: made without a choice it leaves it to the tenant; a no is kept on it.
	b.submit(`#udrights [data-rform="link"]`, map[string]string{"mode": "read"})
	if !b.waitFor(`!!document.querySelector('#udrights [data-links] select[data-link-history]')`) {
		t.Fatalf("the link shows no choice for later readers: %s", b.eval(`document.getElementById('udrights').innerText`))
	}
	linkKept := func() string {
		return kept("/api/links?object="+page, `j => j[0]`)
	}
	if got := b.eval(`document.querySelector('#udrights select[data-link-history]').value`); got != "tenant" || linkKept() != "none" {
		t.Errorf("a new link shows %s and keeps %s, want the tenant's", got, linkKept())
	}
	change(`#udrights select[data-link-history]`, "no")
	if !b.waitFor(`document.querySelector('#udrights select[data-link-history]')?.value === 'no'`) || linkKept() != "false" {
		t.Errorf("a no on the link keeps %s", linkKept())
	}
	b.shot("rights-later-readers")
	change(`#udrights select[data-link-history]`, "tenant")
	if !b.waitFor(`document.querySelector('#udrights select[data-link-history]')?.value === 'tenant'`) || linkKept() != "none" {
		t.Errorf("taken back, the link keeps %s", linkKept())
	}
	b.clickOn(`#udrights [data-ract="close"]`, 1)
	// Who does not see all of the history is not offered yes: with the rights saying so, the option is off.
	b.eval(`(() => { const f = window.fetch; window.fetch = async (u, o) => { const r = await f(u, o);
		if (!/\/rights$/.test(String(u)) || (o && o.method && o.method !== 'GET')) return r;
		const j = await r.clone().json(); j.history = false; j.laterReaders = true; return new Response(JSON.stringify(j), { status: r.status, headers: r.headers }); }; })()`)
	b.clickOn(`[data-act="rights"]`, 1)
	if !b.waitFor(`!!document.querySelector('#udrights select[data-link-history]')`) {
		t.Fatalf("the dialog opens again: %s", b.eval(`document.getElementById('udrights')?.innerText`))
	}
	if got := b.eval(`[...document.querySelector('#udrights select[data-tenant-history]').options].map(o => o.value + (o.disabled ? ' off' : '')).join(',') + ' / ' + document.querySelector('#udrights select[data-tenant-history] option[value=tenant]').textContent`); got != "tenant,yes off,no / Old versions as the tenant sets it (yes)" {
		t.Errorf("without all of the history: %q", got)
	}
}
