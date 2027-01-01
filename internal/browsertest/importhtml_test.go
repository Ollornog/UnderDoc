//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strings"
	"testing"
)

// The right click on a collection imports one HTML file as a page below it (T-208): the same dialog as for a zip, the
// page comes into the tree, shows its structure, and what was left out is listed; nothing of the file runs.
func TestImportAnHTMLPageByHand(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	team := makeTeam(b)
	b.open(base + "/o/" + team)
	b.ready("Team")
	file := writeTemp(t, "runbook.html", []byte(`<html><head><title>Runbook</title><script>window.ranFromImport = 1</script></head>
<body><h2>Steps</h2><ol><li>Check the <strong>rack</strong></li><li>Call <a href="https://example.com/help">help</a></li></ol>
<table><tr><th>Port</th><th>Use</th></tr><tr><td>1</td><td>Uplink</td></tr></table>
<p><img src="https://example.com/far.png" alt="Far picture" onerror="window.ranFromImport = 2"></p></body></html>`))
	b.rightClickOn(`[aria-label=Nav3] section > header[data-cdrop="` + team + `"] > a`)
	b.clickOn(probe(b, `[data-cm-panel] button`, "Import a zip of Markdown files…"), 1)
	if !b.waitFor(`document.getElementById('udexchange-import')?.open === true`) {
		t.Fatal("the dialog of the import did not open")
	}
	if accept := b.eval(`document.getElementById('udexchange-file').accept`); !strings.Contains(accept, ".html") {
		t.Errorf("the dialog takes %s", accept)
	}
	b.choose(`#udexchange-file`, file)
	b.clickOn(`#udexchange-import [data-import-go]`, 1)
	if !b.waitFor(`!!document.querySelector('#udexchange-import [data-import-left]')`) {
		t.Fatalf("what was left out is not listed: %s", b.eval(`document.getElementById('udexchange-import')?.innerText || 'none'`))
	}
	if left := b.eval(`document.querySelector('#udexchange-import [data-import-left]').innerText`); !strings.Contains(left, "scripts, styles") ||
		!strings.Contains(left, "pictures of other sites became links") {
		t.Errorf("left out: %s", left)
	}
	b.clickOn(`#udexchange-import [data-import-cancel]`, 1)
	page := probe(b, `[aria-label=Nav3] li > div > button:not([data-toggle])`, "Runbook")
	if !b.exists(page) {
		t.Fatalf("no page in the tree: %s", b.eval(`document.querySelector('[aria-label=Nav3]')?.innerText`))
	}
	b.clickOn(page, 1)
	b.ready("Runbook")
	for name, check := range map[string]string{
		"the heading":  `[...document.querySelectorAll('[data-block] h2')].some(h => h.textContent.includes('Steps'))`,
		"the list":     `!!document.querySelector('[data-block] ol li strong')`,
		"the table":    `[...document.querySelectorAll('[data-block] td')].some(td => td.textContent === 'Uplink')`,
		"the link":     `[...document.querySelectorAll('[data-block] a')].some(a => a.getAttribute('href') === 'https://example.com/far.png' && a.textContent === 'Far picture')`,
		"no picture":   `!document.querySelector('[data-block] img')`,
		"nothing runs": `window.ranFromImport === undefined`,
	} {
		if !b.waitFor(check) {
			t.Errorf("%s: %s", name, b.eval(`document.querySelector('[data-block]')?.parentElement.innerHTML.slice(0, 800)`))
		}
	}
	if csp, errors := b.drain(); len(csp) > 0 || len(errors) > 0 {
		t.Errorf("csp %v, errors %v", csp, errors)
	}
}
