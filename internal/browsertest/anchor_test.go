//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/files/pdftest"
)

// TestALinkWithAnAnchorIntoTheOpenDocument: a link to a block of the page on screen scrolls there, its anchor is in the
// address and back goes where the reader was; the anchor of an address of a PDF already open goes to its page (T-155).
func TestALinkWithAnAnchorIntoTheOpenDocument(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/")
	b.ready("")
	b.openMyFiles()
	var pages []pdftest.Page
	for i := range 14 {
		pages = append(pages, pdftest.Page{Text: fmt.Sprintf("Page %d of the manual", i+1)})
	}
	b.choose(`[aria-label=Nav3] [data-act="fup"]`, writeTemp(t, "manual.pdf", pdftest.Build(pages)))
	b.filesSettled()
	b.clickOn(probe(b, `[aria-label=Nav3] [data-act="fopen"]`, "manual.pdf"), 1)
	b.ready("manual.pdf")
	drawn := func(n int) string {
		return fmt.Sprintf(`(() => { const c = document.querySelector('article.typeset [data-pdf] canvas[data-page="%d"]'); if (!c) return false;
			const top = c.getBoundingClientRect().top; return top >= 0 && top < innerHeight / 3; })()`, n)
	}
	if !b.waitFor(drawn(1)) {
		t.Fatal("the PDF is not drawn")
	}
	// As typed into the address bar: nothing loads, the file goes to the page.
	b.eval(`location.hash = 'page=12'`)
	if !b.waitFor(drawn(12)) {
		t.Errorf("the anchor of the address does not go to page 12 of the open PDF: %s", b.eval(`location.href`))
	}
}

// TestALinkWithAnAnchorIntoAPage: a link to a block scrolls there, on the page on screen and on a page not loaded yet;
// the anchor is in the address, forward goes to the block again, and a sent address lands there too (T-155). Back takes the
// anchor off the address and leaves the scrolling as it is: only an anchor says where to go.
func TestALinkWithAnAnchorIntoAPage(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	blocks := []string{"## Top mark"}
	for i := range 30 {
		blocks = append(blocks, fmt.Sprintf("Filler line %d\n\nand more of it", i))
	}
	long := makePage(b, "Long", append(blocks, "## Bottom mark")...)
	b.eval(`window.added = null; (async () => {
		const add = (md, after) => fetch('/api/pages/` + long + `/blocks', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({md, after})});
		await add('[down there](/o/` + long + `#b32)', 'b1');
		await add('[up again](/o/` + long + `#b1)', 'b32');
		window.added = true;
	})()`)
	if !b.waitFor(`!!window.added`) {
		t.Fatal("the links")
	}
	other := makePage(b, "Other", "[from elsewhere](/o/"+long+"#b32)")
	seen := func(id string) string {
		return `(() => { const e = document.querySelector('article.typeset [data-block="` + id + `"]'); if (!e || !e.textContent.includes('mark')) return false;
			const r = e.getBoundingClientRect(); return r.top >= 0 && r.bottom <= innerHeight; })()`
	}
	link := func(block string) string { return `article.typeset a[href="/o/` + long + `#` + block + `"]` }
	at := func() string { return b.eval(`location.pathname + location.hash`) }

	b.open(base + "/o/" + long)
	b.ready("Long")
	if !b.waitFor(seen("b1")) || b.eval(`String(`+seen("b32")+`)`) != "false" {
		t.Fatalf("the page is not long enough, or not drawn: %s", at())
	}
	b.clickOn(link("b32"), 1)
	if !b.waitFor(seen("b32")) {
		t.Fatalf("the link does not go to the block of the open page: %s", at())
	}
	if got := at(); got != "/o/"+long+"#b32" {
		t.Errorf("the address after the link: %q", got)
	}
	b.eval(`history.back()`)
	if !b.waitFor(`location.hash === ''`) {
		t.Errorf("back: %q", at())
	}
	b.eval(`history.forward()`)
	if !b.waitFor(`location.hash === '#b32'`) || !b.waitFor(seen("b32")) {
		t.Errorf("forward: %q", at())
	}
	b.eval(`document.querySelector('` + link("b1") + `').scrollIntoView({block: 'center'})`)
	b.clickOn(link("b1"), 1)
	if !b.waitFor(seen("b1")) || at() != "/o/"+long+"#b1" {
		t.Errorf("the link back up: %q", at())
	}

	// A page not loaded yet goes to the block once it is drawn.
	b.open(base + "/o/" + other)
	b.ready("Other")
	b.clickOn(link("b32"), 1)
	if !b.waitFor(seen("b32")) {
		t.Errorf("the link to a page not loaded yet: %q", at())
	}
	if got := at(); !strings.HasPrefix(got, "/o/"+long) || !strings.HasSuffix(got, "#b32") {
		t.Errorf("the address after the link to another page: %q", got)
	}

	// A sent address.
	b.open(base + "/")
	b.ready("")
	b.open(base + "/o/" + long + "#b32")
	b.ready("Long")
	if !b.waitFor(seen("b32")) {
		t.Errorf("a sent address does not land on its block: %q", at())
	}
}
