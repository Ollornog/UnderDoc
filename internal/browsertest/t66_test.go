//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"testing"
)

// The tables of ideas and projects (T-66, B-19): an overview shows no table until its field lists turns it on in its
// settings; then the pages below its folder as a table per folder, an automatic section whose link opens the page, plus
// as how many back an idea, each once, and who; and an idea shows its fields under its title.
func TestIdeaTableOnTheOverview(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/")
	b.ready("")
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, send = async (m, u, v) => (await fetch(u, {method: m, headers: json, body: JSON.stringify(v)})).json();
		const state = await (await fetch('/api/state')).json(), notes = state.collections[0].id;
		const start = await send('POST', '/api/pages', {title: 'Start', parent: notes, kind: 'overview'});
		await send('POST', '/api/pages/' + start.id + '/blocks', {after: '', md: 'Where it starts.'});
		const ideas = await send('POST', '/api/folders', {title: 'Ideen', parent: notes});
		const idea = await send('POST', '/api/pages', {title: 'Queue', parent: ideas.id});
		await send('POST', '/api/pages/' + idea.id + '/blocks', {after: '', md: 'A better queue.'});
		await send('PUT', '/api/pages/' + idea.id + '/fields', {category: 'tools', by: 'AB', plus: ['AB', 'CD', 'ab'], status: 'open'});
		window.made = start.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the pages for the test were not made")
	}
	b.open(base + "/o/" + b.eval(`window.made`))
	b.ready("Start")
	if !b.waitFor(`!!document.querySelector('article.typeset') && document.querySelector('article.typeset').innerText.includes('Where it starts.')`) {
		t.Fatalf("the start page: %s", b.eval(`document.querySelector('.workspace-main')?.innerText`))
	}
	if got := b.eval(`String(document.querySelectorAll('article.typeset [data-auto="fields"]').length)`); got != "0" {
		t.Errorf("an overview without lists shows %s tables", got)
	}
	// Turned on in its settings.
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	b.typeInto(`[data-fieldin="lists"]`, "here")
	b.typeInto(`[data-fieldin="lists_sort"]`, "-plus, title")
	b.pressOn(`[data-fieldsave]`)
	if !b.waitFor(`(() => { const s = document.querySelector('article.typeset [data-auto="fields"]'); return !!s && s.querySelector('h2')?.textContent.startsWith('Ideen')
		&& [...s.querySelectorAll('[data-fieldtable] td')].map(c => c.textContent).join(' ') === 'Queue tools AB 2 (AB, CD) open'; })()`) {
		t.Fatalf("the table of the ideas: %s", b.eval(`(document.querySelector('article.typeset')?.innerText || 'none').slice(-400)`))
	}
	b.shot("idea-table")
	b.clickOn(`article.typeset [data-auto="fields"] [data-fieldtable] a`, 1)
	b.ready("Queue")
	if !b.waitFor(`[...document.querySelectorAll('.workspace-main > header [data-field]')].map(x => x.textContent).join(' | ') === 'Category: tools | By: AB | Plus: 2 (AB, CD) | Status: open'`) {
		t.Errorf("the fields under the title: %s", b.eval(`document.querySelector('.workspace-main > header')?.innerText`))
	}
	// A page of no kind has no field lists in its settings.
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	if got := b.eval(`String(!!document.querySelector('[data-fieldin="lists"]')) + ' ' + String(!!document.querySelector('[data-fieldin="plus"]'))`); got != "false true" {
		t.Errorf("the fields in the settings of an idea: %s", got)
	}
}
