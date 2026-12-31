// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Ollornog/UnderDoc/internal/datapage"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// refsManifest names the key client of the front matter as the reference field customer (T-195): its values are the
// pages below Wiki/clients, only the cases count (a page of a year, or the overview of a large case in a folder of its
// own), and the overview of the cases gets the list of them all.
const refsManifest = `format: 1
spaces:
    - dir: company
      ref: firma
      title: Company
refs:
    - key: client
      field: customer
      folder: Wiki/clients
      prefix: region
      pages:
        - Wiki/cases/*/*.md
        - Wiki/cases/*/*/übersicht.md
      list: Wiki/cases/übersicht.md
`

// refsClients are the eleven clients of the corpus, each with a page; the last is a folder with its overview.
var refsClients = []string{"alpha-pool", "beta-hall", "gamma-works", "delta-school", "epsilon-farm", "zeta-clinic", "eta-library",
	"theta-museum", "iota-harbor", "kappa-depot", "lambda-stadium"}

// refsCase is a case of the corpus: its path, its value of client as written, and the clients that value names.
type refsCase struct {
	path, value string
	names       []string
}

// refsCases are the nine cases: eight of a page, one large in a folder; eleven values of client in all, written in each
// form the wiki reads (quoted, with the folder in front as a whole or by its last name, with .md, with slashes around,
// apart by commas, in square brackets, a folder by its overview). Each description holds a colon and a blank unquoted.
var refsCases = []refsCase{
	{"Wiki/cases/2025/01-pump.md", "alpha-pool", []string{"alpha-pool"}},
	{"Wiki/cases/2025/02-roof.md", `"beta-hall"`, []string{"beta-hall"}},
	{"Wiki/cases/2025/03-light.md", "Wiki/clients/gamma-works.md", []string{"gamma-works"}},
	{"Wiki/cases/2026/01-door.md", "clients/delta-school", []string{"delta-school"}},
	{"Wiki/cases/2026/02-fence.md", "epsilon-farm, zeta-clinic", []string{"epsilon-farm", "zeta-clinic"}},
	{"Wiki/cases/2026/03-heat.md", "[eta-library, theta-museum]", []string{"eta-library", "theta-museum"}},
	{"Wiki/cases/2026/04-water.md", "/iota-harbor/", []string{"iota-harbor"}},
	{"Wiki/cases/2026/05-gate.md", "'kappa-depot'", []string{"kappa-depot"}},
	{"Wiki/cases/2026/06-arena/übersicht.md", "lambda-stadium/übersicht", []string{"lambda-stadium"}},
}

// refsCorpus is a wiki of one space with clients and cases (invented): the cases name their clients in client; the
// pages below the large case name its client too but are no cases; a client page holds a section of cases written by
// hand and one the wiki computes, which the import leaves out.
func refsCorpus() map[string]string {
	files := map[string]string{WikiManifest: refsManifest}
	for i, c := range refsClients {
		name := "company/Wiki/clients/" + c + ".md"
		if i == len(refsClients)-1 {
			name = "company/Wiki/clients/" + c + "/übersicht.md"
		}
		files[name] = "---\ntype: Thema\n---\n# Client " + c + "\n\nA client.\n"
	}
	files["company/Wiki/clients/alpha-pool.md"] = "---\ntype: Thema\n---\n# Client alpha-pool\n\nA client.\n\n## Cases\n\nWritten by hand.\n\n" +
		"## Cases (automatisch)\n\n- [Pump](../cases/2025/01-pump.md)\n"
	for i, c := range refsCases {
		files["company/"+c.path] = fmt.Sprintf("---\ntype: Thema\nstatus: aktiv\nclient: %s\ndescription: Case %d: what was done\n---\n# Case %d\n\nText.\n", c.value, i+1, i+1)
	}
	for _, sub := range []string{"a", "b", "c", "d"} {
		files["company/Wiki/cases/2026/06-arena/"+sub+".md"] = "---\ntype: Thema\nclient: lambda-stadium\n---\n# Part " + sub + "\n\nText.\n"
	}
	files["company/Wiki/cases/übersicht.md"] = "---\ntype: Thema\n---\n# Cases\n\nHow a case is written.\n\n## Alle Vorgänge (automatisch)\n\n- old\n"
	return files
}

