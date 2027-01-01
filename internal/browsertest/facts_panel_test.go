//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strings"
	"testing"
)

// openGear opens the details of the active window and answers their text, once the facts are there.
func openGear(b *browser) string {
	b.t.Helper()
	b.clickOn(`[data-act="gear"]`, 1)
	if !b.waitFor(`!!document.querySelector('aside[data-drawer] [data-facts] dd')`) {
		b.t.Fatal("the details panel")
	}
	return b.eval(`document.querySelector('aside[data-drawer] [data-facts]').innerText`)
}

// The details of a page of the database list what it links to: pages and the addresses elsewhere, these as links that
// open in a tab of their own (T-204).
func TestTheFactsListWhatAPageLinksTo(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	rates := makePage(b, "Rates", "Nothing here.")
	page := makePage(b, "Invoice", "See [rates](/o/"+rates+"), [the plan](/o/plan) and <https://vendor.example.net/manual?a=1&b=2>.")
	b.open(base + "/o/" + page)
	b.ready("Invoice")
	openGear(b)
	uses := `[...document.querySelectorAll('[data-facts] dt')].map(dt => (dt.innerText + ' ' + dt.nextElementSibling.innerText).trim()).join(' | ')`
	if want := "Internal Rates | Internal Network plan"; !b.waitFor(uses + `.includes('External https://vendor.example.net/manual?a=1&b=2 | ` + want + `')`) {
		t.Errorf("the links of the page: %s", b.eval(uses))
	}
	link := `document.querySelector('[data-facts] dd a')`
	if got := b.eval(link + `.getAttribute('href') + ' ' + ` + link + `.target + ' ' + ` + link + `.rel`); got != "https://vendor.example.net/manual?a=1&b=2 _blank noopener noreferrer" {
		t.Errorf("the address elsewhere: %s", got)
	}
}

// What a page embeds stands in a list of its own, each entry headed by its kind: block, part, section or value.
func TestTheFactsHeadEachEmbeddingWithItsKind(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	rates := makePage(b, "Rates", `VAT is <!-- part t1 name="vat" -->19 %<!-- /part t1 -->.`, `Shipping is <!-- part t1 -->free<!-- /part t1 -->.`, "## Terms", "Payable in 30 days.")
	invoice := makePage(b, "Invoice", "Net plus :embed{ref=\""+rates+"#b1.t1\"} and :embed{ref=\""+rates+"#b2.t1\"}.", "::embed{ref=\""+rates+"#b2\"}", "::embed{ref=\""+rates+"#b3.section\"}")
	b.open(base + "/o/" + invoice)
	b.ready("Invoice")
	openGear(b)
	kinds := `[...document.querySelectorAll('[data-facts] dl[data-kinds] > dt')].map(dt => dt.textContent).sort().join(' ')`
	if !b.waitFor(kinds + ` === 'Block Part Section Value'`) {
		t.Errorf("the kinds of the embeddings: %q", b.eval(kinds))
	}
	if got := b.eval(`String([...document.querySelectorAll('[data-facts] dl:not([data-kinds]) > dt')].filter(dt => /^(Block|Part|Section|Value)$/.test(dt.textContent)).length)`); got != "0" {
		t.Errorf("%s embeddings stand in another list", got)
	}
	b.eval(`(() => { document.querySelector('[data-facts] dl[data-kinds]')?.scrollIntoView({block: 'center'}); return 1; })()`)
	b.shot("facts-kinds")
}

// The details of a page from the folder source show only what the server knows: no creation date, no author and no
// version count made up by the mockup (B-46).
func TestTheDetailsOfAFolderSourcePageShowNothingMadeUp(t *testing.T) {
	b, base := setupWithDatabase(t)
	clean(t, "folder page", b.open(base+"/o/plan"))
	b.ready("Network plan")
	got := openGear(b)
	for _, made := range []string{"Sep 12", "12 versions", "by —", "by –", "Created", "Versions", "Later", "M-17"} {
		if strings.Contains(got, made) {
			t.Errorf("the panel shows %q: %s", made, got)
		}
	}
	for _, known := range []string{"Network plan", "ops/net/plan.md", "Changed"} {
		if !strings.Contains(got, known) {
			t.Errorf("the panel lacks %q: %s", known, got)
		}
	}
	// A folder of the folder source has no date either.
	clean(t, "folder", b.open(base+"/f/ops/net"))
	b.ready("net")
	got = openGear(b)
	for _, made := range []string{"Sep 12", "12 versions", "by —", "by –", "Created", "Changed", "Versions"} {
		if strings.Contains(got, made) {
			t.Errorf("the panel of the folder shows %q: %s", made, got)
		}
	}
}
