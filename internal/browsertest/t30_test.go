//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"testing"
)

// A data page (T-30): a block that names a CSV file shows its rows as a table in the page, computed when it shows, and
// the page shows below its text who links here as an automatic section, whose link opens that page.
func TestDataPageAndAutomaticSections(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/")
	b.ready("")
	b.openMyFiles()
	b.choose(`[aria-label=Nav3] [data-act="fup"]`, writeTemp(t, "geraete.csv", []byte("Name;Typ\nsw1;Switch\nr1;Router\n")))
	b.filesSettled()
	b.clickOn(probe(b, `[aria-label=Nav3] [data-act="fopen"]`, "geraete.csv"), 1)
	b.ready("geraete.csv")
	file := b.eval(`D[Object.keys(D).find(k => D[k]?.n === 'geraete.csv' && D[k].sid)].sid`)
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const state = await (await fetch('/api/state')).json(), notes = state.collections[0].id;
		const data = await post('/api/pages', {title: 'Geräte', parent: notes});
		const fence = String.fromCharCode(96).repeat(3);
		await post('/api/pages/' + data.id + '/blocks', {after: '', md: fence + 'data\nsource: underdoc:` + file + `\ntitle: Router\nfilter: Typ=Router\n' + fence});
		const other = await post('/api/pages', {title: 'Fall 7', parent: notes});
		await post('/api/pages/' + other.id + '/blocks', {after: '', md: 'Siehe [die Geräte](/o/' + data.id + ').'});
		window.made = data.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the pages for the test were not made")
	}
	page := b.eval(`window.made`)
	b.open(base + "/o/" + page)
	b.ready("Geräte")
	if !b.waitFor(`(() => { const f = document.querySelector('article.typeset [data-datatable]'); return !!f && f.querySelector('figcaption')?.textContent === 'Router'
		&& [...f.querySelectorAll('td')].map(c => c.textContent).join(' ') === 'r1 Router'; })()`) {
		t.Fatalf("the table of the file: %s", b.eval(`document.querySelector('article.typeset')?.innerHTML.slice(0, 800)`))
	}
	if !b.waitFor(`document.querySelector('article.typeset [data-auto="links"] h2')?.textContent.startsWith('Links here') && document.querySelector('[data-auto="links"] a')?.textContent === 'Fall 7'`) {
		t.Fatalf("the automatic section: %s", b.eval(`document.querySelector('article.typeset')?.innerText.slice(-300)`))
	}
	b.shot("data-page")
	b.clickOn(`article.typeset [data-auto="links"] a`, 1)
	b.ready("Fall 7")
	// The file names the page that reads it as a data table (T-29).
	b.open(base + "/o/" + file)
	if !b.waitFor(`document.querySelector('[data-file-used]')?.textContent.includes('Geräte')`) {
		t.Errorf("the file does not name the page that uses it: %s", b.eval(`document.querySelector('[data-file-used]')?.outerHTML`))
	}
}
