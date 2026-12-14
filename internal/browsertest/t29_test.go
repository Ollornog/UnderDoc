//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strings"
	"testing"
)

// Navigation for people (T-29): a folder shows its overview on top, the path above a page links each place above it,
// and the contents beside a page mark the section the reader is in, sub sections indented.
func TestNavigationForPeople(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	long := strings.Repeat("Ein Satz, der Platz braucht, damit die Seite rollt. ", 60)
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, send = async (m, u, v) => (await fetch(u, {method: m, headers: json, body: JSON.stringify(v)})).json();
		const post = (u, v) => send('POST', u, v);
		const team = await post('/api/collections', {title: 'Team'});
		const folder = await post('/api/folders', {title: 'Projekte', parent: team.id});
		const overview = await post('/api/pages', {title: 'Alle Projekte', parent: folder.id, kind: 'overview'});
		await send('PUT', '/api/objects/' + overview.id + '/description', {description: 'Was wir bauen.'});
		await post('/api/pages/' + overview.id + '/blocks', {after: '', md: 'Hier stehen alle Projekte.'});
		const tower = await post('/api/pages', {title: 'Turm', parent: folder.id});
		let after = '';
		for (const md of ['## Planung', '` + long + `', '## Bau', '### Fundament', '` + long + `', '## Abnahme', '` + long + `']) {
			after = (await post('/api/pages/' + tower.id + '/blocks', {after, md})).id;
		}
		await send('PUT', '/api/objects/' + tower.id + '/view', {contents: 'side'});
		window.made = [folder.id, tower.id];
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the pages for the test were not made")
	}
	folder, tower := b.eval(`window.made[0]`), b.eval(`window.made[1]`)

	b.open(base + "/o/" + folder)
	b.ready("Projekte")
	if !b.waitFor(`(() => { const o = document.querySelector('article.typeset [data-overview]'); return !!o && o.innerText.includes('Hier stehen alle Projekte.')
		&& o.innerText.includes('Was wir bauen.') && !!o.querySelector('a[data-act="open"]'); })()`) {
		t.Fatalf("the overview on top of the folder: %s", b.eval(`document.querySelector('article.typeset')?.innerText.slice(0, 400)`))
	}
	if got := b.eval(`(() => { const t = document.querySelector('article.typeset').innerText; return t.indexOf('Hier stehen') < t.indexOf('Turm'); })()`); got != "true" {
		t.Errorf("the overview is not above what lies in the folder")
	}
	b.shot("folder-overview")

	b.open(base + "/o/" + tower)
	b.ready("Turm")
	if got := b.eval(`[...document.querySelectorAll('[data-win="0"] .breadcrumb a[data-crumb]')].map(a => a.textContent).join(' › ')`); got != "Team › Projekte" {
		t.Errorf("the path links its places: %q", got)
	}
	if got := b.eval(`[...document.querySelectorAll('.toc[data-reading="0"] a')].map(a => (a.dataset.level || '2') + a.textContent).join(' ')`); got != "2Planung 2Bau 3Fundament 2Abnahme" {
		t.Errorf("the contents with their levels: %q", got)
	}
	mark := `[...document.querySelectorAll('.toc[data-reading="0"] a[aria-current="true"]')].map(a => a.textContent).join()`
	if !b.waitFor(mark + ` === 'Planung'`) {
		t.Errorf("at the top the first section is marked: %q", b.eval(mark))
	}
	b.eval(`document.getElementById([...document.querySelectorAll('.toc[data-reading="0"] a')].find(a => a.textContent === 'Abnahme').dataset.id).scrollIntoView({block: 'start'})`)
	if !b.waitFor(mark + ` === 'Abnahme'`) {
		t.Errorf("scrolled to the last section, the mark: %q", b.eval(mark))
	}
	b.shot("reading-mark")
	b.eval(`render()`)
	if got := b.eval(mark); got != "Abnahme" {
		t.Errorf("a redraw loses the mark: %q", got)
	}
	b.clickOn(`[data-win="0"] .breadcrumb li:last-child a[data-crumb]`, 1)
	b.ready("Projekte")
}
