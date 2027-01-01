//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strings"
	"testing"
)

// factPairs is every name and value of the details panel, and lacksFacts tells what a page that links to "Rates" misses
// there: the link, the creation date or the date of the last change.
const (
	factPairs  = `[...document.querySelectorAll('[data-facts] dt')].map(dt => (dt.innerText + ' ' + dt.nextElementSibling.innerText).trim()).join(' | ')`
	lacksFacts = `(() => { const p = ' | ' + ` + factPairs + ` + ' |';
		return [['link', p.includes(' | Internal Rates |')], ['created', / \| Created \w/.test(p)], ['changed', / \| Changed \w/.test(p)]]
			.filter(x => !x[1]).map(x => x[0]).join(' '); })()`
)

// A page of every kind lists what it links to and says when it was made and changed (B-51), also a register with the
// table of its pages.
func TestTheFactsOfEveryKindOfPageListLinksAndDates(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	rates := makePage(b, "Rates", "Nothing here.")
	for _, kind := range []string{"", "overview", "register", "record", "plan", "source", "reference", "agent-notes", "how-to", "explanation", "tutorial"} {
		title := "Kind x" + kind
		page := makePage(b, title, "See [rates](/o/"+rates+").")
		b.eval(`window.set = null; fetch('/api/pages/` + page + `/kind', {method: 'PUT', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({kind: '` + kind + `'})}).then(r => window.set = r.status)`)
		if !b.waitFor(`window.set === 200`) {
			t.Fatalf("the kind %q was not set: %s", kind, b.eval(`String(window.set)`))
		}
		b.open(base + "/o/" + page)
		b.ready(title)
		openGear(b)
		if !b.waitFor(lacksFacts + ` === ''`) {
			t.Errorf("a page of kind %q lacks %s: %s", kind, b.eval(lacksFacts), b.eval(factPairs))
		}
	}
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, send = async (m, u, v) => (await fetch(u, {method: m, headers: json, body: JSON.stringify(v)})).json();
		const team = await send('POST', '/api/collections', {title: 'Suppliers team'});
		const folder = await send('POST', '/api/folders', {title: 'Suppliers folder', parent: team.id});
		const register = await send('POST', '/api/pages', {title: 'Suppliers', parent: folder.id, kind: 'register'});
		const record = await send('POST', '/api/pages', {title: 'Acme', parent: folder.id, kind: 'record'});
		await send('PUT', '/api/pages/' + record.id + '/fields', {category: 'tools', status: 'open'});
		await send('POST', '/api/pages/' + register.id + '/blocks', {after: '', md: 'All suppliers, see [rates](/o/` + rates + `).'});
		await send('PUT', '/api/pages/' + register.id + '/fields', {lists: 'here'});
		window.made = register.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the register was not made")
	}
	register := b.eval(`window.made`)
	b.open(base + "/o/" + register)
	b.ready("Suppliers")
	if !b.waitFor(`!!document.querySelector('article.typeset [data-auto="fields"] [data-fieldtable]')`) {
		t.Fatal("the table of the register")
	}
	openGear(b)
	if !b.waitFor(lacksFacts + ` === ''`) {
		t.Errorf("the register with a table lacks %s: %s", b.eval(lacksFacts), b.eval(factPairs))
	}
}

// The details opened while a page is still on its way fill in by themselves once it has come (B-51): a large register
// takes a while.
func TestTheFactsFillInWhenASlowPageArrives(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	rates := makePage(b, "Rates", "Nothing here.")
	page := makePage(b, "Slow register", "See [rates](/o/"+rates+").")
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.eval(`(() => {
		const real = window.fetch.bind(window), gate = new Promise(done => window.release = done);
		window.fetch = async (u, o) => { if (String(u).includes('/api/doc/` + page + `')) await gate; return real(u, o); };
		openDoc('` + page + `'); render();
	})()`)
	if !b.waitFor(`D['` + page + `'].loading === true && !!document.querySelector('[data-act="gear"]')`) {
		t.Fatal("the slow page was not opened")
	}
	openGear(b)
	if got := b.eval(lacksFacts); got != "link created changed" {
		t.Fatalf("while the page is on its way the panel lacks %q: %s", got, b.eval(factPairs))
	}
	// Meanwhile the panel says that more is coming: it is busy and shows the skeleton of what is on its way.
	state := `(() => { const f = document.querySelector('aside[data-drawer] [data-facts]'), s = f.querySelector('[data-facts-loading]');
		return [f.getAttribute('aria-busy'), s ? s.querySelectorAll('.skeleton').length : 0,
			s ? [...s.querySelectorAll('.skeleton')].every(x => x.getBoundingClientRect().height > 0) : false].join(' '); })()`
	if got := b.eval(state); got != "true 3 true" {
		t.Errorf("the loading state of the panel: %s", got)
	}
	// Who sees the page comes with it: until then the panel does not say it.
	seenBy := `document.querySelector('aside[data-drawer] [data-facts] [data-seen-by]')?.textContent || ''`
	if got := b.eval(seenBy); got != "" {
		t.Errorf("who sees the page on its way: %q", got)
	}
	b.shot("facts-loading")
	if got := b.eval(`document.querySelector('[data-win="0"] footer').innerText`); strings.Contains(got, "undefined") {
		t.Errorf("the status line of the page on its way: %q", got)
	}
	b.eval(`window.release()`)
	if !b.waitFor(lacksFacts + ` === ''`) {
		t.Errorf("after the page has come the panel lacks %s: %s", b.eval(lacksFacts), b.eval(factPairs))
	}
	if got := b.eval(seenBy); got == "" {
		t.Error("the loaded page does not say who sees it")
	}
	if got := b.eval(state); got != " 0 false" {
		t.Errorf("the panel of the loaded page still waits: %q", got)
	}
}
