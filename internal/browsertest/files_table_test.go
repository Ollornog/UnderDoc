//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strings"
	"testing"
)

// The folder table of the window: its header and its rows, cell by cell.
const (
	folderHead  = `[...document.querySelectorAll('article.typeset table thead th')].filter(h => h.offsetParent).map(h => h.textContent.trim()).join('|')`
	folderRows  = `[...document.querySelectorAll('article.typeset table tbody tr')].map(r => [...r.cells].map(c => c.textContent.trim()).join('|')).join('\n')`
	folderPlace = `document.querySelector('article.typeset [data-fplace]')?.textContent`
	folderEntry = `article.typeset table tbody button`
)

// A folder of the view Files opens in the window as a table of what lies in it, with size, date, who and the way to it,
// all from the server (T-221). Its names open with Enter, and an upload draws it again.
func TestAFolderListsItsContentWithSizeAndDate(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/")
	b.ready("")
	b.openMyFiles()
	if !b.waitFor(`!!document.querySelector('[aria-label=Nav3] [data-act="fup"]')`) {
		t.Fatal("no upload in my files")
	}
	b.choose(`[aria-label=Nav3] [data-act="fup"]`, writeTemp(t, "quarterly.txt", []byte(strings.Repeat("x", 3000))))
	b.uploaded("quarterly.txt")
	b.filesSettled()
	b.clickOn(`[aria-label=Nav3] [data-act="fnewdir"]`, 1)
	b.clickOn(`[aria-label=Nav3] form[data-fform="dir"] input`, 3) // the made-up name is selected
	b.typeText("Receipts")
	b.clickOn(`[aria-label=Nav3] form[data-fform="dir"] button`, 1)
	if !b.waitFor(fileRows + ` === 'Receipts, quarterly.txt'`) {
		t.Fatalf("the list: %q", b.eval(fileRows))
	}
	b.filesSettled()

	// The path of nav3 opens the table of the folder shown, here the root.
	b.clickOn(`[aria-label=Nav3] [data-fpath] a`, 1)
	b.ready("My files")
	if !b.waitFor(`document.querySelectorAll('article.typeset table tbody tr').length === 2`) {
		t.Fatalf("no table: %s", b.eval(`document.querySelector('article.typeset')?.innerHTML.slice(0, 600)`))
	}
	if got := b.eval(folderHead); got != "Name|Size|Changed|By|Tags" {
		t.Errorf("the columns: %q", got)
	}
	// Every cell says what the list of the server says.
	b.eval(`(() => { window.__list = null; fetch('/api/files/' + FS.roots.find(r => r.role === 'user').id + '/list').then(r => r.json()).then(a => {
		window.__list = a.entries.map(e => [e.n, e.t === 'file' ? fsize(e.size) : '–', when(e.ch), e.by || '', (e.tags || []).map(x => '#' + x).join(' ')].join('|')).join('\n'); }); return 1; })()`)
	if !b.waitFor(`window.__list !== null`) {
		t.Fatal("the list of the server did not come")
	}
	want := b.eval(`window.__list`)
	if got := b.eval(folderRows); got != want || !strings.Contains(got, "quarterly.txt|3 KB|") {
		t.Errorf("the rows:\n%s\nthe server says:\n%s", got, want)
	}
	if got := b.eval(folderPlace); got != "In Files: My files" {
		t.Errorf("the place: %q", got)
	}
	// Nothing of the mockup, and no bubbles or block links as on a page.
	if got := b.eval(`/notes-2026|travel-expenses|not placed/.test(document.querySelector('article.typeset').textContent) ||
		!!document.querySelector('article.typeset :is([data-act="blocklink"], .comment-anchor)')`); got != "false" {
		t.Error("the table shows what is not of the folder")
	}
	b.shot("folder-table")

	// Enter on the name of a folder opens its table, and the list follows.
	b.eval(`(() => { ` + probeFocus(b, folderEntry, "Receipts") + ` return 1; })()`)
	if got := b.eval(`document.activeElement.textContent.trim()`); got != "Receipts" {
		t.Fatalf("the keyboard is on %q: %s", got, b.eval(`document.activeElement.outerHTML`))
	}
	b.typeKeys("\n")
	b.ready("Receipts")
	if !b.waitFor(folderPlace + ` === 'In Files: My files › Receipts'`) {
		t.Fatalf("the place: %q", b.eval(folderPlace))
	}
	if !b.waitFor(`document.querySelector('[aria-label=Nav3] [data-fpath]')?.textContent.startsWith('My files › Receipts')`) {
		t.Fatalf("the list did not follow: %q", b.eval(`document.querySelector('[aria-label=Nav3] [data-fpath]')?.textContent`))
	}
	b.filesSettled()
	// An upload into the folder shown draws its open table again.
	b.choose(`[aria-label=Nav3] [data-act="fup"]`, writeTemp(t, "receipt.txt", []byte("paid")))
	b.uploaded("receipt.txt")
	if !b.waitFor(`(` + folderRows + `).startsWith('receipt.txt|4 B|')`) {
		t.Fatalf("the open table after an upload: %q", b.eval(folderRows))
	}
	b.filesSettled()
	// Enter on the name of a file opens the file.
	b.eval(`(() => { ` + probeFocus(b, folderEntry, "receipt.txt") + ` return 1; })()`)
	b.typeKeys("\n")
	b.ready("receipt.txt")

	// On a phone the columns that say who and which tags give way, and the names stay.
	b.clickOn(`[aria-label=Nav3] [data-fpath] a`, 1)
	b.ready("My files")
	b.phone(390, 844)
	// The lists were open on the wide screen; close them so that the window shows.
	b.eval(`(() => { S.rail = false; render(); return 1; })()`)
	if !b.waitFor(folderHead + ` === 'Name|Size|Changed'`) {
		t.Errorf("the columns on a phone: %q", b.eval(folderHead))
	}
	b.tap(probe(b, folderEntry, "Receipts"))
	b.ready("Receipts")
	b.shot("folder-table-phone")
}

// probeFocus is the script that puts the keyboard on the button of this name.
func probeFocus(b *browser, selector, text string) string {
	return "document.querySelector(`" + probe(b, selector, text) + "`).focus();"
}
