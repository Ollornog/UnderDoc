//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"archive/zip"
	"bytes"
	"slices"
	"strings"
	"testing"
)

// The right click on a collection imports a zip of Markdown files as a folder below it (T-111): a password typed as text
// is named and asked about first, the folder comes into the tree with its pages and pictures, and what was left out is
// listed.
func TestImportAZipOfMarkdownByHand(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	team := makeTeam(b)
	b.open(base + "/o/" + team)
	b.ready("Team")
	secret := randomPassword(t)
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for name, content := range map[string]string{
		"Handbook/Start.md":     "# Start\n\nSee [the rack](Rack.md).\n\n![rack](img/rack.png)\n",
		"Handbook/Rack.md":      "# Rack\n\nRouter password: " + secret + "\n",
		"Handbook/img/rack.png": "\x89PNG\r\n\x1a\nrack",
		"Handbook/img/plan.pdf": "%PDF-1.4",
	} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(content))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	file := writeTemp(t, "docs.zip", data.Bytes())
	b.rightClickOn(`[aria-label=Nav3] section > header[data-cdrop="` + team + `"] > a`)
	b.clickOn(probe(b, `[data-cm-panel] button`, "Import a zip of Markdown files…"), 1)
	if !b.waitFor(`document.getElementById('udexchange-import')?.open === true`) {
		t.Fatal("the dialog of the import did not open")
	}
	b.choose(`#udexchange-file`, file)
	b.clickOn(`#udexchange-import [data-import-go]`, 1)
	if !b.waitFor(`!!document.querySelector('#udexchange-import [data-import-ask]')`) {
		t.Fatalf("the import does not ask about the password: %s", b.eval(`document.getElementById('udexchange-import')?.innerText || 'none'`))
	}
	if asked := b.eval(`document.getElementById('udexchange-import').innerText`); !strings.Contains(asked, "Rack.md") || strings.Contains(asked, secret) {
		t.Errorf("the question: %s", asked)
	}
	b.clickOn(`#udexchange-import [data-import-answer="plain"]`, 1)
	if !b.waitFor(`!!document.querySelector('#udexchange-import [data-import-left]')`) {
		t.Fatalf("what was left out is not listed: %s", b.eval(`document.getElementById('udexchange-import')?.innerText || 'none'`))
	}
	if left := b.eval(`document.querySelector('#udexchange-import [data-import-left]').innerText`); !strings.Contains(left, "img/plan.pdf") {
		t.Errorf("left out: %s", left)
	}
	b.clickOn(`#udexchange-import [data-import-cancel]`, 1)
	// The folder and its pages are in the tree, without a reload.
	folder := probe(b, `[aria-label=Nav3] li > div > button:not([data-toggle])`, "Handbook")
	if !b.exists(folder) {
		t.Fatalf("no folder in the tree: %s", b.eval(`document.querySelector('[aria-label=Nav3]')?.innerText`))
	}
	b.clickOn(probe(b, `[aria-label=Nav3] li > div > button:not([data-toggle])`, "Start"), 1)
	b.ready("Start")
	if !b.waitFor(`(() => { const i = document.querySelector('[data-block] img'); return !!i && i.getAttribute('src').startsWith('/api/pages/'); })()`) {
		t.Errorf("the picture: %s", b.eval(`document.querySelector('[data-block]')?.parentElement.innerHTML.slice(0, 600)`))
	}
	// The question is an answer 422, which Chrome notes on its console.
	csp, errors := b.drain()
	errors = slices.DeleteFunc(errors, func(e string) bool { return strings.Contains(e, "422") })
	if len(csp) > 0 || len(errors) > 0 {
		t.Errorf("csp %v, errors %v", csp, errors)
	}
}
