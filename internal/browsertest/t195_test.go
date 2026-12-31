//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"testing"
)

// Cases on the page of their customer (T-195): the customer shows the cases that name it in a section of its own, the
// last first, with status and description; a field saved in the settings of a case keeps its reference; the overview of
// all cases lists them in a table with the customer.
func TestCasesOnTheirCustomer(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/")
	b.ready("")
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'};
		const post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const put = async (u, v) => (await fetch(u, {method: 'PUT', headers: json, body: JSON.stringify(v)})).json();
		const team = await post('/api/collections', {title: 'Team'});
		const page = async (title, md) => {
			const p = await post('/api/pages', {title, parent: team.id});
			await post('/api/pages/' + p.id + '/blocks', {after: '', md});
			return p.id;
		};
		const alpha = await page('Alpha pool', 'A client.');
		const one = await page('Case one', 'Text.');
		const two = await page('Case two', 'Text.');
		await put('/api/pages/' + one + '/fields', {status: 'open', refs: [{key: 'customer', to: alpha, name: 'alpha-pool'}]});
		await put('/api/pages/' + two + '/fields', {status: 'open', refs: [{key: 'customer', to: alpha, name: 'alpha-pool'}]});
		const all = await page('All cases', '` + "```data\\nsource: pages\\nfilter: customer\\ncolumns: title, customer, status\\nsort: -place\\n```" + `');
		window.made = {alpha, one, two, all};
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the pages for the test were not made")
	}
	id := func(name string) string { return b.eval(`window.made.` + name) }
	alpha, one, all := id("alpha"), id("one"), id("all")
	section := `[...document.querySelectorAll('[data-auto="named"] li')].map(n => n.textContent.trim()).join(' / ')`
	heading := `(document.querySelector('[data-auto="named"] h2')?.textContent || '')`

	clean(t, "the customer", b.open(base+"/o/"+alpha))
	b.ready("Alpha pool")
	if !b.waitFor(heading + `.startsWith('Pages that name this as customer') && ` + section + ` === 'Case two open / Case one open'`) {
		t.Fatalf("the section: %q %q", b.eval(heading), b.eval(section))
	}
	b.shot("t195-customer")

	// A field saved in the settings of a case keeps what it names.
	clean(t, "a case", b.open(base+"/o/"+one))
	b.ready("Case one")
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	b.eval(`(() => { document.querySelector('[data-fieldin="status"]').value = ''; return 1; })()`)
	b.typeInto(`[data-fieldin="status"]`, "done")
	b.pressOn(`[data-fieldsave]`)
	if !b.waitFor(`document.querySelector('.workspace-main > header [data-field="status"]')?.textContent === 'Status: done'`) {
		t.Fatalf("the status was not saved: %s", b.eval(`document.querySelector('.workspace-main > header')?.innerText`))
	}
	clean(t, "the customer again", b.open(base+"/o/"+alpha))
	b.ready("Alpha pool")
	if !b.waitFor(section + ` === 'Case two open / Case one done'`) {
		t.Fatalf("the section after the save: %q", b.eval(section))
	}

	// The overview of all cases: a table with the customer, the last first.
	clean(t, "all cases", b.open(base+"/o/"+all))
	b.ready("All cases")
	rows := `[...document.querySelectorAll('figure[data-datatable] tbody tr')].map(r => [...r.cells].map(c => c.textContent).join('|')).join(' / ')`
	if !b.waitFor(rows + ` === 'Case two|Alpha pool|open / Case one|Alpha pool|done'`) {
		t.Fatalf("the table: %q", b.eval(rows))
	}
}
