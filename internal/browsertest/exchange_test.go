//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/vault"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// printer is an Office module that prints a page: it answers a PDF that names the bytes it got.
type printer struct{}

func (printer) ToPDF(context.Context, io.Reader, string, io.Writer) error { return nil }

func (printer) HTMLToPDF(_ context.Context, page []byte, out io.Writer) error {
	_, err := io.WriteString(out, "%PDF-1.7 printed "+strconv.Itoa(len(page)))
	return err
}

// setupExchange is setupWithVault, with an Office module that prints when office is set.
func setupExchange(t *testing.T, office bool) (*browser, string) {
	t.Helper()
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	keys, err := vault.New(base64.StdEncoding.EncodeToString(raw))
	if err != nil {
		t.Fatal(err)
	}
	options := web.Options{DevUI: true, DB: database, Vault: keys}
	if office {
		options.Office = printer{}
	}
	return setupWith(t, options, nil)
}

// pageWith makes a page in a collection with one block of Markdown and returns its ID.
func pageWith(b *browser, parent, title, md string) string {
	b.t.Helper()
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'};
		const p = await (await fetch('/api/pages', {method: 'POST', headers: json, body: JSON.stringify({title: ` + strconv.Quote(title) + `, parent: '` + parent + `'})})).json();
		await fetch('/api/pages/' + p.id + '/blocks', {method: 'POST', headers: json, body: JSON.stringify({md: ` + strconv.Quote(md) + `, after: ''})});
		window.made = p.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		b.t.Fatal("the page for the test was not made")
	}
	return b.eval(`window.made`)
}

// fetchText asks the page for an address and answers what came back, its status first.
func fetchText(b *browser, url string) string {
	b.t.Helper()
	b.eval(`window.fetched = null; fetch(` + strconv.Quote(url) + `).then(async r => { window.fetched = r.status + ' ' + await r.text(); }); 'asked'`)
	if !b.waitFor(`window.fetched !== null`) {
		b.t.Fatalf("no answer for %s", url)
	}
	return b.eval(`window.fetched`)
}