// TestWikiRefs: the import makes client the reference field customer of each case (9 cases, 11 values, each finding
// its client's page, 0 regions, 0 without a page), the pages below a large case none; the client lists its cases, the
// last first; the overview of the cases gets one table of them all; the export gives the wiki back as it came, without
// the sections the wiki computes and without the table.
func TestWikiRefs(t *testing.T) {
	database := open(t)
	ctx := tenant.With(context.Background(), tenant.Main)
	files := refsCorpus()
	_, read := importWikiWith(t, database, files, nil)
	for _, w := range read.Warnings {
		if !strings.Contains(w, "(automatisch)\" was left out") {
			t.Errorf("unexpected warning: %s", w)
		}
	}
	at := wikiPages(t, database)
	clientOf := map[string]string{}
	for i, c := range refsClients {
		name := "company/Wiki/clients/" + c + ".md"
		if i == len(refsClients)-1 {
			name = "company/Wiki/clients/" + c + "/übersicht.md"
		}
		if at[name] == nil {
			t.Fatalf("no page %s", name)
		}
		clientOf[at[name].ID] = c
	}
	values, regions, without := 0, 0, 0
	for _, c := range refsCases {
		p := at["company/"+c.path]
		var got []string
		for _, r := range p.Fields.Refs {
			switch {
			case r.Key == "region":
				regions++
			case r.To == "":
				without++
			default:
				values++
				got = append(got, clientOf[r.To])
			}
		}
		if !slices.Equal(got, c.names) {
			t.Errorf("%s: %v, want %v (%+v)", c.path, got, c.names, p.Fields.Refs)
		}
		if p.Fields.Status != "aktiv" || !strings.HasPrefix(p.Description, "Case ") || !strings.Contains(p.Description, ": what was done") {
			t.Errorf("%s: %+v %q", c.path, p.Fields, p.Description)
		}
	}
	if values != 11 || regions != 0 || without != 0 {
		t.Errorf("%d values, %d regions, %d without a page", values, regions, without)
	}
	for _, sub := range []string{"a", "b", "c", "d"} {
		if p := at["company/Wiki/cases/2026/06-arena/"+sub+".md"]; len(p.Fields.Refs) != 0 {
			t.Errorf("a page below the large case counts: %+v", p.Fields.Refs)
		}
	}
	// The client lists its cases; the large case once, by its overview.
	alpha := at["company/Wiki/clients/alpha-pool.md"]
	named := must[[]db.NamedPage](t)(database.NamedBy(ctx, alpha.ID, anna.ID))
	if len(named) != 1 || named[0].Title != "Case 1" || named[0].Key != "customer" {
		t.Errorf("alpha's cases: %+v", named)
	}
	lambda := at["company/Wiki/clients/lambda-stadium/übersicht.md"]
	if named := must[[]db.NamedPage](t)(database.NamedBy(ctx, lambda.ID, anna.ID)); len(named) != 1 || named[0].Title != "Case 9" {
		t.Errorf("lambda's cases: %+v", named)
	}
	// The hand-written section of cases stays.
	if !slices.ContainsFunc(alpha.Blocks, func(b db.Block) bool { return strings.Contains(b.Body, "Written by hand") }) {
		t.Errorf("the hand-written cases: %+v", alpha.Blocks)
	}
	// The overview of the cases has the table of them all: the pages with customer, the last first.
	list := at["company/Wiki/cases/übersicht.md"]
	var tables []datapage.Spec
	for _, b := range list.Blocks {
		if datapage.IsBlock(b.Body) {
			tables = append(tables, must[datapage.Spec](t)(datapage.Parse(b.Body)))
		}
	}
	if len(tables) != 1 || tables[0].Source.Get(datapage.KeySource) != db.AllSpaces || tables[0].Source.Get(datapage.KeyFilter) != "customer" ||
		tables[0].Source.Get(datapage.KeySort) != "-place" || !strings.Contains(tables[0].Source.Get(datapage.KeyColumns), "customer") {
		t.Errorf("the list of cases: %+v", tables)
	}
	rows, _, err := database.QueryPages(ctx, db.AllSpaces, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	var cases []db.PageRow
	for _, r := range rows {
		if r.Cell("customer") != "" {
			cases = append(cases, r)
		}
	}
	datapage.SortRows(must[datapage.Sort](t)(datapage.ParseSort("-place")), cases, db.PageRow.Cell)
	if len(cases) != 9 || cases[0].Title != "Case 9" || cases[8].Title != "Case 1" || cases[4].Cell("customer") != "Client epsilon-farm, Client zeta-clinic" {
		var titles []string
		for _, c := range cases {
			titles = append(titles, c.Title+" "+c.Cell("customer"))
		}
		t.Errorf("all cases: %v", titles)
	}

	// The export: the wiki as it came, without what the wiki computes; nothing of the table, nothing of the references.
	want := maps.Clone(files)
	want["company/Wiki/clients/alpha-pool.md"] = strings.Replace(want["company/Wiki/clients/alpha-pool.md"], "## Cases (automatisch)\n\n- [Pump](../cases/2025/01-pump.md)\n", "", 1)
	want["company/Wiki/cases/übersicht.md"] = strings.Replace(want["company/Wiki/cases/übersicht.md"], "## Alle Vorgänge (automatisch)\n\n- old\n", "", 1)
	got, written := exportWiki(t, database)
	if len(written.Warnings) > 0 {
		t.Errorf("warnings of the export: %v", written.Warnings)
	}
	compareFiles(t, got, want)
}

// TestRefsRoundTrip: the export of UnderDoc carries the reference fields, and an import names the pages they named by
// the IDs those got; one that named a page that did not come along keeps its name alone.
func TestRefsRoundTrip(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first := open(t)
	team := shared(t, first, anna, "Team")
	customer := must[db.Object](t)(first.CreatePage(ctx, anna, "Customer", team.ID))
	elsewhere := shared(t, first, anna, "Elsewhere")
	away := must[db.Object](t)(first.CreatePage(ctx, anna, "Away", elsewhere.ID))
	c := must[db.Object](t)(first.CreatePage(ctx, anna, "Case", team.ID))
	if _, err := first.SetPageFields(ctx, c.ID, anna.ID, db.Fields{Status: "open", Refs: []db.FieldRef{{Key: "customer", To: customer.ID, Name: "the-customer"},
		{Key: "region", To: away.ID, Name: "away"}}}); err != nil {
		t.Fatal(err)
	}
	files := exportAll(t, first)
	if text := subtree(files, "Team")["Case.md"]; !strings.Contains(text, "refs:\n") {
		t.Errorf("the case as exported:\n%s", text)
	}
	// Only Team comes into a database of its own: Away does not come along.
	second := open(t)
	done := importDir(t, second, files, "Team", "anna")
	byTitle := map[string]string{}
	for _, k := range must[[]db.Object](t)(second.Children(ctx, done.Top.ID, anna.ID)) {
		byTitle[k.Title] = k.ID
	}
	got := must[db.Fields](t)(second.PageFields(ctx, byTitle["Case"], anna.ID)).Refs
	if len(got) != 2 || got[0] != (db.FieldRef{Key: "customer", To: byTitle["Customer"], Name: "the-customer"}) || got[1] != (db.FieldRef{Key: "region", Name: "away"}) {
		t.Errorf("after the import: %+v (%v)", got, byTitle)
	}
}

// TestWikiRefsPrefix:a value a/b names the page of a/b and, with a prefix, the page of a as the field region; a folder
// above it without a page names nothing; a value that finds no page keeps its name, is named in the warnings and by
// the check; a manifest whose refs do not read stops the import. The same for a wiki of one space, by WikiOptions.
func TestWikiRefsPrefix(t *testing.T) {
	database := open(t)
	ctx := tenant.With(context.Background(), tenant.Main)
	refs := []WikiRefField{{Key: "client", Field: "customer", Folder: "Wiki/clients", Prefix: "region"}}
	fsys := fstest.MapFS{
		"Wiki/clients/north.md":            {Data: []byte("# North\n\nA region.\n")},
		"Wiki/clients/north/alpha-pool.md": {Data: []byte("# Alpha pool\n\nA client.\n")},
		"Wiki/clients/south/beta-hall.md":  {Data: []byte("# Beta hall\n\nA client in a region without a page.\n")},
		"Wiki/cases/one.md":                {Data: []byte("---\nclient: north/alpha-pool\n---\n# One\n\nText.\n")},
		"Wiki/cases/two.md":                {Data: []byte("---\nclient: south/beta-hall, nobody-ltd\n---\n# Two\n\nText.\n")},
		"Wiki/clients/gamma-works.md":      {Data: []byte("---\nclient: gamma-works\n---\n# Self\n\nNames itself.\n")},
	}
	read, err := ReadWiki(fsys, WikiOptions{Title: "Office", Refs: refs})
	if err != nil {
		t.Fatal(err)
	}
	var warned []string
	for _, w := range read.Warnings {
		if strings.Contains(w, "finds no page") {
			warned = append(warned, w)
		}
	}
	if len(warned) != 2 || !strings.Contains(warned[0]+warned[1], `client "nobody-ltd" finds no page`) || !strings.Contains(warned[0]+warned[1], `client "gamma-works" finds no page`) {
		t.Errorf("warnings: %q", read.Warnings)
	}
	read.Set.Have = func(string) bool { return false }
	done, err := database.ImportAll(ctx, "anna", read.Set)
	if err != nil {
		t.Fatal(err)
	}
	byTitle := map[string]db.Object{}
	var walk func(id string)
	walk = func(id string) {
		for _, k := range must[[]db.Object](t)(database.Children(ctx, id, anna.ID)) {
			byTitle[k.Title] = k
			walk(k.ID)
		}
	}
	walk(done.Top.ID)
	fields := func(title string) db.Fields {
		return must[db.Fields](t)(database.PageFields(ctx, byTitle[title].ID, anna.ID))
	}
	if got := fields("One").Refs; len(got) != 2 || got[0] != (db.FieldRef{Key: "customer", To: byTitle["Alpha pool"].ID, Name: "north/alpha-pool"}) ||
		got[1] != (db.FieldRef{Key: "region", To: byTitle["North"].ID, Name: "north"}) {
		t.Errorf("one: %+v", got)
	}
	if got := fields("Two").Refs; len(got) != 2 || got[0].To != byTitle["Beta hall"].ID || got[1] != (db.FieldRef{Key: "customer", Name: "nobody-ltd"}) {
		t.Errorf("two: %+v", got)
	}
	if got := fields("Self").Refs; len(got) != 1 || got[0].To != "" {
		t.Errorf("a page that names itself: %+v", got)
	}
	north := must[[]db.NamedPage](t)(database.NamedBy(ctx, byTitle["North"].ID, anna.ID))
	if len(north) != 1 || north[0].Key != "region" || north[0].Title != "One" {
		t.Errorf("the region: %+v", north)
	}
	found := must[[]pagekind.Finding](t)(database.Findings(ctx, byTitle["Two"].ID, anna.ID))
	if !slices.ContainsFunc(found, func(f pagekind.Finding) bool {
		return f.Code == pagekind.CodeRef && f.Message == `The field customer names "nobody-ltd", which has no page.`
	}) {
		t.Errorf("the check: %+v", found)
	}

	for name, bad := range map[string][]WikiRefField{
		"a key twice":          {{Key: "client", Field: "customer"}, {Key: "client", Field: "owner_of"}},
		"a field of the page":  {{Key: "status", Field: "customer"}},
		"a column as field":    {{Key: "client", Field: "title"}},
		"no field":             {{Key: "client"}},
		"the prefix the field": {{Key: "client", Field: "customer", Prefix: "customer"}},
		"a bad pattern":        {{Key: "client", Field: "customer", Pages: []string{"[a"}}},
		"a list no page":       {{Key: "client", Field: "customer", List: "Wiki/cases"}},
	} {
		if _, err := ReadWiki(fsys, WikiOptions{Title: "Office", Refs: bad}); err == nil {
			t.Errorf("%s: read", name)
		}
	}
}
