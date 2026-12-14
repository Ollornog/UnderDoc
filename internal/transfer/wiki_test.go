// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// The synthetic wiki of the round trip (T-28): it imitates the forms of a team wiki that is to move in, with nothing of
// its content. Three spaces that link each other, the third archived. The German words are the format of such a wiki.

const wikiManifestText = `format: 1
spaces:
    - dir: company
      ref: firma
      title: Company
      description: 'Everything: for everyone'
      created: "2025-01-01"
    - dir: team
      ref: team
      title: Team
      tab: Teams
    - dir: dept-xy
      ref: abt:XY
      title: 'Department: XY'
      archived: "2026-10-01"
`

// The tests name the files of a space as <dir>/<path>; on disk they lie in spaces/<dir>/repo/<path>.
var wikiDirs = []string{"company", "team", "dept-xy", "ich-ab"}

func onDisk(name string) string {
	dir, rest, ok := strings.Cut(name, "/")
	if ok && slices.Contains(wikiDirs, dir) {
		return SpacesDir + "/" + dir + "/repo/" + rest
	}
	return name
}

func fromDisk(name string) string {
	if rest, ok := strings.CutPrefix(name, SpacesDir+"/"); ok {
		if dir, file, ok := strings.Cut(rest, "/repo/"); ok {
			return dir + "/" + file
		}
	}
	return name
}

// wikiCorpus is the wiki as it lies in Git, automatic sections included.
func wikiCorpus() map[string]string {
	return map[string]string{
		WikiManifest: wikiManifestText,
		// A system page without front matter and without a heading.
		"company/README.md": "Company wiki.\n\nStart at [the start page](start.md).\n",
		// A system page that ends without a line end.
		"company/offene-punkte.md":           "# Open points\n\n- none",
		"company/.gitignore":                 "*.tmp\n",
		"company/.github/workflows/lint.yml": "name: lint\non: push\n",
		"company/.umzuege":                   "Wiki/alt.md\tWiki/geräte/übersicht.md\nWiki/old-dir\tWiki/geräte\n",
		"company/start.md": "---\ntype: Register\nstatus: aktiv\ndescription: \"Start: where everything begins\"\n---\n" +
			"# Start\n\nTags: #start #overview\n\nOne or two sentences for people.\n\n" +
			"## Links\n\n" +
			"- [Devices](Wiki/geräte/übersicht.md) and [the folder](Wiki/geräte/) and [moved](Wiki/alt.md)\n" +
			"- [Notes of the team](team:Wiki/notes.md#first-steps) and [the plan](abt:XY:Wiki/plan.md)\n" +
			"- [Outside](https://example.org/a_(b)) and [a manual](datei:manual.pdf#page=3)\n" +
			"- [[drucker]] and [[geräte-übersicht|the devices]] and [[nothing here]]\n" +
			"- [Broken](Wiki/none.md) and [top](#links)\n\n" +
			"## Verweise hierher (automatisch)\n\n- [x](y.md)\n\n" +
			"## Last words\n\nEnd.\n\n" +
			"## Seiten je Tag (automatisch)\n\n- start\n",
		"company/Wiki/geräte.md": "---\ntype: Thema\n---\n# Devices beside the folder\n\nA page with the name of a folder.\n",
		// Old line ends, a check, numbers, and the front matter of a data page that UnderDoc keeps as it is.
		"company/Wiki/geräte/übersicht.md": strings.ReplaceAll("---\nid: geräte-übersicht\ntype: Thema\nart: referenz\nstatus: aktiv\n"+
			"description: Devices of the office\ngeprüft: AB 2026-11-02\nowner: AB\nplus: 3\n"+
			"daten: datei:list.csv\ndaten_titel: All devices\ndaten_filter: Typ=Laser|Typ~Ink&!Raum\n"+
			"daten_spalten: Name, Größe in cm, Raum\ndaten2: other.csv\ndaten2_spalten: \"fixed\", src:field\n---\n"+
			"# Devices\n\nTags: #devices\n\n"+
			"| Name | Command | Note |\n|---|---|---|\n"+
			"| <!-- part t1 -->Printer<!-- /part t1 --> | `lp -d a|b` | one<br>two |\n"+
			"| Scanner | `scan <Anlage>` | <!-- part t2 name=\"limit\" -->20 pages<!-- /part t2 --> |\n\n"+
			"## Steps\n\n1. Open the lid.\n\n   ![Lid](datei:lid.png)\n\n2. Put in <nummer> sheets.\n"+
			"   - <!-- part t3 -->a point<!-- /part t3 -->\n\n"+
			"See [old](../alt.md) and [old folder](../old-dir/übersicht.md).\n", "\n", "\r\n"),
		// Embeddings by `id:`, a code block with what looks like a heading and a link, three blank lines, no line end at
		// the end.
		"company/Wiki/geräte/drucker.md": "---\nid: drucker\ntype: Regeln\nart: anleitung\ndescription: 'Quoted: single'\n---\n" +
			"# Printer\n\n::embed{ref=\"geräte-übersicht\"}\n\nThe limit is :embed{ref=\"geräte-übersicht#t2\"} and " +
			"[a heading](übersicht.md#abc---def-12072022).\n\n\n\n" +
			"### Code\n\n```powershell\n## not a heading\n[x](übersicht.md)\n```\n\n" +
			"#### Small\n\nText with <ip> and <Kunde>.",
		"team/Wiki/notes.md": "---\ntype: Thema\n---\n# Notes\n\n## First steps\n\nBack to [the printer](firma:Wiki/geräte/drucker.md).\n\n" +
			"## Eingebettet in (automatisch)\n\n- y\n",
		"team/Wiki/ideen/idee-1.md": "---\ntype: Thema\nkategorie: tools\nvon: CD\ndescription: A better queue\nplus: 5\nstatus: offen\n---\n" +
			"# Idea one\n\nText.\n",
		"team/Wiki/netz/plan.md": "---\ntype: Plan\nnetzplan: net.yaml\nnetzplan_soll: net-target.yaml\n---\n# Network\n\n" +
			"## Netzplan (automatisch)\n\n| a | b |\n",
		// A byte order mark, Latin-1, a leading blank line, an empty front matter.
		"team/Wiki/bom.md":     "\xef\xbb\xbf# With a mark\n\nText.\n",
		"team/Wiki/latin.md":   "# Caf\xe9\n\nNa\xefve text.\n",
		"team/Wiki/leading.md": "\n\n# Leading\n\nText.\n",
		"team/Wiki/empty.md":   "---\n---\n# Empty front\n",
		"team/log.md":          "# Log\n\n## 2026-12-01\n\n- started\n",
		"dept-xy/Wiki/plan.md": "---\ntype: Plan\n---\n# Plan of XY\n\nSee [notes](team:Wiki/notes.md) and [start](firma:start.md).\n",
		"dept-xy/Wiki/vorgänge/2026/wo-1-a-b/bericht.md": "---\ntype: Thema\n---\n# Report\n\nText.\n",
	}
}

