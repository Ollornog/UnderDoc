//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/files/pdftest"
)

// The gaps of the browser that MCP showed (T-37): the description of a page is set in the gear and kept by the server,
// and someone who may only read sees no field for it.
func TestDescriptionOfAPage(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const team = await post('/api/collections', {title: 'Team'});
		const page = await post('/api/pages', {title: 'Rack', parent: team.id});
		await post('/api/objects/' + team.id + '/access', {access: 'read'});
		window.made = page.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the page for the test was not made")
	}
	page := b.eval(`window.made`)
	b.open(base + "/o/" + page)
	b.ready("Rack")
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	b.clickOn(`aside[data-drawer] [data-desc]`, 1)
	b.typeText("What sits in the rack.")
	b.press("Enter", "Enter", 13, 0)
	if !b.waitFor(`D[Object.keys(D).find(k => D[k]?.sid === '` + page + `')]?.desc === 'What sits in the rack.'`) {
		t.Fatalf("the description is not kept: %s", b.eval(`document.querySelector('aside[data-drawer]')?.innerText.slice(0, 400)`))
	}
	b.shot("description")
	b.open(base + "/o/" + page)
	b.ready("Rack")
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	if got := b.eval(`document.querySelector('aside[data-drawer] [data-desc]')?.value + ' | ' + document.querySelector('aside[data-drawer] [data-facts]')?.innerText.includes('What sits in the rack.')`); got != "What sits in the rack. | true" {
		t.Errorf("the server keeps it, the facts show it: %q", got)
	}
	b.call("Network.setExtraHTTPHeaders", map[string]any{"headers": map[string]string{"Remote-Auth": "session", "Remote-Kind": "user", "Remote-User": "bob", "Remote-Id": "1002", "Remote-Name": "Bob Kern", "Remote-Email": "bob@example.com", "Remote-Groups": "ops"}}, nil)
	b.open(base + "/o/" + page)
	b.ready("Rack")
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	if got := b.eval(`!!document.querySelector('aside[data-drawer] [data-desc]') + ' | ' + document.querySelector('aside[data-drawer] [data-facts]')?.innerText.includes('What sits in the rack.')`); got != "false | true" {
		t.Errorf("bob, who only reads: %q", got)
	}
}

// A hit in a page of a PDF (#page=31) opens the file at that page: the page is drawn, also beyond the 30 drawn by
// default, and scrolled to the top of the window, not the first.
func TestPDFOpensAtThePageOfAHit(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/")
	b.ready("")
	b.openMyFiles()
	var pages []pdftest.Page
	for i := range 32 {
		pages = append(pages, pdftest.Page{Text: fmt.Sprintf("Page %d of the manual", i+1)})
	}
	b.choose(`[aria-label=Nav3] [data-act="fup"]`, writeTemp(t, "manual.pdf", pdftest.Build(pages)))
	b.uploaded("manual.pdf")
	b.filesSettled()
	b.clickOn(probe(b, `[aria-label=Nav3] [data-act="fopen"]`, "manual.pdf"), 1)
	b.ready("manual.pdf")
	id := b.eval(`D[Object.keys(D).find(k => D[k]?.n === 'manual.pdf' && D[k].sid)].sid`)
	if len(id) != 10 {
		t.Fatalf("the file: %q", id)
	}
	// The address of the hit opens afresh, as a link from elsewhere does: the file is in the address already (T-154), and
	// the same address with an anchor only loads nothing (the workspace goes there itself, anchor_test.go).
	b.open(base + "/")
	b.ready("")
	b.open(base + "/o/" + id + "#page%3D31")
	at := `(() => { const c = document.querySelector('article.typeset [data-pdf] canvas[data-page="31"]'); if (!c) return false;
		const top = c.getBoundingClientRect().top; return top >= 0 && top < innerHeight / 3; })()`
	if !b.waitFor(at) {
		t.Fatalf("page 31 is not at the top: %s; %s", b.eval(`JSON.stringify([...document.querySelectorAll('article.typeset [data-pdf] canvas')].map(c => [c.dataset.page, Math.round(c.getBoundingClientRect().top)]))`), b.eval(`location.href`))
	}
	if got := b.eval(`document.querySelector('article.typeset [data-pdf] canvas[data-page="1"]').getBoundingClientRect().top < 0`); got != "true" {
		t.Errorf("the first page is still in view: %s", got)
	}
	// The address keeps the file and the page of the hit, so a reload or a sent link goes there again (T-95).
	if got, want := b.eval(`location.pathname + location.hash`), "/o/"+id+"#page%3D31"; got != want {
		t.Errorf("the address after opening the hit: %q, want %q", got, want)
	}
	b.shot("pdf-at-page")
	// A hit opened inside the workspace, with the file already shown, goes to its page as well.
	b.eval(`udSearch.openHit('` + id + `', 'page=12', '', '', '')`)
	at12 := strings.ReplaceAll(at, `data-page="31"`, `data-page="12"`)
	if !b.waitFor(at12) {
		t.Errorf("a hit in the workspace does not go to page 12: %s", b.eval(`JSON.stringify([...document.querySelectorAll('article.typeset [data-pdf] canvas')].slice(9, 14).map(c => [c.dataset.page, Math.round(c.getBoundingClientRect().top)]))`))
	}
	if !strings.Contains(b.eval(`location.pathname`), id) {
		t.Errorf("the address: %s", b.eval(`location.href`))
	}
}