// Tables in and out (ADR-37, T-14): below each table of a page its downloads, the n-th table of a block by its place;
// a foreign table comes in from the menu of a collection, and cells that look like passwords are asked about as the
// editor asks: Keep it as a password makes passwords of the new page, It is not a password takes them as text. Without
// the Office module the menu offers no PDF.
func TestTablesInAndOut(t *testing.T) {
	b, base := setupExchange(t, false)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	team := makeTeam(b)
	// A table of another page, embedded: it belongs to that page and gets no downloads here.
	stock := pageWith(b, team, "Stock", "| Part | Left |\n| --- | --- |\n| Valve | 7 |")
	page := pageWith(b, team, "Prices", "| Item | Price |\n| --- | --- |\n| Pump | 12 |\n\nAnd the tools:\n\n| Tool | Count |\n| --- | --- |\n| Saw | 3 |\n\n::embed{ref=\""+stock+"#b1\"}")
	b.open(base + "/o/" + page)
	b.ready("Prices")
	if !b.waitFor(`!!document.querySelector('[data-block] .editor-embed table') && document.querySelectorAll('[data-block] [data-table-download]').length === 2`) {
		t.Fatalf("no downloads under the tables: %s", b.eval(`document.querySelector('[data-block]')?.outerHTML.slice(0, 600) || 'none'`))
	}
	// Each row of links stands right after its table.
	if got := b.eval(`[...document.querySelectorAll('[data-block] [data-table-download]')].map(p => (p.previousElementSibling?.matches('table, .table-container') ? 'after ' : 'apart ') + p.dataset.tableDownload + ' ' + [...p.querySelectorAll('a')].map(a => a.textContent).join('/')).join('; ')`); got != "after 0 CSV/XLSX/ODS; after 1 CSV/XLSX/ODS" {
		t.Errorf("the rows of downloads: %s", got)
	}
	if b.exists(`.editor-embed [data-table-download]`) {
		t.Error("an embedded table of another page has downloads here")
	}
	second := b.eval(`document.querySelector('[data-block] [data-table-download="1"] a[data-table-format="csv"]').getAttribute('href')`)
	if got := fetchText(b, second); !strings.HasPrefix(got, `200 "Tool","Count"`) || !strings.Contains(got, `"Saw","3"`) || strings.Contains(got, "Pump") {
		t.Errorf("the second table downloads as %q from %s", got, second)
	}
	if got := b.eval(`document.querySelector('[data-block] [data-table-download="0"] a[data-table-format="xlsx"]').getAttribute('href')`); !strings.Contains(got, "format=xlsx") || !strings.Contains(got, "n=0") {
		t.Errorf("the workbook of the first table: %s", got)
	}
	// Without the Office module: no Save as PDF, Import a table there.
	b.rightClickOn(probe(b, `[aria-label=Nav3] li > div > button:not([data-toggle])`, "Prices"))
	probe(b, `[data-cm-panel] button`, "Import a table…")
	if got := b.eval(`String([...document.querySelectorAll('[data-cm-panel] button')].some(n => n.textContent.includes('PDF')))`); got != "false" {
		t.Error("the menu offers a PDF without the Office module")
	}
	b.press("Escape", "Escape", 27, 0)

	// A foreign table into the team: a password in a column Password and one typed in a cell.
	under, own := randomPassword(t), randomPassword(t)
	file := writeTemp(t, "routers.csv", []byte("Router,Password,Note\nr1,"+under+",password: "+own+"\nr2,,spare\n"))
	importFile := func() {
		b.rightClickOn(`[aria-label=Nav3] section > header[data-cdrop="` + team + `"] > a`)
		b.clickOn(probe(b, `[data-cm-panel] button`, "Import a table…"), 1)
		if !b.waitFor(`document.getElementById('udexchange-import')?.open === true`) {
			t.Fatal("the dialog of the import did not open")
		}
		b.choose(`#udexchange-file`, file)
		b.clickOn(`#udexchange-import [data-import-go]`, 1)
		if !b.waitFor(`!!document.querySelector('#udexchange-import [data-import-ask]')`) {
			t.Fatalf("the import does not ask about the passwords: %s", b.eval(`document.getElementById('udexchange-import')?.innerText || 'none'`))
		}
		asked := b.eval(`document.querySelector('#udexchange-import [data-import-ask]').innerText`)
		for _, want := range []string{"row 2, column B", "row 2, column C", "Keep it as a password", "It is not a password"} {
			if !strings.Contains(asked, want) {
				t.Errorf("the question lacks %q: %s", want, asked)
			}
		}
		if got := b.eval(`String(document.body.innerHTML.includes(` + strconv.Quote(under) + `) || document.body.innerHTML.includes(` + strconv.Quote(own) + `))`); got != "false" {
			t.Error("the question shows a value")
		}
	}
	importFile()
	b.clickOn(`#udexchange-import [data-import-answer="keep"]`, 1)
	if !b.waitFor(`document.getElementById('udexchange-import')?.open === false && location.pathname !== '/o/` + page + `' && document.querySelectorAll('[data-block] [data-secret-state="ok"]').length === 2`) {
		t.Fatalf("Keep it as a password made no page with two passwords: %s %s", b.eval(`location.pathname`), b.eval(`document.querySelector('[data-block]')?.innerText || document.getElementById('udexchange-import')?.innerText || 'none'`))
	}
	kept := strings.TrimPrefix(b.eval(`location.pathname`), "/o/")
	if got := b.eval(`String(document.body.innerHTML.includes(` + strconv.Quote(under) + `) || document.body.innerHTML.includes(` + strconv.Quote(own) + `))`); got != "false" {
		t.Error("a kept password shows as text")
	}
	if got := fetchText(b, "/api/doc/"+kept); strings.Contains(got, under) || strings.Contains(got, own) || !strings.Contains(got, `password\\: ::secret{id=`) {
		t.Errorf("the page holds the values, or the text around the password is gone: %s", got)
	}
	// The same file, It is not a password: the values come in as text.
	b.open(base + "/o/" + page)
	b.ready("Prices")
	importFile()
	b.clickOn(`#udexchange-import [data-import-answer="plain"]`, 1)
	if !b.waitFor(`document.getElementById('udexchange-import')?.open === false && location.pathname !== '/o/` + page + `' && location.pathname !== '/o/` + kept + `'`) {
		t.Fatalf("It is not a password made no page: %s", b.eval(`document.getElementById('udexchange-import')?.innerText || 'none'`))
	}
	plainPage := strings.TrimPrefix(b.eval(`location.pathname`), "/o/")
	if got := fetchText(b, "/api/doc/"+plainPage); !strings.Contains(got, under) {
		t.Errorf("It is not a password did not take the value as text: %s", got)
	}
}

