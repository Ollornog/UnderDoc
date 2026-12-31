// SPDX-License-Identifier: MIT

package db

import (
	"strings"
	"testing"
)

// A field of the notes of a file that an import kept because it looked like a password is never shown, and so never
// given to the model (T-163), also where a restored backup left its text in the row.
func TestAIFilesLeavesKeptFieldsOut(t *testing.T) {
	ctx := inMain()
	db := open(t)
	folder, err := db.CreateFileCollection(ctx, anna, "Company")
	if err != nil {
		t.Fatal(err)
	}
	up, err := db.StartUpload(ctx, anna.ID, UploadTarget{Parent: folder.ID}, "plan.txt", 4)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Received(ctx, up.ID, anna.ID, 0, 4); err != nil {
		t.Fatal(err)
	}
	done, err := db.FinishUpload(ctx, up.ID, anna.ID, strings.Repeat("a", 64), 4, "text/plain", func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	summary, notes := "markersummary", "markernotes"
	if _, err := db.SetFileNotes(ctx, done.File.ID, anna.ID, NotesChange{Summary: &summary, Notes: &notes}); err != nil {
		t.Fatal(err)
	}
	given := func() (string, string) {
		t.Helper()
		got, err := db.AIFiles(ctx, []AIFileWant{{Object: done.File.ID}}, anna.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 {
			return "", ""
		}
		return got[0].Summary, got[0].Notes
	}
	for _, c := range []struct{ kept, summary, notes string }{
		{"", "markersummary", "markernotes"},
		{"summary_kept", "", "markernotes"},
		{"notes_kept", "markersummary", ""},
	} {
		if _, err := db.pool.Exec(ctx, "UPDATE file_notes SET summary_kept = $1, notes_kept = $2 WHERE file = $3",
			c.kept == "summary_kept", c.kept == "notes_kept", done.File.ID); err != nil {
			t.Fatal(err)
		}
		if s, n := given(); s != c.summary || n != c.notes {
			t.Errorf("%q: the model is given %q and %q", c.kept, s, n)
		}
	}
}
