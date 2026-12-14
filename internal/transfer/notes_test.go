// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// storeFileByName finds a file of the stores of the wiki by its name.
func storeFileByName(t *testing.T, database *db.DB, name string) *db.FileNode {
	t.Helper()
	roots, _, err := database.AllFiles(tenant.With(context.Background(), tenant.Main))
	if err != nil {
		t.Fatal(err)
	}
	var found *db.FileNode
	var walk func(n *db.FileNode)
	walk = func(n *db.FileNode) {
		if n.Kind == db.KindFile && n.Title == name {
			found = n
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	if found == nil {
		t.Fatalf("no file %s in the stores", name)
	}
	return found
}

// entryIn is the entry of a file in a meta.json as the export wrote it.
func entryIn(t *testing.T, meta, name string) wikiFileMeta {
	t.Helper()
	var entries []wikiFileMeta
	if err := json.Unmarshal([]byte(meta), &entries); err != nil {
		t.Fatalf("meta.json: %v\n%s", err, meta)
	}
	for _, e := range entries {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("no entry %s in meta.json", name)
	return wikiFileMeta{}
}

// TestWikiFileNotes: the notes and the summary of a file of a store come in as UnderDoc's (T-59), the summary with its
// AI mark and old against the current version; a change in UnderDoc goes back into meta.json, and nothing else of it
// changes.
func TestWikiFileNotes(t *testing.T) {
	database := open(t)
	ctx := tenant.With(context.Background(), tenant.Main)
	importWiki(t, database, wikiCorpus())
	manual := storeFileByName(t, database, "manual.pdf")
	v, err := database.FileNotes(ctx, manual.ID, anna.ID)
	if err != nil || v.Notes != "Zeile 1\nZeile 2\t\"zitiert\" \\ Ende" || v.Summary != "Kurz: ä ö ü ß €" || !v.SummaryAI ||
		v.SummaryFor != shaOf(storePDFOld) || !v.Stale {
		t.Fatalf("the notes of the manual: %+v %v", v, err)
	}
	if v, err := database.FileNotes(ctx, storeFileByName(t, database, "lid.png").ID, anna.ID); err != nil || v.Notes != "" || v.Summary != "" {
		t.Errorf("a file without notes has some: %+v %v", v, err)
	}
	summary := "Neu geschrieben."
	if _, err := database.SetFileNotes(ctx, manual.ID, anna.ID, db.NotesChange{Summary: &summary}); err != nil {
		t.Fatal(err)
	}
	got, _ := exportWiki(t, database)
	want := wikiExpected()
	e := entryIn(t, got["store:company/meta.json"], "manual.pdf")
	if e.Summary != summary || e.SummaryAI || e.SummaryFor != shaOf(storePDF) || e.Notes != "Zeile 1\nZeile 2\t\"zitiert\" \\ Ende" ||
		e.Profile != "PDF, 12 Seiten" || e.Parts != 12 || e.Expires != "2027-01-31" {
		t.Errorf("the entry of the manual after a change: %+v", e)
	}
	// Only the list of the store changed.
	delete(got, "store:company/meta.json")
	delete(want, "store:company/meta.json")
	compareFiles(t, got, want)
}

// TestWikiFileNotesKept: notes that look like a password stay in the record of the store only: never shown in UnderDoc,
// written back as they came, and replaced once a person writes new ones.
func TestWikiFileNotesKept(t *testing.T) {
	database := open(t)
	ctx := tenant.With(context.Background(), tenant.Main)
	meta := `[{"ordner":"dateien","name":"f.txt","groesse":1,"sha256":"` + shaOf("f") + `","von":"AB","erstellt":"2026-01-01 00:00",` +
		`"notizen":"Router password: hunter2","zusammenfassung":"A file.","zus_ki":true,"zus_fuer":"` + shaOf("f") + `"}]`
	files := map[string]string{
		WikiManifest:               "format: 1\nspaces:\n    - dir: team\n      title: Team\n",
		"team/a.md":                "# A\n",
		"store:team/dateien/f.txt": "f",
		"store:team/meta.json":     meta,
	}
	importWikiWith(t, database, files, nil)
	f := storeFileByName(t, database, "f.txt")
	v, err := database.FileNotes(ctx, f.ID, anna.ID)
	if err != nil || v.Notes != "" || !v.NotesKept || v.Summary != "A file." || !v.SummaryAI || v.Stale {
		t.Fatalf("kept notes: %+v %v", v, err)
	}
	if f.Notes == nil || f.Notes.Notes != "" || !f.Notes.NotesKept {
		t.Errorf("the database holds the kept notes: %+v", f.Notes)
	}
	got, _ := exportWiki(t, database)
	if got["store:team/meta.json"] != meta {
		t.Errorf("meta.json changed:\n%s\nwant\n%s", got["store:team/meta.json"], meta)
	}
	clean := "Ask the office."
	if _, err := database.SetFileNotes(ctx, f.ID, anna.ID, db.NotesChange{Notes: &clean}); err != nil {
		t.Fatal(err)
	}
	got, _ = exportWiki(t, database)
	if e := entryIn(t, got["store:team/meta.json"], "f.txt"); e.Notes != clean || e.Summary != "A file." || !e.SummaryAI || e.SummaryFor != shaOf("f") {
		t.Errorf("after new notes: %+v", e)
	}
}
