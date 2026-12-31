// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestMentions: a short name counts as a word of its own, by the letters and digits of every script, upper and lower
// case as written (T-200): as a team wiki reads (^|[^\p{L}\p{N}])CODE($|[^\p{L}\p{N}]) on the whole content.
func TestMentions(t *testing.T) {
	for text, want := range map[string]bool{
		"ABCD":                           true,
		"Done by ABCD.":                  true,
		"(ABCD)":                         true,
		"ABCD_":                          true,
		"ABCD-x":                         true,
		"see https://example.org/ABCD/x": true,
		"```\nowner = ABCD\n```":         true,
		"[ABCD](people/abcd.md)":         true,
		"XABCD":                          false,
		"ABCD2":                          false,
		"2ABCD":                          false,
		"ÄABCD":                          false,
		"ABCDä":                          false,
		"éABCD and ABCDß":                false,
		"abcd":                           false,
		"Abcd":                           false,
		"XABCD, then ABCD":               true,
		"ABCDABCD":                       false,
		"":                               false,
	} {
		if got := Mentions(text, "ABCD"); got != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
	if Mentions("anything", "") {
		t.Error("no short name names nothing")
	}
}

// partsWorld is a space with a person page and cases by year (T-200): cases that name the short name in their text,
// their description or a field, one that links the page, one that names it as part of a word, a large case whose page
// below names it, one bob may not read, one in the trash, and a page of another space that names it.
type partsWorld struct {
	team, cases, person, other Object
	hidden, y2026              Object
}

func makePartsWorld(t *testing.T, db *DB, ctx context.Context) partsWorld {
	t.Helper()
	var w partsWorld
	w.team, _ = db.createShared(ctx, anna, "Team")
	people, _ := db.CreateFolder(ctx, anna, "People", w.team.ID)
	w.person, _ = db.CreatePage(ctx, anna, "Anna Beispiel", people.ID)
	w.cases, _ = db.CreateFolder(ctx, anna, "Cases", w.team.ID)
	y2025, _ := db.CreateFolder(ctx, anna, "2025", w.cases.ID)
	y2026, _ := db.CreateFolder(ctx, anna, "2026", w.cases.ID)
	w.y2026 = y2026
	page := func(parent, title, body string, f Fields) Object {
		t.Helper()
		p, err := db.CreatePage(ctx, anna, title, parent)
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			if _, err := db.AddBlock(ctx, p.ID, anna.ID, "", body); err != nil {
				t.Fatal(err)
			}
		}
		if !f.Empty() {
			if _, err := db.SetPageFields(ctx, p.ID, anna.ID, f); err != nil {
				t.Fatal(err)
			}
		}
		return p
	}
	page(y2025.ID, "Pump", "ABCD replaced the seal.", Fields{Status: "done"})
	page(y2026.ID, "Roof", "Checked (ABCD).", Fields{Status: "open"})
	page(y2026.ID, "Door", "For [Anna](/o/"+w.person.ID+").", Fields{})
	page(y2026.ID, "Fence", "Text.", Fields{Owner: "ABCD"})
	page(y2026.ID, "Both", "ABCD, see [Anna](/o/"+w.person.ID+").", Fields{})
	page(y2026.ID, "Word part", "XABCD and ABCD2 and ÄABCD.", Fields{})
	page(y2026.ID, "Lower", "abcd only.", Fields{})
	hall := page(y2026.ID, "Hall", "The large case, led by ABCD.", Fields{Status: "open"})
	page(hall.ID, "Statics", "ABCD computed it.", Fields{})
	// A large case as a folder of its own, as a wiki brings it: its first page, the overview, is the case.
	arena, _ := db.CreateFolder(ctx, anna, "Arena", y2026.ID)
	page(arena.ID, "Arena", "Led by ABCD.", Fields{Status: "open"})
	page(arena.ID, "Arena part", "ABCD again.", Fields{})
	sub, _ := db.CreateFolder(ctx, anna, "Arena more", arena.ID)
	page(sub.ID, "Arena deep", "ABCD deep.", Fields{})
	w.hidden = page(y2026.ID, "Secret", "ABCD.", Fields{})
	gone := page(y2026.ID, "Gone", "ABCD.", Fields{})
	if err := db.DeleteWays(ctx, gone.ID, anna.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, w.hidden.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Deny), false); err != nil {
		t.Fatal(err)
	}
	// Directly in the folder of the cases, a level too high: no case.
	page(w.cases.ID, "About the cases", "ABCD wrote this.", Fields{})
	w.other, _ = db.createShared(ctx, anna, "Other")
	page(w.other.ID, "Elsewhere", "ABCD.", Fields{})
	return w
}

func takesPart(t *testing.T, db *DB, ctx context.Context, page, viewer string) []string {
	t.Helper()
	code, list, err := db.TakesPart(ctx, page, viewer)
	if err != nil {
		t.Fatalf("takes part for %s: %v", viewer, err)
	}
	var out []string
	for _, p := range list {
		out = append(out, p.Title)
	}
	if len(out) > 0 && code == "" {
		t.Errorf("cases without a short name")
	}
	return out
}

