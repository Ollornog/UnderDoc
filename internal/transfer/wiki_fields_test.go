// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// fieldsCorpus is the corpus with a network plan whose actual file lies in the store, an idea whose plus is a count, an
// idea whose plus names a person twice in square brackets, and the overview of the ideas without a kind of its own that
// turns its tables on and orders them.
func fieldsCorpus() map[string]string {
	files := wikiCorpus()
	files["company/Wiki/netzplan.md"] = "---\ntype: Thema\nnetzplan: datei:manual.pdf\nnetzplan_soll: soll.yaml\n---\n# Network\n\nText.\n"
	files["company/Wiki/ideen/übersicht.md"] = "---\ntype: Thema\nlists: here\nlists_sort: \"status=offen, -plus, title\"\n---\n# Ideas\n\nAll ideas.\n"
	files["company/Wiki/ideen/idee-2.md"] = "---\ntype: Thema\nkategorie: office\nplus: 7\nstatus: \"in Arbeit\"\n---\n# Idea 2\n\nText.\n"
	files["company/Wiki/ideen/idee-3.md"] = "---\ntype: Thema\nplus: [GH, gh, IJ]\n---\n# Idea 3\n\nText.\n"
	files["company/Wiki/ideen/idee-4.md"] = "---\ntype: Thema\nlists: Wiki/ideen\n---\n# Idea 4\n\nText.\n"
	files["company/Wiki/projekte/umbau.md"] = "---\ntype: Thema\nowner: CD\nfortschritt: \"60 %\"\nnaechster-schritt: \"" + nextStep + "\"\nstatus: offen\n---\n# Rebuild\n\nText.\n"
	files["company/Wiki/projekte/kabel.md"] = "---\ntype: Thema\nfortschritt: \"" + longProgress + "\"\n---\n# Cables\n\nText.\n"
	return files
}

// longProgress is a progress of 100 characters, longer than a short field (B-27).
var longProgress = strings.Repeat("half of the cables are in, ", 4)[:99] + "."

// nextStep is a next step longer than a short field, with a colon, a hash and quotes, as YAML has to quote it.
const nextStep = `Order the parts: two cables #3 and the 'small' switch, then ask EF whether the rack takes them before the end of the month, and write it down`

