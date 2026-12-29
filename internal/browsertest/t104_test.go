//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strconv"
	"strings"
	"testing"
)

// TestTheWorkspaceOfVariantA (T-104): the workspace as variant A of the mockups of T-5, which the maintainer chose. What
// A shares with what was built before has its tests already: collections stacked in nav3 and kept open with a double
// click (TestNav2ShowsWhatIsKeptOpen, TestClickOpensDoubleClickUnfolds), favourites at the top of nav2 and the gear with
// width and contents (TestTheGearKeepsWidthAndContents). Here the rest: an entry with up to 8 children opens by itself,
// one with more stays closed and says how many wait inside, the hint under the stack names the rule, and whoever may
// only read a page tries another width without storing it.
func TestTheWorkspaceOfVariantA(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const c = await post('/api/collections', {title: 'Stack'});
		const few = await post('/api/pages', {title: 'Few', parent: c.id});
		for (let i = 0; i < 2; i++) await post('/api/pages', {title: 'Few ' + i, parent: few.id});
		const many = await post('/api/pages', {title: 'Many', parent: c.id});
		for (let i = 0; i < 9; i++) await post('/api/pages', {title: 'Many ' + i, parent: many.id});
		await fetch('/api/objects/' + c.id + '/access', {method: 'POST', headers: json, body: JSON.stringify({access: 'read'})});
		window.made = [c.id, few.id].join(' ');
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the collection for the test was not made")
	}
	made := strings.Fields(b.eval(`window.made`))
	coll, few := made[0], made[1]
	b.open(base + "/o/" + few)
	b.ready("Few")
	fewRow, manyRow := rowNamed(b, "Few"), rowNamed(b, "Many")
	kids := func(row string) string {
		return b.eval(`String(document.querySelector('` + row + `').parentElement.querySelectorAll(':scope > ul > li').length)`)
	}
	inside := func(row string) string {
		return b.eval(`(n => n ? n.textContent + '|' + n.title : '-')(document.querySelector('` + row + ` > [data-inside]'))`)
	}
	if got := kids(fewRow) + " " + inside(fewRow); got != "2 -" {
		t.Errorf("up to 8 children open by themselves: %q", got)
	}
	if got := kids(manyRow) + " " + inside(manyRow); got != "0 9|9 inside; more than 8 stay closed until you open them" {
		t.Errorf("more than 8 stay closed and say how many: %q", got)
	}
	// What the reader opens or closes goes before the rule, and then the number is only the number.
	b.clickOn(manyRow+` > [data-act="tog"]`, 1)
	if !b.waitFor(`document.querySelector('`+manyRow+`').parentElement.querySelectorAll(':scope > ul > li').length === 9`) || inside(manyRow) != "-" {
		t.Errorf("opened by the reader: %s %s", kids(manyRow), inside(manyRow))
	}
	b.clickOn(manyRow+` > [data-act="tog"]`, 1)
	if !b.waitFor(`!document.querySelector('`+manyRow+`').parentElement.querySelector(':scope > ul')`) || inside(manyRow) != "9|9 inside" {
		t.Errorf("closed by the reader: %s %s", kids(manyRow), inside(manyRow))
	}
	hint := `[...document.querySelectorAll('[aria-label=Nav3] [data-auto-hint]')].map(n => n.textContent.trim()).join(' / ')`
	if got := b.eval(hint); got != "Lists open by themselves up to 8 children (Settings). A number tells how many wait inside." {
		t.Errorf("the hint under the stack: %q", got)
	}
	// Its icon has the size of the text, not the width of the column.
	if got := b.eval(`(h => h <= 16 ? 'ok' : h + 'px')(document.querySelector('[aria-label=Nav3] [data-auto-hint] svg').getBoundingClientRect().height)`); got != "ok" {
		t.Errorf("the icon of the hint is higher than its line of text: %s", got)
	}

	// Who may change the page stores the width; nothing is only tried.
	gear := `[data-win="0"] [data-act="gear"][aria-label="Document settings"]`
	width := `document.querySelector('[data-win="0"] [data-width]')?.dataset.width + '|' + (document.querySelector('aside[data-drawer] [data-tried]')?.textContent || '-')`
	b.clickOn(gear, 1)
	if !b.waitFor(`!!document.querySelector('aside[data-drawer] [data-act="setw"]')`) {
		t.Fatal("the gear did not open")
	}
	b.watch()
	b.clickOn(`aside[data-drawer] [data-act="setw"][data-id="wide"]`, 1)
	if !b.waitFor(`window.written.some(w => w.endsWith('/view'))`) || b.eval(width) != "wide|-" {
		t.Errorf("the owner stores the width: %s, %s", b.eval(width), b.eval(`window.written.join(', ')`))
	}

	// Who may only read tries another width: the page shows it, the drawer says what is stored, nothing is written,
	// and a new load shows the stored width again.
	b.signInWith("bob", "Bob", "")
	b.open(base + "/o/" + few)
	b.ready("Few")
	b.clickOn(gear, 1)
	if !b.waitFor(`!!document.querySelector('aside[data-drawer] [data-act="setw"][data-id="full"]:not([disabled])')`) {
		t.Fatalf("a reader may try a width: %s", b.eval(`document.querySelector('aside[data-drawer]')?.innerHTML`))
	}
	b.watch()
	b.clickOn(`aside[data-drawer] [data-act="setw"][data-id="full"]`, 1)
	if !b.waitFor(`(` + width + `) === 'full|Trying full, stored: wide'`) {
		t.Errorf("trying a width: %s", b.eval(width))
	}
	if got := b.eval(`document.querySelector('aside[data-drawer] [data-act="setw"][aria-pressed="true"]')?.dataset.id`); got != "full" {
		t.Errorf("the width tried is the one pressed: %q", got)
	}
	b.clickOn(`aside[data-drawer] [data-act="setw"][data-id="wide"]`, 1)
	if !b.waitFor(`(` + width + `) === 'wide|-'`) {
		t.Errorf("back to the stored width: %s", b.eval(width))
	}
	b.clickOn(`aside[data-drawer] [data-act="setw"][data-id="slim"]`, 1)
	if !b.waitFor(`(` + width + `) === 'slim|Trying slim, stored: wide'`) {
		t.Errorf("trying again: %s", b.eval(width))
	}
	if got := b.eval(`String(window.written.length)`); got != "0" {
		t.Errorf("trying writes nothing: %s", b.eval(`window.written.join(', ')`))
	}
	b.open(base + "/o/" + few)
	b.ready("Few")
	if got := b.eval(`document.querySelector('[data-win="0"] [data-width]')?.dataset.width`); got != "wide" {
		t.Errorf("a new load shows the stored width: %q", got)
	}
	if got := b.eval(`String(document.querySelectorAll('[aria-label=Nav2] [data-act="coll"][data-id="` + coll + `"]').length)`); got != strconv.Itoa(1) {
		t.Errorf("the reader sees the collection in nav2: %q", got)
	}
	b.signIn(true)
}
