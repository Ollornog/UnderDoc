// SPDX-License-Identifier: MIT

package db

import "testing"

// TestReviewAnImportSetsNoFolderOfCasesTheImporterMayNotRead: the browser and MCP refuse a folder of cases the writer
// may not read, of another space or the page itself (checkNewParticipation); the import kept any object that is there,
// and so told whether an ID is (review of T-200). Now it keeps one only as the browser does; a folder the importer reads
// in the same space stays.
func TestReviewAnImportSetsNoFolderOfCasesTheImporterMayNotRead(t *testing.T) {
	db, ctx := setup(t)
	w := makePartsWorld(t, db, ctx)
	place, _ := db.CreateFolder(ctx, anna, "Bob's place", w.team.ID)
	for _, act := range []string{ActRead, ActCreate, ActWrite} {
		if err := db.SetEntries(ctx, place.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(act, Allow), false); err != nil {
			t.Fatal(err)
		}
	}
	shut, _ := db.CreateFolder(ctx, anna, "Closed cases", w.team.ID)
	if err := db.SetEntries(ctx, shut.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Deny), false); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		cases string
		kept  bool
	}{
		"a folder bob may not read":  {shut.ID, false},
		"a folder of another space":  {w.other.ID, false},
		"a folder that is not there": {"x0000000000", false},
		"a folder bob reads":         {w.cases.ID, true},
	} {
		page := &Node{Object: Object{Kind: KindPage, Title: "ABCD " + name}, Fields: Fields{Participants: &Participation{Code: "ABCD", Cases: c.cases, Depth: 1}}}
		if _, err := db.ImportAll(ctx, bob.Login, ImportSet{Into: place.ID, Viewer: bob.ID,
			Tops: []Top{{Title: "Imported", Node: &Node{Object: Object{Kind: KindFolder, Title: "Imported"}, Kids: []*Node{page}}}}}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var id string
		if err := db.pool.QueryRow(ctx, `SELECT id FROM objects WHERE title = $1`, page.Title).Scan(&id); err != nil {
			t.Fatal(err)
		}
		f, err := db.storedFields(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if kept := f.Participants != nil && f.Participants.Cases == c.cases; kept != c.kept {
			t.Errorf("the import with %s as the folder of the cases: %+v", name, f.Participants)
		}
	}
}
