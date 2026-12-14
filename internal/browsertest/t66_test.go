//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"testing"
)

// The tables of ideas and projects (T-66): an overview shows the pages with fields below its folder as a table per
// folder, an automatic section whose link opens the page, and an idea shows its fields under its title.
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
		await send('PUT', '/api/pages/' + idea.id + '/fields', {category: 'tools', by: 'AB', plus: 5, status: 'open'});
		window.made = start.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the pages for the test were not made")
	}
	b.open(base + "/o/" + b.eval(`window.made`))
	b.ready("Start")
	if !b.waitFor(`(() => { const s = document.querySelector('article.typeset [data-auto="fields"]'); return !!s && s.querySelector('h2')?.textContent.startsWith('Ideen')
		&& [...s.querySelectorAll('[data-fieldtable] td')].map(c => c.textContent).join(' ') === 'Queue tools AB 5 open'; })()`) {
		t.Fatalf("the table of the ideas: %s", b.eval(`(document.querySelector('article.typeset')?.innerText || 'none').slice(-400)`))
	}
	b.shot("idea-table")
	b.clickOn(`article.typeset [data-auto="fields"] [data-fieldtable] a`, 1)
	b.ready("Queue")
	if !b.waitFor(`[...document.querySelectorAll('.workspace-main > header [data-field]')].map(x => x.textContent).join(' | ') === 'Category: tools | By: AB | Plus: 5 | Status: open'`) {
		t.Errorf("the fields under the title: %s", b.eval(`document.querySelector('.workspace-main > header')?.innerText`))
	}
}
