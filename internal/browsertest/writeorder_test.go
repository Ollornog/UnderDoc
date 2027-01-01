//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import "testing"

// Two changes of the same thing reach the server in the order they were made (B-75): the second is not sent while the
// first is on its way. The test holds every write back and lets the newest of those waiting go first, as a network may.
func TestChangesOfTheSameThingArriveInTheirOrder(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/")
	b.ready("")
	team := makeTeam(b)
	b.open(base + "/o/" + team)
	b.ready("Team")
	page := b.eval(`D[keyOf('` + team + `')].kids.map(k => D[k]).find(d => d.n === 'A').sid`)
	b.open(base + "/o/" + page)
	b.ready("A")
	b.eval(`(() => { const was = window.fetch; window.__held = []; window.fetch = (u, o) =>
		o && o.method && o.method !== 'GET' && String(u).startsWith('/api/objects/') ? new Promise((ok, no) => window.__held.push(() => was(u, o).then(ok, no))) : was(u, o);
		return 1; })()`)
	b.eval(`(() => { const k = keyOf('` + page + `'); window.__released = false; (async () => {
		const pause = () => new Promise(r => setTimeout(r, 100));
		renameObject(k, 'First'); renameObject(k, 'Second');
		saveDescription(k, 'first'); saveDescription(k, 'second');
		saveTags(k, ['one']); saveTags(k, ['one', 'two']);
		setAccess(k, 'comment'); setAccess(k, 'read');
		await pause();
		while (window.__held.length) { await window.__held.pop()(); await pause(); }
		window.__released = true; })(); return 1; })()`)
	if !b.waitFor(`window.__released`) {
		t.Fatal("the held writes did not end")
	}
	b.eval(`(() => { window.__server = null; (async () => {
		const p = await (await fetch('/api/doc/` + page + `')).json(), st = await (await fetch('/api/state')).json();
		const find = l => l.reduce((f, n) => f || (n.id === '` + page + `' ? n : find(n.kids || [])), null);
		window.__server = [p.n, p.desc, (p.tags || []).join(','), find(st.collections).access].join('|'); })(); return 1; })()`)
	if !b.waitFor(`window.__server !== null`) {
		t.Fatal("the server did not answer")
	}
	if got := b.eval(`window.__server`); got != "Second|second|one,two|read" {
		t.Errorf("the server keeps what was chosen last, name, description, tags and access: %q", got)
	}
}
