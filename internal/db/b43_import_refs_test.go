// SPDX-License-Identifier: MIT

package db

import (
	"slices"
	"testing"
)

// TestReviewAnImportKeepsNoRefToAPageItsOwnerMayNotRead (B-43): a reference of an imported page to an ID from outside
// the import stayed when a page of that ID was there at all, so the import told whether an ID is, and the page named
// listed the imported one under a page its owner never read. Now it stays as it does in the browser (checkNewRefs): a
// page that is not in the trash and that the owner of the imported page reads, in another space too. Else the ID goes
// and the name stays, with the same warning whether the page is not there, not to be read, in the trash or no page.
func TestReviewAnImportKeepsNoRefToAPageItsOwnerMayNotRead(t *testing.T) {
	db, ctx := setup(t)
	w := makePartsWorld(t, db, ctx)
	place, _ := db.CreateFolder(ctx, anna, "Bob's place", w.team.ID)
	for _, act := range []string{ActRead, ActCreate, ActWrite} {
		if err := db.SetEntries(ctx, place.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(act, Allow), false); err != nil {
			t.Fatal(err)
		}
	}
	trashed, _ := db.CreatePage(ctx, anna, "Gone", w.team.ID)
	if err := db.Delete(ctx, trashed.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	var elsewhere string
	if err := db.pool.QueryRow(ctx, `SELECT id FROM objects WHERE title = 'Elsewhere'`).Scan(&elsewhere); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		to, as string
		kept   bool
	}{
		"a page bob may not read":                 {w.hidden.ID, "Secret", false},
		"a page that is not there":                {"x0000000000", "Nobody", false},
		"a page in the trash":                     {trashed.ID, "Gone", false},
		"a folder":                                {w.cases.ID, "Cases", false},
		"a page bob may not read, without a name": {w.hidden.ID, "", false},
		"a page bob reads":                        {w.person.ID, "Anna", true},
		"a page bob reads elsewhere":              {elsewhere, "Elsewhere", true},
	} {
		title := "Case with " + name
		page := &Node{Object: Object{Kind: KindPage, Title: title}, Fields: Fields{Refs: []FieldRef{{Key: "customer", To: c.to, Name: c.as}}}}
		result, err := db.ImportAll(ctx, bob.Login, ImportSet{Into: place.ID, Viewer: bob.ID,
			Tops: []Top{{Title: "Imported", Node: &Node{Object: Object{Kind: KindFolder, Title: "Imported"}, Kids: []*Node{page}}}}})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var id string
		if err := db.pool.QueryRow(ctx, `SELECT id FROM objects WHERE title = $1`, title).Scan(&id); err != nil {
			t.Fatal(err)
		}
		f, err := db.storedFields(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		want := []FieldRef{{Key: "customer", To: c.to, Name: c.as}}
		warning := refWarning(title, "customer", c.as)
		if !c.kept {
			want = []FieldRef{{Key: "customer", Name: c.as}}
			if c.as == "" {
				want = []FieldRef{}
			}
		}
		if !slices.Equal(f.Refs, want) {
			t.Errorf("the import with %s: %+v, want %+v", name, f.Refs, want)
		}
		if warned := slices.Contains(result.Warnings, warning); warned == c.kept {
			t.Errorf("the import with %s warns %q: %v", name, warning, result.Warnings)
		}
	}
}
