//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// The right click on a collection downloads it as a zip of normal files, as `underdoc export` writes them.
func TestExportACollectionAsFiles(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	team := makeTeam(b)
	b.open(base + "/o/" + team)
	b.ready("Team")
	// download picks an entry of the menu of the collection and returns the names in the zip it downloads.
	download := func(entry string) []string {
		t.Helper()
		downloads := t.TempDir()
		b.call("Page.setDownloadBehavior", map[string]any{"behavior": "allow", "downloadPath": downloads}, nil)
		b.rightClickOn(`[aria-label=Nav3] section > header[data-cdrop="` + team + `"] > a`)
		item := probe(b, `[data-cm-panel] button`, entry)
		if got := b.eval(`!!document.querySelector(` + "`" + item + "`" + `)?.querySelector('svg')`); got != "true" {
			t.Errorf("%s has no icon", entry)
		}
		b.clickOn(item, 1)
		file := filepath.Join(downloads, "Team.zip")
		deadline := time.Now().Add(15 * time.Second)
		for {
			if _, err := os.Stat(file); err == nil {
				break
			}
			if time.Now().After(deadline) {
				entries, _ := os.ReadDir(downloads)
				t.Fatalf("%s: no Team.zip was downloaded: %v", entry, entries)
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
		for _, f := range archive.File {
			names = append(names, f.Name)
		}
		slices.Sort(names)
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