// TestTakesPart: a person page lists the cases that name its short name as a word of its own or link it, at the depth
// of the cases, the last in the tree first, decided for the viewer before the limit (T-200). A case made after the
// participation counts too. Attack: bob never gets a case he may not read, not in a row and not in a count; a case in
// the trash, a page below a large case, one a level too high and one of another space count for no one; a page bob may
// not read lists nothing for him; another tenant gets nothing.
func TestTakesPart(t *testing.T) {
	db, ctx := setup(t)
	w := makePartsWorld(t, db, ctx)
	if got := takesPart(t, db, ctx, w.person.ID, anna.ID); len(got) != 0 {
		t.Errorf("without a participation: %v", got)
	}
	if _, err := db.SetPageFields(ctx, w.person.ID, anna.ID, Fields{Participants: &Participation{Code: "ABCD", Cases: "underdoc:" + w.cases.ID, Depth: 2}}); err != nil {
		t.Fatal(err)
	}
	all := []string{"Secret", "Arena", "Hall", "Both", "Fence", "Door", "Roof", "Pump"}
	if got := takesPart(t, db, ctx, w.person.ID, anna.ID); !slices.Equal(got, all) {
		t.Errorf("anna: %v", got)
	}
	if got := takesPart(t, db, ctx, w.person.ID, bob.ID); !slices.Equal(got, all[1:]) {
		t.Errorf("bob: %v", got)
	}
	// A case written later counts, also one that is no import.
	later, _ := db.CreatePage(ctx, anna, "Later", w.y2026.ID)
	if _, err := db.AddBlock(ctx, later.ID, anna.ID, "", "Now with ABCD."); err != nil {
		t.Fatal(err)
	}
	if got := takesPart(t, db, ctx, w.person.ID, bob.ID); !slices.Equal(got, append([]string{"Later"}, all[1:]...)) {
		t.Errorf("bob after a new case: %v", got)
	}
	if _, _, err := db.TakesPart(ctx, w.hidden.ID, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a page bob may not read: %v", err)
	}
	if _, _, err := db.TakesPart(tenant.With(context.Background(), "acme"), w.person.ID, anna.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another tenant: %v", err)
	}
	// An agent where Agents may not read the cases.
	if err := db.SetEntries(ctx, w.cases.ID, Actor{ID: anna.ID}, ToAgents, "", entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	if got := takesPart(t, db, asAgent(bob), w.person.ID, bob.ID); len(got) != 0 {
		t.Errorf("bob's agent: %v", got)
	}
}

// TestParticipationSet: the participation of a page stays when the fields are saved without it, as the settings of a
// page save them, and goes with an empty one; the folder of the cases is one the writer reads, in the same space.
func TestParticipationSet(t *testing.T) {
	db, ctx := setup(t)
	w := makePartsWorld(t, db, ctx)
	set := func(viewer string, f Fields) (Fields, error) { return db.SetPageFields(ctx, w.person.ID, viewer, f) }
	part := &Participation{Code: "ABCD", Cases: w.cases.ID, Depth: 2}
	if _, err := set(anna.ID, Fields{Participants: part}); err != nil {
		t.Fatal(err)
	}
	got, err := set(anna.ID, Fields{Status: "active"})
	if err != nil || got.Participants == nil || *got.Participants != *part || got.Status != "active" {
		t.Fatalf("saved without it: %+v %v", got, err)
	}
	for name, p := range map[string]Participation{
		"a space in the code":   {Code: "AB CD", Cases: w.cases.ID, Depth: 2},
		"no folder":             {Code: "ABCD", Depth: 2},
		"no depth":              {Code: "ABCD", Cases: w.cases.ID},
		"too deep":              {Code: "ABCD", Cases: w.cases.ID, Depth: MaxCaseDepth + 1},
		"another space":         {Code: "ABCD", Cases: w.other.ID, Depth: 1},
		"a folder that is none": {Code: "ABCD", Cases: "x0000000000", Depth: 1},
		"the page itself":       {Code: "ABCD", Cases: w.person.ID, Depth: 1},
	} {
		if _, err := set(anna.ID, Fields{Participants: &p}); !errors.Is(err, ErrFields) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A folder the writer may not read is as one that is not there.
	if err := db.SetEntries(ctx, w.person.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActWrite, Allow), false); err != nil {
		t.Fatal(err)
	}
	shut, _ := db.CreateFolder(ctx, anna, "Closed cases", w.team.ID)
	if err := db.SetEntries(ctx, shut.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Deny), false); err != nil {
		t.Fatal(err)
	}
	other := &Participation{Code: "ABCD", Cases: shut.ID, Depth: 1}
	if _, err := set(bob.ID, Fields{Participants: other}); !errors.Is(err, ErrFields) {
		t.Errorf("a folder bob may not read: %v", err)
	}
	// What was there stays for bob, who changes another field.
	if got, err := set(bob.ID, Fields{Status: "away"}); err != nil || got.Participants == nil || *got.Participants != *part {
		t.Errorf("bob changes the status: %+v %v", got, err)
	}
	if got, err := set(anna.ID, Fields{Participants: &Participation{}}); err != nil || got.Participants != nil {
		t.Errorf("an empty one: %+v %v", got, err)
	}
}
