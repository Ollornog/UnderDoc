//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"testing"
)

// The cases of a person on the page of the person (T-200): the section names the short name it looks for under its
// heading and lists the cases that name it or link the page, the last first, with status and description; in German
// with the words of the team wiki.
func TestCasesOfAPerson(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/")
	b.ready("")
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'};
		const post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const put = async (u, v) => (await fetch(u, {method: 'PUT', headers: json, body: JSON.stringify(v)})).json();
		const team = await post('/api/collections', {title: 'Team'});
		const page = async (title, parent, md) => {
			const p = await post('/api/pages', {title, parent});
			await post('/api/pages/' + p.id + '/blocks', {after: '', md});
			return p.id;
		};
		const person = await page('Anna Beispiel', team.id, 'Short name ABCD.');
		const cases = await page('Cases', team.id, 'All cases.');
		const pump = await page('Pump', cases, 'ABCD changed the seal.');
		await put('/api/pages/' + pump + '/fields', {status: 'done'});
		await page('Word part', cases, 'XABCD and ÄABCD.');
		await page('Door', cases, 'For [Anna](/o/' + person + ').');
		await put('/api/pages/' + person + '/fields', {participants: {code: 'ABCD', cases: 'underdoc:' + cases, depth: 1}});
		window.made = {person};
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the pages for the test were not made")
	}
	person := b.eval(`window.made.person`)
	section := `[...document.querySelectorAll('[data-auto="participants"] li')].map(n => n.textContent.trim()).join(' / ')`
	heading := `(document.querySelector('[data-auto="participants"] h2')?.textContent || '')`
	intro := `(document.querySelector('[data-auto="participants"] p')?.textContent || '')`

	clean(t, "the person", b.open(base+"/o/"+person))
	b.ready("Anna Beispiel")
	if !b.waitFor(heading + `.startsWith('Cases with participation') && ` + intro + ` === 'Case pages that name the short name ABCD or link this page.' && ` +
		section + ` === 'Door / Pump done'`) {
		t.Fatalf("the section: %q %q %q", b.eval(heading), b.eval(intro), b.eval(section))
	}
	b.shot("t200-person")

	speakGerman(b)
	clean(t, "the person in German", b.open(base+"/o/"+person))
	b.ready("Anna Beispiel")
	if !b.waitFor(heading + `.startsWith('Vorgänge mit Beteiligung') && ` + intro + ` === 'Vorgangsseiten, die das Kürzel ABCD nennen oder diese Seite verlinken.'`) {
		t.Fatalf("in German: %q %q", b.eval(heading), b.eval(intro))
	}
}