// wikiExpected is what the export must write: the wiki without its automatic sections.
func wikiExpected() map[string]string {
	want := wikiCorpus()
	want["company/start.md"] = strings.Replace(strings.Replace(want["company/start.md"],
		"## Verweise hierher (automatisch)\n\n- [x](y.md)\n\n", "", 1), "## Seiten je Tag (automatisch)\n\n- start\n", "", 1)
	want["team/Wiki/notes.md"] = strings.Replace(want["team/Wiki/notes.md"], "## Eingebettet in (automatisch)\n\n- y\n", "", 1)
	want["team/Wiki/netz/plan.md"] = strings.Replace(want["team/Wiki/netz/plan.md"], "## Netzplan (automatisch)\n\n| a | b |\n", "", 1)
	return want
}

func mapFS(files map[string]string) fstest.MapFS {
	out := fstest.MapFS{}
	for name, text := range files {
		out[onDisk(name)] = &fstest.MapFile{Data: []byte(text)}
	}
	return out
}

// expectedWarning tells the warnings the corpus brings on purpose.
func expectedWarning(w string) bool {
	return strings.Contains(w, "(automatisch)\" was left out") || strings.Contains(w, "link [[nothing here]] finds no page") ||
		strings.Contains(w, "link to Wiki/none.md finds no page")
}

// importWiki reads the corpus and imports it as anna; only the expected warnings may come.
func importWiki(t *testing.T, database *db.DB, files map[string]string) db.Imported {
	t.Helper()
	done, read := importWikiWith(t, database, files, nil)
	for _, w := range read.Warnings {
		if !expectedWarning(w) {
			t.Errorf("unexpected warning: %s", w)
		}
	}
	return done
}

