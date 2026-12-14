// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// fieldsCorpus is the corpus with a network plan whose actual file lies in the store, an idea whose plus is no count, and
// the overview of the ideas without a kind of its own.
func fieldsCorpus() map[string]string {
	files := wikiCorpus()
	files["company/Wiki/netzplan.md"] = "---\ntype: Thema\nnetzplan: datei:manual.pdf\nnetzplan_soll: soll.yaml\n---\n# Network\n\nText.\n"
	files["company/Wiki/ideen/übersicht.md"] = "---\ntype: Thema\n---\n# Ideas\n\nAll ideas.\n"
	files["company/Wiki/ideen/idee-2.md"] = "---\ntype: Thema\nkategorie: office\nplus: many\nstatus: \"in Arbeit\"\n---\n# Idea 2\n\nText.\n"
	return files
}

// TestWikiFields: the import makes kategorie, von, plus, status, netzplan and netzplan_soll the fields of the page (a
// network plan by the file of the store, else file:<name>), an übersicht.md without a kind an overview; the export gives
// them back byte for byte unchanged, and writes only the keys whose field changed, a file by its name.
func TestWikiFields(t *testing.T) {
	database := open(t)
	ctx := tenant.With(context.Background(), tenant.Main)
	_, read := importWikiWith(t, database, fieldsCorpus(), nil)
	var warned []string
	for _, w := range read.Warnings {
		if !expectedWarning(w) {
			warned = append(warned, w)
		}
	}
	if len(warned) != 2 || !strings.Contains(warned[0]+warned[1], `plus "many" is no count`) || !strings.Contains(warned[0]+warned[1], `"soll.yaml" finds no file`) {
		t.Errorf("warnings: %q", warned)
	}
	at := wikiPages(t, database)
	idea, idea2, plan, overview := at["team/Wiki/ideen/idee-1.md"], at["company/Wiki/ideen/idee-2.md"], at["company/Wiki/netzplan.md"], at["company/Wiki/ideen/übersicht.md"]
	if f := idea.Fields; f.Category != "tools" || f.By != "CD" || f.Plus == nil || *f.Plus != 5 || f.Status != "offen" || idea.Description != "A better queue" {
		t.Errorf("idea: %+v", f)
	}
	if f := idea2.Fields; f.Plus != nil || f.Status != "in Arbeit" || f.Category != "office" {
		t.Errorf("idea 2: %+v", f)
	}
	manual := ""
	roots, _, err := database.AllFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var find func(n *db.FileNode)
	find = func(n *db.FileNode) {
		if n.Title == "manual.pdf" {
			manual = n.ID
		}
		for _, k := range n.Kids {
			find(k)
		}
	}
	for _, r := range roots {
		find(r)
	}
	if plan.Fields.NetPlan != "underdoc:"+manual || manual == "" || plan.Fields.NetPlanTarget != "file:soll.yaml" {
		t.Errorf("plan: %+v, manual %s", plan.Fields, manual)
	}
	if overview.PageKind != pagekind.Overview || at["company/Wiki/geräte/übersicht.md"].PageKind != pagekind.Reference {
		t.Errorf("kinds: %q %q", overview.PageKind, at["company/Wiki/geräte/übersicht.md"].PageKind)
	}

	want := fieldsCorpus()
	for k, v := range wikiExpected() {
		if _, ok := want[k]; ok {
			want[k] = v
		}
	}
	got, _ := exportWiki(t, database)
	compareFiles(t, got, want)

	// Changed fields: only their keys change; plus that was no count stays as it was.
	plus := 6
	if _, err := database.SetPageFields(ctx, idea.ID, anna.ID, db.Fields{Category: "tools", By: "EF", Plus: &plus}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SetPageFields(ctx, idea2.ID, anna.ID, db.Fields{Category: "office", Status: "erledigt"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SetPageFields(ctx, plan.ID, anna.ID, db.Fields{NetPlan: "underdoc:" + manual, NetPlanTarget: "underdoc:" + manual}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SetPageKind(ctx, overview.ID, anna.ID, pagekind.Overview); err != nil {
		t.Fatal(err)
	}
	got, _ = exportWiki(t, database)
	want["team/Wiki/ideen/idee-1.md"] = strings.Replace(strings.Replace(strings.Replace(want["team/Wiki/ideen/idee-1.md"], "von: CD\n", "von: EF\n", 1), "plus: 5\n", "plus: 6\n", 1), "status: offen\n", "", 1)
	want["company/Wiki/ideen/idee-2.md"] = strings.Replace(want["company/Wiki/ideen/idee-2.md"], `status: "in Arbeit"`, `status: "erledigt"`, 1)
	want["company/Wiki/netzplan.md"] = strings.Replace(want["company/Wiki/netzplan.md"], "netzplan_soll: soll.yaml", "netzplan_soll: manual.pdf", 1)
	compareFiles(t, got, want)
}

// TestFieldsRoundTrip: the export of UnderDoc writes the fields of a page as `fields:` in its front matter, and an import
// gives them back.
func TestFieldsRoundTrip(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first := open(t)
	team := shared(t, first, anna, "Team")
	page := must[db.Object](t)(first.CreatePage(ctx, anna, "Idea", team.ID))
	plus := 4
	want := db.Fields{Category: "tools", By: "AB", Plus: &plus, Status: "open: soon", NetPlan: "underdoc:abc", NetPlanTarget: "file:soll.yaml"}
	if _, err := first.SetPageFields(ctx, page.ID, anna.ID, want); err != nil {
		t.Fatal(err)
	}
	files := exportAll(t, first)
	text := subtree(files, "Team")["Idea.md"]
	if !strings.Contains(text, "fields:\n    category: tools\n") || !strings.Contains(text, "plus: 4\n") {
		t.Errorf("the page as exported:\n%s", text)
	}
	second := open(t)
	done := importDir(t, second, files, "Team", "anna")
	got := must[db.Fields](t)(second.PageFields(ctx, done.Top.ID, anna.ID))
	kids := must[[]db.Object](t)(second.Children(ctx, done.Top.ID, anna.ID))
	if len(kids) == 1 {
		got = must[db.Fields](t)(second.PageFields(ctx, kids[0].ID, anna.ID))
	}
	if got.Category != want.Category || got.By != want.By || got.Plus == nil || *got.Plus != 4 || got.Status != want.Status || got.NetPlan != want.NetPlan ||
		got.NetPlanTarget != want.NetPlanTarget {
		t.Errorf("the fields after the import: %+v", got)
	}
}