// With the Office module a page offers Save as PDF, which downloads what the module printed; a collection offers to save
// itself with its pages as one PDF (T-209), not Save as PDF of a page.
func TestSaveAPageAsPDF(t *testing.T) {
	b, base := setupExchange(t, true)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	team := makeTeam(b)
	page := pageWith(b, team, "Prices", "| Item | Price |\n| --- | --- |\n| Pump | 12 |")
	b.open(base + "/o/" + page)
	b.ready("Prices")
	b.rightClickOn(probe(b, `[aria-label=Nav3] li > div > button:not([data-toggle])`, "Prices"))
	item := probe(b, `[data-cm-panel] button`, "Save as PDF")
	if got := b.eval(`!!document.querySelector(` + "`" + item + "`" + `)?.querySelector('svg')`); got != "true" {
		t.Error("Save as PDF has no icon")
	}
	downloads := t.TempDir()
	b.call("Page.setDownloadBehavior", map[string]any{"behavior": "allow", "downloadPath": downloads}, nil)
	b.clickOn(item, 1)
	file := filepath.Join(downloads, "Prices.pdf")
	deadline := time.Now().Add(15 * time.Second)
	for {
		if got, err := os.ReadFile(file); err == nil && strings.HasPrefix(string(got), "%PDF-1.7 printed ") {
			break
		}
		if time.Now().After(deadline) {
			entries, _ := os.ReadDir(downloads)
			t.Fatalf("Save as PDF downloaded no Prices.pdf: %v", entries)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got := b.eval(`location.pathname`); got != "/o/"+page {
		t.Errorf("the page stays where it was: %s", got)
	}
	b.rightClickOn(`[aria-label=Nav3] section > header[data-cdrop="` + team + `"] > a`)
	probe(b, `[data-cm-panel] button`, "Import a table…")
	if got := b.eval(`String([...document.querySelectorAll('[data-cm-panel] button')].some(n => n.textContent.trim() === 'Save as PDF'))`); got != "false" {
		t.Error("a collection offers the PDF of a page")
	}
	b.clickOn(probe(b, `[data-cm-panel] button`, "Save with its pages as PDF"), 1)
	file = filepath.Join(downloads, "Team.pdf")
	deadline = time.Now().Add(15 * time.Second)
	for {
		if got, err := os.ReadFile(file); err == nil && strings.HasPrefix(string(got), "%PDF-1.7 printed ") {
			break
		}
		if time.Now().After(deadline) {
			entries, _ := os.ReadDir(downloads)
			t.Fatalf("the collection downloaded no Team.pdf: %v", entries)
		}
		time.Sleep(50 * time.Millisecond)
	}
	// Where the person only reads, Import a table is greyed out and says why.
	b.eval(`D[keyOf('` + team + `')].role = 'read'; render(); 'read'`)
	b.rightClickOn(`[aria-label=Nav3] section > header[data-cdrop="` + team + `"] > a`)
	item = probe(b, `[data-cm-panel] button`, "Import a table…")
	if got := b.eval(`(n => n.disabled + ' ' + n.title)(document.querySelector(` + "`" + item + "`" + `))`); got != "true Read only" {
		t.Errorf("Import a table where the person reads: %s", got)
	}
}
