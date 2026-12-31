// SPDX-License-Identifier: MIT

package db

import "testing"

// TestReviewAnExportOfAnotherNamesNoCount: an entry log export written before the review of T-201 says how many entries
// went out, the reads of the person among them. Whoever else reads it, an administrator by name or the auditor under a
// pseudonym, reads its format only; who exported reads their own entry whole.
func TestReviewAnExportOfAnotherNamesNoCount(t *testing.T) {
	db, ctx := setup(t)
	if err := db.Log(ctx, bob.ID, LogExport, "", "json, 12 entries"); err != nil {
		t.Fatal(err)
	}
	for name, who := range map[string]Actor{"the administrator": admin, "the auditor": {ID: carl.ID, Auditor: true}, "bob": {ID: bob.ID}} {
		got, err := db.LogEntries(ctx, who, LogFilter{Limit: 500})
		if err != nil {
			t.Fatal(err)
		}
		want := "json"
		if who.ID == bob.ID {
			want = "json, 12 entries"
		}
		seen := false
		for _, e := range got {
			if e.Action != LogExport {
				continue
			}
			seen = true
			if e.Detail != want {
				t.Errorf("%s reads the export of bob as %q, not %q", name, e.Detail, want)
			}
		}
		if !seen {
			t.Errorf("%s does not read the export of bob", name)
		}
	}
}
