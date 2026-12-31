// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// partsManifest is refsManifest with the person pages of the wiki (T-200): the pages directly in Wiki/team/people,
// each with the short name of its file name in upper case, list the cases two levels below Wiki/cases that name them.
const partsManifest = refsManifest + `participants:
    - folder: Wiki/team/people
      code: ^[A-Z][A-Z0-9]{1,11}$
      cases: Wiki/cases
      depth: 2
`

// partsMention is how each case of refsCases names the person ABCD in its text (invented): in each form a word of its
// own takes, and one case that does not name it.
var partsMention = []string{"Done by ABCD.", "Checked (ABCD).", "Text.", "ABCD_note", "ABCD-x and more", "```\nowner = ABCD\n```",
	"See https://example.org/ABCD/x.", "ABCD", "The large case, led by ABCD."}

// partsCorpus is refsCorpus with three person pages and an overview of the people, the cases naming ABCD in their text
// (8 of 9, the large case by its overview), and two pages below the large case that name ABCD but are no cases; the
// page of ABCD holds the section the wiki computes, which the import leaves out.
func partsCorpus() map[string]string {
	files := refsCorpus()
	files[WikiManifest] = partsManifest
	for i, c := range refsCases {
		files["company/"+c.path] = strings.Replace(files["company/"+c.path], "\n\nText.\n", "\n\n"+partsMention[i]+"\n", 1)
	}
	for _, sub := range []string{"a", "b"} {
		at := "company/Wiki/cases/2026/06-arena/" + sub + ".md"
		files[at] = strings.Replace(files[at], "\n\nText.\n", "\n\nABCD worked on it.\n", 1)
	}
	files["company/Wiki/team/people/übersicht.md"] = "---\ntype: Thema\n---\n# People\n\nABCD, EFGH and IJKL.\n"
	files["company/Wiki/team/people/abcd.md"] = "---\ntype: Thema\n---\n# Anna Beispiel\n\nShort name ABCD.\n\n" +
		"## Vorgänge mit Beteiligung (automatisch)\n\nVorgangsseiten, die das Kürzel ABCD nennen oder diese Seite verlinken.\n\n- [Case 1](../../cases/2025/01-pump.md): old\n"
	files["company/Wiki/team/people/efgh.md"] = "---\ntype: Thema\n---\n# Erik Gast\n\nShort name EFGH.\n"
	files["company/Wiki/team/people/ijkl.md"] = "---\ntype: Thema\n---\n# Ida Klein\n\nShort name IJKL.\n"
	return files
}

// TestWikiParticipants: the import marks the three person pages of the manifest (not the overview of their folder), and
// each lists the cases that name its short name: ABCD 8 of the 9, the large case once by its overview and none of the
// pages below it, EFGH and IJKL none; a case written in UnderDoc after the import counts too; the export gives the wiki
// back as it came, with the manifest and without the section the wiki computes. A manifest of person pages that does
// not read stops the import.
func TestWikiParticipants(t *testing.T) {
	database := open(t)
	ctx := tenant.With(context.Background(), tenant.Main)
	files := partsCorpus()
	_, read := importWikiWith(t, database, files, nil)
	for _, w := range read.Warnings {
		if !strings.Contains(w, "(automatisch)\" was left out") {
			t.Errorf("unexpected warning: %s", w)
		}
	}
	at := wikiPages(t, database)
	// The folder of the cases, which holds their overview.
	cases := at["company/Wiki/cases/übersicht.md"].Parent
	for _, who := range []string{"abcd", "efgh", "ijkl"} {
		p := at["company/Wiki/team/people/"+who+".md"].Fields.Participants
		if p == nil || p.Code != strings.ToUpper(who) || p.Cases != cases || p.Depth != 2 {
			t.Errorf("%s: %+v", who, p)
		}
	}
	if p := at["company/Wiki/team/people/übersicht.md"].Fields.Participants; p != nil {
		t.Errorf("the overview of the people: %+v", p)
	}
	titles := func(person string) []string {
		t.Helper()
		code, list, err := database.TakesPart(ctx, at["company/Wiki/team/people/"+person+".md"].ID, anna.ID)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range list {
			out = append(out, c.Title)
		}
		if len(out) > 0 && code != strings.ToUpper(person) {
			t.Errorf("%s: the short name %q", person, code)
		}
		return out
	}
	want := []string{"Case 9", "Case 8", "Case 7", "Case 6", "Case 5", "Case 4", "Case 2", "Case 1"}
	if got := titles("abcd"); !slices.Equal(got, want) {
		t.Errorf("ABCD: %v", got)
	}
	for _, who := range []string{"efgh", "ijkl"} {
		if got := titles(who); len(got) != 0 {
			t.Errorf("%s: %v", who, got)
		}
	}
	// The section the wiki computed is not kept.
	if slices.ContainsFunc(at["company/Wiki/team/people/abcd.md"].Blocks, func(b db.Block) bool { return strings.Contains(b.Body, "Vorgangsseiten") }) {
		t.Errorf("the old section stayed: %+v", at["company/Wiki/team/people/abcd.md"].Blocks)
	}

	// The export: the wiki as it came, with its manifest, without the section the wiki computes.
	back := maps.Clone(files)
	for at, from := range map[string]string{
		"company/Wiki/clients/alpha-pool.md": "## Cases (automatisch)\n\n- [Pump](../cases/2025/01-pump.md)\n",
		"company/Wiki/cases/übersicht.md":    "## Alle Vorgänge (automatisch)\n\n- old\n",
		"company/Wiki/team/people/abcd.md": "## Vorgänge mit Beteiligung (automatisch)\n\nVorgangsseiten, die das Kürzel ABCD nennen oder diese Seite verlinken.\n\n" +
			"- [Case 1](../../cases/2025/01-pump.md): old\n",
	} {
		back[at] = strings.Replace(back[at], from, "", 1)
	}
	got, written := exportWiki(t, database)
	if len(written.Warnings) > 0 {
		t.Errorf("warnings of the export: %v", written.Warnings)
	}
	compareFiles(t, got, back)

	// A case written in UnderDoc after the import counts, as one that came.
	year := at["company/Wiki/cases/2026/01-door.md"].Parent
	later := must[db.Object](t)(database.CreatePage(ctx, anna, "Later", year))
	if _, err := database.AddBlock(ctx, later.ID, anna.ID, "", "Asked IJKL."); err != nil {
		t.Fatal(err)
	}
	if got := titles("ijkl"); !slices.Equal(got, []string{"Later"}) {
		t.Errorf("IJKL after a new case: %v", got)
	}

	for name, bad := range map[string]string{
		"no depth":                     "participants:\n    - folder: Wiki/team/people\n      cases: Wiki/cases\n",
		"no folder of cases":           "participants:\n    - folder: Wiki/team/people\n      depth: 2\n",
		"a pattern that does not read": "participants:\n    - folder: Wiki/team/people\n      code: '['\n      cases: Wiki/cases\n      depth: 2\n",
	} {
		broken := maps.Clone(files)
		broken[WikiManifest] = refsManifest + bad
		if _, err := ReadWiki(mapFS(broken), WikiOptions{}); err == nil || !strings.Contains(err.Error(), "participants") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