// importWikiWith reads the corpus with accounts bound by their lasting IDs and imports it as anna.
func importWikiWith(t *testing.T, database *db.DB, files map[string]string, person Person) (db.Imported, WikiImport) {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	read, err := ReadWiki(mapFS(files), WikiOptions{Person: person})
	if err != nil {
		t.Fatal(err)
	}
	done, err := database.ImportAll(ctx, "anna", read.Set)
	if err != nil {
		t.Fatal(err)
	}
	return done, read
}

func exportWiki(t *testing.T, database *db.DB) (map[string]string, WikiWritten) {
	t.Helper()
	shared, private, err := database.Everything(tenant.With(context.Background(), tenant.Main))
	if err != nil {
		t.Fatal(err)
	}
	spaces := shared
	for _, p := range private {
		spaces = append(spaces, p.Node)
	}
	files := map[string]string{}
	done, err := WriteWiki(spaces, func(name string, data []byte) error {
		name = fromDisk(name)
		if _, twice := files[name]; twice {
			t.Errorf("%s written twice", name)
		}
		files[name] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files, done
}

func compareFiles(t *testing.T, got, want map[string]string) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if g, ok := got[name]; !ok {
			t.Errorf("%s is missing in the export", name)
		} else if g != want[name] {
			t.Errorf("%s differs: %s", name, firstDifference(want[name], g))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[name]; !ok {
			t.Errorf("%s is in the export but not in the wiki", name)
		}
	}
}

// TestWikiRoundTrip: a team wiki imported and exported again comes back byte for byte, without its automatic sections
// (T-28).
func TestWikiRoundTrip(t *testing.T) {
	database := open(t)
	done := importWiki(t, database, wikiCorpus())
	if len(done.Tops) != 3 || !done.Tops[2].Archived || done.Tops[0].Archived {
		t.Fatalf("spaces %+v, want three, the third archived", done.Tops)
	}
	got, written := exportWiki(t, database)
	if len(written.Warnings) > 0 {
		t.Errorf("warnings of the export: %v", written.Warnings)
	}
	compareFiles(t, got, wikiExpected())
}

// wikiPages reads the pages and folders of the database by the path they came from in their space.
func wikiPages(t *testing.T, database *db.DB) map[string]*db.Node {
	t.Helper()
	shared, private, err := database.Everything(tenant.With(context.Background(), tenant.Main))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range private {
		shared = append(shared, p.Node)
	}
	out := map[string]*db.Node{}
	var walk func(n *db.Node, area string)
	walk = func(n *db.Node, area string) {
		var src wikiSource
		_ = json.Unmarshal(n.Source, &src)
		if src.Area != nil {
			area = src.Area.Dir
		}
		if src.Path != "" {
			out[area+"/"+src.Path] = n
		}
		for _, k := range n.Kids {
			walk(k, area)
		}
	}
	for _, s := range shared {
		walk(s, "")
	}
	return out
}

// TestWikiAfterChanges: what changed in UnderDoc after the import is written in the form of the wiki, and only that
// changes in the files: a new title, kind or tags, a moved page (with a line of the moves), a new block, a new page with
// a link, and links to a page that moved.
func TestWikiAfterChanges(t *testing.T) {
	database := open(t)
	ctx := tenant.With(context.Background(), tenant.Main)
	importWiki(t, database, wikiCorpus())
	at := wikiPages(t, database)
	printer, overview, start, notes, folder := at["company/Wiki/geräte/drucker.md"], at["company/Wiki/geräte/übersicht.md"],
		at["company/start.md"], at["team/Wiki/notes.md"], at["company/Wiki/geräte"]
	wiki := folder.Parent
	if _, err := database.Rename(ctx, printer.ID, anna.ID, "Printer and copier"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Move(ctx, printer.ID, anna.ID, wiki, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SetPageKind(ctx, overview.ID, anna.ID, pagekind.HowTo); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SetTags(ctx, start.ID, anna.ID, []string{"start"}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.AddBlock(ctx, notes.ID, anna.ID, notes.Blocks[len(notes.Blocks)-1].ID, "Added."); err != nil {
		t.Fatal(err)
	}
	made, err := database.CreatePage(ctx, anna, "New page", wiki)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.AddBlock(ctx, made.ID, anna.ID, "", "See [devices](/o/"+overview.ID+") and [the team](/o/"+notes.ID+")."); err != nil {
		t.Fatal(err)
	}
	got, written := exportWiki(t, database)
	if len(written.Warnings) > 0 {
		t.Errorf("warnings of the export: %v", written.Warnings)
	}
	want := wikiExpected()
	delete(want, "company/Wiki/geräte/drucker.md")
	want["company/Wiki/drucker.md"] = strings.Replace(wikiCorpus()["company/Wiki/geräte/drucker.md"], "# Printer\n", "# Printer and copier\n", 1)
	// The links of the moved page were relative to where it lay; they follow it, the anchor stays.
	want["company/Wiki/drucker.md"] = strings.Replace(want["company/Wiki/drucker.md"], "](übersicht.md#abc", "](geräte/übersicht.md#abc", 1)
	want["company/.umzuege"] += "Wiki/geräte/drucker.md\tWiki/drucker.md\n"
	want["company/Wiki/geräte/übersicht.md"] = strings.Replace(want["company/Wiki/geräte/übersicht.md"], "art: referenz", "art: anleitung", 1)
	want["company/start.md"] = strings.Replace(strings.Replace(want["company/start.md"], "Tags: #start #overview", "Tags: #start", 1),
		"[[drucker]]", "[Printer](Wiki/drucker.md)", 1)
	want["team/Wiki/notes.md"] = strings.Replace(want["team/Wiki/notes.md"], "(firma:Wiki/geräte/drucker.md).\n\n", "(firma:Wiki/drucker.md).\n\nAdded.\n", 1)
	want["company/Wiki/new-page.md"] = "# New page\n\nSee [devices](geräte/übersicht.md) and [the team](team:Wiki/notes.md).\n"
	compareFiles(t, got, want)
}

// TestWikiRender: the parts of the front matter and the opening lines a change in UnderDoc reaches, written as the wiki
// writes them, and nothing else touched.
func TestWikiRender(t *testing.T) {
	src := &pageSource{Front: "---\ntype: Thema\nart: referenz\ndescription: \"Old: one\"\nowner: AB\n---\n", Type: "Thema", Art: "referenz",
		Description: "Old: one", TitleLine: "#  Title  ", TitleGap: 1, TagsLine: "Tags: #a  #b", TagsGap: 3, Tags: []string{"a", "b"},
		Blocks: map[string]blockSource{"b1": {Gap: 0}}}
	self := &wikiTarget{ID: "p", Path: "x.md"}
	render := func(n *db.Node) string {
		return string((&renderer{index: newWikiIndex()}).page(n, src, self, "Title"))
	}
	base := db.Node{Object: db.Object{Title: "Title", PageKind: pagekind.Reference, Description: "Old: one", Tags: []string{"a", "b"}},
		Blocks: []db.Block{{ID: "b1", Body: "Text"}}}
	if got, want := render(&base), src.Front+"#  Title  \nTags: #a  #b\n\n\nText"; got != want {
		t.Errorf("unchanged:\n%q\nwant\n%q", got, want)
	}
	for _, c := range []struct {
		change func(n *db.Node)
		want   string
	}{
		{func(n *db.Node) { n.Description = "New: two" }, "description: \"New: two\"\n"},
		{func(n *db.Node) { n.Description = "plain" }, "description: \"plain\"\n"}, // the line had quotes, it keeps them
		{func(n *db.Node) { n.Description = "" }, "---\ntype: Thema\nart: referenz\nowner: AB\n---\n"},
		{func(n *db.Node) { n.PageKind = "" }, "---\ntype: Thema\ndescription: \"Old: one\"\nowner: AB\n---\n"},
		{func(n *db.Node) { n.PageKind = pagekind.Register }, "---\ntype: Register\ndescription"},
		{func(n *db.Node) { n.Title = "Other" }, "# Other\nTags"},
		{func(n *db.Node) { n.Tags = []string{"c"} }, "\nTags: #c\n\n\nText"},
		{func(n *db.Node) { n.Tags = nil }, "#  Title  \nText"},
		{func(n *db.Node) { n.Blocks = append(n.Blocks, db.Block{ID: "b2", Body: "More"}) }, "Text\n\nMore\n"},
	} {
		n := base
		n.Tags = slices.Clone(base.Tags)
		n.Blocks = slices.Clone(base.Blocks)
		c.change(&n)
		if got := render(&n); !strings.Contains(got, c.want) {
			t.Errorf("got\n%q\nwant it to hold\n%q", got, c.want)
		}
	}
	// Front matter that is not there yet comes for a description.
	if got := setFront("", "description", "a: b"); got != "---\ndescription: \"a: b\"\n---\n" {
		t.Errorf("new front matter %q", got)
	}
	if got := setFront("---\ntitle: x\n---\n", "description", "plain words"); got != "---\ntitle: x\ndescription: plain words\n---\n" {
		t.Errorf("added line %q", got)
	}
}

// TestWikiSelfCheck: the import writes each page back as the export would and names one that would not come back the
// same, and only that one.
func TestWikiSelfCheck(t *testing.T) {
	for text, warns := range map[string]bool{"Text\n": false, "Text\n\n": true} {
		r := &wikiReader{}
		r.pages = []*wikiPage{{area: &wikiArea{}, path: "x.md", title: "x", text: text,
			node: &db.Node{Object: db.Object{Title: "x"}, Blocks: []db.Block{{ID: "b1", Body: "Text"}}},
			src:  &pageSource{Blocks: map[string]blockSource{"b1": {Gap: 1}}}}}
		r.pages[0].node.Key = "wiki-1"
		r.check()
		if got := len(r.warnings) > 0 && strings.Contains(r.warnings[0], "would not be written back exactly"); got != warns {
			t.Errorf("%q: warnings %v", text, r.warnings)
		}
	}
}

// TestWikiParts: the small readers of the format of a wiki.
func TestWikiParts(t *testing.T) {
	values := frontValues("---\nid: geräte\ndescription: \"a: b\"\nsingle: 'it''s'\nspalten: \"x\", y\n# a comment\nlist:\n---\n")
	for k, want := range map[string]string{"id": "geräte", "description": "a: b", "single": "it's", "spalten": `"x", y`, "list": ""} {
		if values[k] != want {
			t.Errorf("value %s = %q, want %q", k, values[k], want)
		}
	}
	if _, ok := values["# a comment"]; ok {
		t.Error("a comment is a value")
	}
	for _, c := range []struct{ from, to, want string }{
		{"a/b/x.md", "a/b/y.md", "y.md"}, {"a/b/x.md", "a/c/y.md", "../c/y.md"}, {"x.md", "a/y.md", "a/y.md"}, {"a/x.md", "y.md", "../y.md"},
	} {
		if got := relativePath(c.from, c.to); got != c.want {
			t.Errorf("relativePath(%q, %q) = %q, want %q", c.from, c.to, got, c.want)
		}
	}
	if got := wikiLinkTo(&wikiTarget{Path: "a.md"}, &wikiTarget{Path: "b c.md"}); got != "<b c.md>" {
		t.Errorf("a path with a space: %q", got)
	}
	a := &wikiArea{moves: map[string]string{}}
	a.readMoves("a.md\tb.md\nb.md\tc.md\nold\tnew/place\r\nbroken line\n")
	for from, want := range map[string]string{"a.md": "c.md", "old/x.md": "new/place/x.md", "Old/X.md": "new/place/X.md"} {
		if got, ok := a.moved(from); !ok || got != want {
			t.Errorf("moved(%q) = %q, %v, want %q", from, got, ok, want)
		}
	}
	// A loop of moves ends after ten steps.
	loop := &wikiArea{moves: map[string]string{"x.md": "y.md", "y.md": "x.md"}}
	if _, ok := loop.moved("x.md"); !ok {
		t.Error("a loop of moves is no move at all")
	}
	if front, body, ok := splitWikiFront("---\na: b\n---\nText"); !ok || front != "---\na: b\n---\n" || body != "Text" {
		t.Errorf("split %q %q %v", front, body, ok)
	}
	if _, _, ok := splitWikiFront("---\na: b\nText"); ok {
		t.Error("front matter without its end")
	}
	r := &wikiReader{}
	for in, want := range map[string]string{
		"A\n\n## Verweise (automatisch)\n\n- x\n\n## B\n": "A\n\n## B\n",
		"A\n\n## Daten (automatisch)\n\n- x\n":            "A\n\n",
		"A\n\n## Daten (automatisch)\n- x":                "A\n\n",
		"A\n\n## X (automatisch)\n\n### Sub\n\n# Top\n":   "A\n\n# Top\n",
		"```\n## Not (automatisch)\n```\n":                "```\n## Not (automatisch)\n```\n",
		"## Plain (automatic)\n":                          "## Plain (automatic)\n",
		"A\n### Level three (automatisch)\nB\n":           "A\n### Level three (automatisch)\nB\n",
	} {
		if got := r.dropAuto("f", in); got != want {
			t.Errorf("dropAuto(%q) = %q, want %q", in, got, want)
		}
	}
	var names wikiNamer
	if names.take("x", true, false) != "x" || names.take("x", false, false) != "x" || names.take("X", true, false) != "X-2" || names.take("x", true, true) != "x-3" {
		t.Error("a file and a directory of the same name may stand side by side, two files may not")
	}
}

// TestWikiInUnderDoc: what the import makes of the wiki in UnderDoc: links and embeddings point at objects, kinds,
// tags, descriptions and checks are read, and nobody but the owner sees the new spaces.
func TestWikiInUnderDoc(t *testing.T) {
	database := open(t)
	ctx := tenant.With(context.Background(), tenant.Main)
	done := importWiki(t, database, wikiCorpus())
	pages := map[string]*db.Node{}
	var walk func(n *db.Node, at string)
	walk = func(n *db.Node, at string) {
		var src wikiSource
		_ = json.Unmarshal(n.Source, &src)
		if src.Path != "" {
			at = src.Path
		}
		if n.Kind == db.KindPage {
			pages[at] = n
		}
		for _, k := range n.Kids {
			walk(k, at)
		}
	}
	shared, _, err := database.Everything(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range shared {
		walk(s, "")
	}
	overview, printer, start := pages["Wiki/geräte/übersicht.md"], pages["Wiki/geräte/drucker.md"], pages["start.md"]
	if overview == nil || printer == nil || start == nil {
		t.Fatalf("pages missing: %v", slices.Sorted(maps.Keys(pages)))
	}
	if overview.Title != "Devices" || overview.PageKind != pagekind.Reference || overview.Description != "Devices of the office" ||
		!slices.Equal(overview.Tags, []string{"devices"}) {
		t.Errorf("overview = %q %q %q %v", overview.Title, overview.PageKind, overview.Description, overview.Tags)
	}
	if printer.PageKind != pagekind.HowTo || start.PageKind != pagekind.Register || start.Description != "Start: where everything begins" {
		t.Errorf("kinds %q %q, description %q", printer.PageKind, start.PageKind, start.Description)
	}
	text := func(n *db.Node) string {
		var b strings.Builder
		for _, block := range n.Blocks {
			b.WriteString(block.Body + "\n")
		}
		return b.String()
	}
	part := blockOfPart(overview.Blocks, "t2")
	for _, want := range []string{`::embed{ref="` + overview.ID + `"}`, `:embed{ref="` + overview.ID + "#" + part + `.t2"}`,
		"](/o/" + overview.ID + "#abc---def-12072022)", "[x](übersicht.md)"} {
		if !strings.Contains(text(printer), want) {
			t.Errorf("the printer page lacks %q:\n%s", want, text(printer))
		}
	}
	for _, want := range []string{"[Devices](/o/" + overview.ID + ")", "[the folder](/o/" + overview.ID + ")", "[moved](/o/" + overview.ID + ")",
		"[Printer](/o/" + printer.ID + ")", "[the devices](/o/" + overview.ID + ")", "[[nothing here]]", "[Broken](Wiki/none.md)",
		"(datei:manual.pdf#page=3)"} {
		if !strings.Contains(text(start), want) {
			t.Errorf("the start page lacks %q:\n%s", want, text(start))
		}
	}
	// Across spaces: the team links the printer of the company.
	if notes := pages["Wiki/notes.md"]; notes == nil || !strings.Contains(text(notes), "[the printer](/o/"+printer.ID+")") {
		t.Errorf("the notes of the team do not link the printer")
	}
	if strings.Contains(text(start), "automatisch") || strings.Contains(text(start), "Tags:") || strings.HasPrefix(text(start), "# Start") {
		t.Errorf("the start page keeps what it should not:\n%s", text(start))
	}
	// The check of the wiki is on the overview, and on no page without one.
	checked, err := database.LastCheck(ctx, overview.ID, anna.ID)
	if err != nil || checked == nil || checked.By != "AB" || !checked.At.Equal(time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("check of the overview %+v, %v", checked, err)
	}
	if checked, err := database.LastCheck(ctx, printer.ID, anna.ID); err != nil || checked != nil {
		t.Errorf("check of the printer page %+v, %v", checked, err)
	}
	// Nobody but the owner sees what the import made: nothing is wider to read than the wiki said.
	for _, top := range done.Tops {
		if _, err := database.Object(ctx, top.ID, bob.ID); err == nil {
			t.Errorf("bob sees the imported space %q", top.Title)
		}
	}
}
