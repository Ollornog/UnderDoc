//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// downloadZip picks an entry of the right-click menu of an element and returns what the zip it downloads holds, its
// names sorted and the text of each.
func downloadZip(b *browser, on, entry, name string) ([]string, map[string]string) {
	t := b.t
	t.Helper()
	downloads := t.TempDir()
	b.call("Page.setDownloadBehavior", map[string]any{"behavior": "allow", "downloadPath": downloads}, nil)
	b.rightClickOn(on)
	item := probe(b, `[data-cm-panel] button`, entry)
	if got := b.eval(`!!document.querySelector(` + "`" + item + "`" + `)?.querySelector('svg')`); got != "true" {
		t.Errorf("%s has no icon", entry)
	}
	b.clickOn(item, 1)
	file := filepath.Join(downloads, name)
	deadline := time.Now().Add(15 * time.Second)
	for {
		if _, err := os.Stat(file); err == nil {
			break
		}
		if time.Now().After(deadline) {
			entries, _ := os.ReadDir(downloads)
			t.Fatalf("%s: no %s was downloaded: %v", entry, name, entries)
		}
		time.Sleep(50 * time.Millisecond)
	}
	var archive *zip.ReadCloser
	var err error
	for time.Now().Before(deadline) {
		if archive, err = zip.OpenReader(file); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = archive.Close() }()
	var names []string
	texts := map[string]string{}
	for _, f := range archive.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, f.Name)
		texts[f.Name] = string(data)
	}
	slices.Sort(names)
	return names, texts
}

// The right click on a collection downloads it as a zip of normal files, as `underdoc export` writes them.
func TestExportACollectionAsFiles(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	team := makeTeam(b)
	b.open(base + "/o/" + team)
	b.ready("Team")
	menu := `[aria-label=Nav3] section > header[data-cdrop="` + team + `"] > a`
	download := func(entry string) []string {
		t.Helper()
		names, _ := downloadZip(b, menu, entry, "Team.zip")
		return names
	}
	if want, got := []string{".underdoc.yaml", "Team/.underdoc.yaml", "Team/A.md", "Team/B.md", "Team/C.md"}, download("Export as files"); !slices.Equal(got, want) {
		t.Errorf("the zip holds %q", got)
	}
	// The same folder as plain Markdown (T-102): its pages alone.
	if want, got := []string{"Team/A.md", "Team/B.md", "Team/C.md"}, download("Export as Markdown"); !slices.Equal(got, want) {
		t.Errorf("the Markdown zip holds %q", got)
	}
	if got := b.eval(`location.pathname`); got != "/o/"+team {
		t.Errorf("the page stays where it was: %s", got)
	}
}

// A page and a folder are exported from their own menu as well, also by whoever only reads them (T-222).
func TestExportAPageAndAFolderFromTheirMenus(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/")
	b.ready("")
	team := makeTeam(b)
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const drawer = await post('/api/folders', {title: 'Drawer', parent: '` + team + `'});
		await post('/api/pages', {title: 'Inside', parent: drawer.id});
		await fetch('/api/objects/` + team + `/grants', {method: 'PUT', headers: json, body: JSON.stringify({kind: 'tenant', role: 'read'})});
		window.made = drawer.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the folder of the test")
	}
	export := func(who string) {
		t.Helper()
		b.open(base + "/o/" + team)
		b.ready("Team")
		for _, c := range []struct {
			row, zip, file, title string
		}{{"A", "A.zip", "A.md", "title: A\n"}, {"Drawer", "Drawer.zip", "Drawer/Inside.md", "title: Inside\n"}} {
			row := rowNamed(b, c.row)
			names, texts := downloadZip(b, row, "Export as Markdown", c.zip)
			if !slices.Equal(names, []string{c.file}) || !strings.Contains(texts[c.file], c.title) {
				t.Errorf("%s, %s as Markdown: %q %q", who, c.row, names, texts[c.file])
			}
			names, _ = downloadZip(b, row, "Export as files", c.zip)
			if !slices.Contains(names, c.file) {
				t.Errorf("%s, %s as files: %q", who, c.row, names)
			}
		}
	}
	export("the owner")
	b.signInAs("bob", "Bob")
	export("a reader")
	if got := b.eval(`D[keyOf('` + team + `')].role`); got != "read" {
		t.Errorf("bob only reads: %q", got)
	}
}