// TestWikiFields: the import makes kategorie, von, plus, status, netzplan, netzplan_soll, lists and lists_sort the fields
// of the page (a network plan by the file of the store, else file:<name>; plus the people apart by commas, in square
// brackets or not, each once), an übersicht.md without a kind an overview; the export gives them back byte for byte
// unchanged, and writes only the keys whose field changed, a file by its name, plus as the line had it. A count in
// plus, and lists that names no folder by its address, stay in the front matter only, with a warning (B-19).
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
	all := strings.Join(warned, "\n")
	if len(warned) != 3 || !strings.Contains(all, `plus "7" is a count`) || !strings.Contains(all, `"soll.yaml" finds no file`) ||
		!strings.Contains(all, `lists "Wiki/ideen" does not fit a field`) {
		t.Errorf("warnings: %q", warned)
	}
	at := wikiPages(t, database)
	idea, idea2, idea3, plan, overview := at["team/Wiki/ideen/idee-1.md"], at["company/Wiki/ideen/idee-2.md"], at["company/Wiki/ideen/idee-3.md"],
		at["company/Wiki/netzplan.md"], at["company/Wiki/ideen/übersicht.md"]
	if f := idea.Fields; f.Category != "tools" || f.By != "CD" || !slices.Equal(f.Plus, db.People{"CD", "EF"}) || f.Status != "offen" || idea.Description != "A better queue" {
		t.Errorf("idea: %+v", f)
	}
	if f := idea2.Fields; f.Plus != nil || f.Status != "in Arbeit" || f.Category != "office" {
		t.Errorf("idea 2: %+v", f)
	}
	if f := idea3.Fields; !slices.Equal(f.Plus, db.People{"GH", "IJ"}) {
		t.Errorf("idea 3, each person once: %+v", f)
	}
	if f := at["company/Wiki/ideen/idee-4.md"].Fields; !f.Empty() {
		t.Errorf("idea 4, lists by a path: %+v", f)
	}
	if f := overview.Fields; f.Lists != "here" || f.ListsSort != "status=offen, -plus, title" {
		t.Errorf("the overview: %+v", f)
	}
	// Who does what (T-194): owner, fortschritt and naechster-schritt, the next step longer than a short field.
	rebuild := at["company/Wiki/projekte/umbau.md"]
	if f := rebuild.Fields; f.Owner != "CD" || f.Progress != "60 %" || f.NextStep != nextStep || f.Status != "offen" || len([]rune(nextStep)) <= 80 {
		t.Errorf("the project: %+v", f)
	}
	// A progress of 100 characters is a field, not kept in the front matter only (B-27).
	if f := at["company/Wiki/projekte/kabel.md"].Fields; f.Progress != longProgress || len(longProgress) != 100 {
		t.Errorf("the long progress: %+v", f)
	}
	if got := must[db.Fields](t)(database.PageFields(ctx, idea3.ID, anna.ID)); !slices.Equal(got.Plus, db.People{"GH", "IJ"}) {
		t.Errorf("idea 3 as kept: %+v", got)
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

	// Changed fields: only their keys change; plus that was a count stays as it was, plus in brackets stays in them.
	if _, err := database.SetPageFields(ctx, idea.ID, anna.ID, db.Fields{Category: "tools", By: "EF", Plus: db.People{"CD", "EF", "GH"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SetPageFields(ctx, idea2.ID, anna.ID, db.Fields{Category: "office", Status: "erledigt"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SetPageFields(ctx, idea3.ID, anna.ID, db.Fields{Plus: db.People{"IJ"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SetPageFields(ctx, overview.ID, anna.ID, db.Fields{Lists: "here"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SetPageFields(ctx, plan.ID, anna.ID, db.Fields{NetPlan: "underdoc:" + manual, NetPlanTarget: "underdoc:" + manual}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SetPageKind(ctx, overview.ID, anna.ID, pagekind.Overview); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SetPageFields(ctx, rebuild.ID, anna.ID, db.Fields{Owner: "EF", Progress: "60 %", NextStep: "Ask: #4", Status: "offen"}); err != nil {
		t.Fatal(err)
	}
	got, _ = exportWiki(t, database)
	want["team/Wiki/ideen/idee-1.md"] = strings.Replace(strings.Replace(strings.Replace(want["team/Wiki/ideen/idee-1.md"], "von: CD\n", "von: EF\n", 1), "plus: CD, EF\n", "plus: CD, EF, GH\n", 1), "status: offen\n", "", 1)
	want["company/Wiki/ideen/idee-2.md"] = strings.Replace(want["company/Wiki/ideen/idee-2.md"], `status: "in Arbeit"`, `status: "erledigt"`, 1)
	want["company/Wiki/ideen/idee-3.md"] = strings.Replace(want["company/Wiki/ideen/idee-3.md"], "plus: [GH, gh, IJ]", "plus: [IJ]", 1)
	want["company/Wiki/ideen/übersicht.md"] = strings.Replace(want["company/Wiki/ideen/übersicht.md"], "lists_sort: \"status=offen, -plus, title\"\n", "", 1)
	want["company/Wiki/netzplan.md"] = strings.Replace(want["company/Wiki/netzplan.md"], "netzplan_soll: soll.yaml", "netzplan_soll: manual.pdf", 1)
	want["company/Wiki/projekte/umbau.md"] = strings.Replace(strings.Replace(want["company/Wiki/projekte/umbau.md"], "owner: CD\n", "owner: EF\n", 1),
		`naechster-schritt: "`+nextStep+`"`, `naechster-schritt: "Ask: #4"`, 1)
	compareFiles(t, got, want)
}

// TestFieldsRoundTrip: the export of UnderDoc writes the fields of a page as `fields:` in its front matter, plus as a
// list of people, and an import gives them back; an export from before B-19 with plus as a count reads as no one.
func TestFieldsRoundTrip(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first := open(t)
	team := shared(t, first, anna, "Team")
	page := must[db.Object](t)(first.CreatePage(ctx, anna, "Idea", team.ID))
	want := db.Fields{Category: "tools", By: "AB", Plus: db.People{"AB", "Cé"}, Status: "open: soon", NetPlan: "underdoc:abc", NetPlanTarget: "file:soll.yaml",
		Lists: "here", ListsSort: "-plus", Owner: "CD", Progress: "half: done", NextStep: nextStep}
	if _, err := first.SetPageFields(ctx, page.ID, anna.ID, want); err != nil {
		t.Fatal(err)
	}
	files := exportAll(t, first)
	text := subtree(files, "Team")["Idea.md"]
	if !strings.Contains(text, "fields:\n    category: tools\n") || !strings.Contains(text, "plus:\n        - AB\n        - Cé\n") {
		t.Errorf("the page as exported:\n%s", text)
	}
	imported := func(files fstest.MapFS) db.Fields {
		t.Helper()
		second := open(t)
		done := importDir(t, second, files, "Team", "anna")
		got := must[db.Fields](t)(second.PageFields(ctx, done.Top.ID, anna.ID))
		kids := must[[]db.Object](t)(second.Children(ctx, done.Top.ID, anna.ID))
		if len(kids) == 1 {
			got = must[db.Fields](t)(second.PageFields(ctx, kids[0].ID, anna.ID))
		}
		return got
	}
	if got := imported(files); got.Category != want.Category || got.By != want.By || !slices.Equal(got.Plus, want.Plus) || got.Status != want.Status ||
		got.NetPlan != want.NetPlan || got.NetPlanTarget != want.NetPlanTarget || got.Lists != "here" || got.ListsSort != "-plus" ||
		got.Owner != "CD" || got.Progress != "half: done" || got.NextStep != nextStep {
		t.Errorf("the fields after the import: %+v", got)
	}
	// The same page as an export before B-19 wrote it.
	for name, f := range files {
		if strings.HasSuffix(name, "Idea.md") {
			files[name] = &fstest.MapFile{Data: []byte(strings.Replace(string(f.Data), "plus:\n        - AB\n        - Cé\n", "plus: 4\n", 1))}
		}
	}
	if got := imported(files); got.Plus != nil || got.Category != "tools" {
		t.Errorf("an old export with a count: %+v", got)
	}
}
