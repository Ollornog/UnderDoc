// SPDX-License-Identifier: MIT

package transfer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Ollornog/UnderDoc/internal/datapage"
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
	if rest, ok := strings.CutPrefix(name, "store:"); ok {
		dir, file, _ := strings.Cut(rest, "/")
		return SpacesDir + "/" + dir + "/store/" + file
	}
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
		if dir, file, ok := strings.Cut(rest, "/store/"); ok {
			return "store:" + dir + "/" + file
		}
	}
	return name
}

// The store of the company: files with their list, earlier versions with and without a sidecar, a file the wiki deleted
// with two versions in the archive, a web tool with its archive, a file the list does not name and an entry without a file.
var (
	storePDF, storePDFOld, storePDFOlder = "%PDF-1.7 manual v3", "%PDF-1.7 manual v2", "%PDF-1.7 manual v1"
	storePNG                             = "\x89PNG\r\n\x1a\nlid"
)

// jsonEscape is the escape encoding/json writes for a character below 0x80, such as <, built from its parts so that no
// tool on the way reads it as an escape.
func jsonEscape(hex2 string) string { return string([]byte{'\\', 'u', '0', '0'}) + hex2 }

func shaOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// storeMetaText is meta.json as the wiki writes it (encoding/json, one space, no line end at the end): escapes of <, >
// and &, a control character, umlauts raw.
func storeMetaText(lidTags string) string {
	return fmt.Sprintf(`[
 {
  "ordner": "dateien",
  "name": "lid.png",
  "groesse": %d,
  "sha256": "%s",
  "von": "AB",
  "erstellt": "2026-12-01 09:05"%s
 },
 {
  "ordner": "dateien",
  "name": "manual.pdf",
  "groesse": %d,
  "sha256": "%s",
  "von": "CD",
  "erstellt": "2026-12-09 14:30",
  "ablauf": "2027-01-31",
  "beschreibung": "Plan für A/B %sTest%s %s Co",
  "tags": [
   "plan",
   "prüfung"
  ],
  "notizen": "Zeile 1\nZeile 2\t\"zitiert\" \\ Ende",
  "zusammenfassung": "Kurz: ä ö ü ß €",
  "zus_ki": true,
  "zus_fuer": "%s",
  "steckbrief": "PDF, 12 Seiten",
  "teile": 12,
  "text_fehler": "x y\u0001"
 },
 {
  "ordner": "dateien",
  "name": "missing.pdf",
  "groesse": 1,
  "sha256": "00",
  "von": "AB",
  "erstellt": "2026-01-01 00:00"
 },
 {
  "ordner": "rohdaten",
  "name": "list.csv",
  "groesse": 8,
  "sha256": "%s",
  "von": "AB",
  "erstellt": "2026-12-01 09:05"
 },
 {
  "ordner": "skripte",
  "name": "a.ps1",
  "groesse": 13,
  "sha256": "%s",
  "von": "AB",
  "erstellt": "2026-12-01 09:05",
  "ablauf": "2027-01-01"
 }
]`, len(storePNG), shaOf(storePNG), lidTags, len(storePDF), shaOf(storePDF), jsonEscape("3c"), jsonEscape("3e"), jsonEscape("26"),
		shaOf(storePDFOld), shaOf("a;b\n1;2\n"), shaOf("Write-Host x\n"))
}

func storeCorpus() map[string]string {
	return map[string]string{
		"store:company/meta.json":                                  storeMetaText(""),
		"store:company/dateien/manual.pdf":                         storePDF,
		"store:company/dateien/lid.png":                            storePNG,
		"store:company/dateien/unlisted.txt":                       "not in the list\n",
		"store:company/rohdaten/list.csv":                          "a;b\n1;2\n",
		"store:company/skripte/a.ps1":                              "Write-Host x\n",
		"store:company/.archiv/dateien/20261201-120000-manual.pdf": storePDFOld,
		"store:company/.archiv/dateien/20261201-120000-manual.pdf.json": fmt.Sprintf(`{"ordner":"dateien","name":"manual.pdf","groesse":%d,"sha256":"%s","von":"CD","erstellt":"2026-11-30 08:00"}`,
			len(storePDFOld), shaOf(storePDFOld)),
		"store:company/.archiv/dateien/20261130-090000a-manual.pdf":      storePDFOlder,
		"store:company/.archiv/dateien/20261202-130000-gone.pdf":         "%PDF gone",
		"store:company/.archiv/dateien/20261202-130000-gone.pdf.json":    `{"ordner":"dateien","name":"gone.pdf","groesse":9,"sha256":"aa","von":"AB","erstellt":"2026-11-01 10:00","beschreibung":"Old plan","tags":["plan"],"notizen":"Keep for the audit."}`,
		"store:company/.archiv/dateien/20261020-100000-gone.pdf":         "%PDF gone v1",
		"store:company/.archiv/dateien/20261020-100000-gone.pdf.json":    `{"ordner":"dateien","name":"gone.pdf","groesse":12,"sha256":"bb","von":"CD","erstellt":"2026-10-20 10:00"}`,
		"store:company/tools/rechner/index.html":                         "<!doctype html><title>Calc</title>",
		"store:company/tools/.meta/rechner.json":                         "{\n  \"name\": \"rechner\",\n  \"titel\": \"Calc\",\n  \"version\": 2\n}",
		"store:company/tools/.archiv/rechner/20261101-100000/index.html": "<!doctype html><title>Calc 1</title>",
		"store:company/tools/.archiv/rechner/20261101-100000/.meta.json": "{\n  \"name\": \"rechner\",\n  \"version\": 1\n}",
	}
}

// wikiCorpus is the wiki as it lies in Git, automatic sections included.
func wikiCorpus() map[string]string {
	files := repoCorpus()
	maps.Copy(files, storeCorpus())
	return files
}

// repoCorpus is the wiki without the stores.
func repoCorpus() map[string]string {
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
			"description: Devices of the office\ngeprüft: AB 2026-11-02\nowner: AB\nplus: [AB, CD]\n"+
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
		"team/Wiki/ideen/idee-1.md": "---\ntype: Thema\nkategorie: tools\nvon: CD\ndescription: A better queue\nplus: CD, EF\nstatus: offen\n---\n" +
			"# Idea one\n\nText.\n",
		"team/Wiki/netz/plan.md": "---\ntype: Plan\nnetzplan: net.yaml\nnetzplan_soll: net-target.yaml\n---\n# Network\n\n" +
			"## Netzplan (automatisch)\n\n| a | b |\n",
		// A byte order mark, Latin-1, a leading blank line, an empty front matter.
		"team/Wiki/bom.md":     "\xef\xbb\xbf# With a mark\n\nText.\n",
		"team/Wiki/latin.md":   "# Caf\xe9\n\nNa\xefve text.\n",
		"team/Wiki/leading.md": "\n\n# Leading\n\nText.\n",
		"team/Wiki/empty.md":   "---\n---\n# Empty front\n",
		"team/log.md":          "# Log\n\n## 2026-12-01\n\n- started\n",
		// Two tables joined into one, values with | and & in the filter, columns with umlauts, spaces, fixed text and a
		// field of a connector.
		"team/Wiki/daten/joined.md": "---\ntype: Register\ndaten: datei:a.csv\ndaten_filter: Status=offen|Status=neu&!Erledigt\n" +
			"daten_spalten: Name, Größe in cm\ndaten2: b.csv\ndaten2_spalten: Titel, \"fest\"\n" +
			"daten_zusammen: Name, Größe\ndaten_zusammen_titel: Both lists\n---\n# Joined\n\nTwo lists in one.\n",
		"dept-xy/Wiki/plan.md":                           "---\ntype: Plan\n---\n# Plan of XY\n\nSee [notes](team:Wiki/notes.md) and [start](firma:start.md).\n",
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
	for _, want := range []string{"(automatisch)\" was left out", "link [[nothing here]] finds no page", "link to Wiki/none.md finds no page",
		"20261130-090000a-manual.pdf: an archived version without its sidecar", "dateien/gone.pdf: deleted in the wiki, it comes in the trash of the store with 2 versions",
		"dateien/unlisted.txt: a file the list of the store does not name", "dateien/missing.pdf: the list of the store names a file that is not there",
		`the table of "other.csv" finds no file`, `the table of "b.csv" finds no file`, `the table of "a.csv" finds no file`,
		`the network plan "net.yaml" finds no file`, `the network plan "net-target.yaml" finds no file`,
		"the anchor #abc---def-12072022 finds no heading of Wiki/geräte/übersicht.md"} {
		if strings.Contains(w, want) {
			return true
		}
	}
	return false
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
// testBlobs stands in for the content store: by hash, so the tests share it safely.
var testBlobs = map[string][]byte{}

func importWikiWith(t *testing.T, database *db.DB, files map[string]string, person Person) (db.Imported, WikiImport) {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	fsys := mapFS(files)
	read, err := ReadWiki(fsys, WikiOptions{Person: person})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range read.Blobs {
		data, err := fs.ReadFile(fsys, b.Path)
		if err != nil || shaOf(string(data)) != b.SHA256 {
			t.Fatalf("blob %s at %s: %v", b.SHA256, b.Path, err)
		}
		testBlobs[b.SHA256] = data
	}
	read.Set.Have = func(sha string) bool { _, ok := testBlobs[sha]; return ok }
	done, err := database.ImportAll(ctx, "anna", read.Set)
	if err != nil {
		t.Fatal(err)
	}
	return done, read
}

func exportWiki(t *testing.T, database *db.DB) (map[string]string, WikiWritten) {
	t.Helper()
	return exportWikiAs(t, database, tenant.With(context.Background(), tenant.Main))
}

// exportWikiAs is exportWiki with the rights read for the request in as: whoever runs the server, or a person.
func exportWikiAs(t *testing.T, database *db.DB, as context.Context) (map[string]string, WikiWritten) {
	t.Helper()
	shared, private, err := database.Everything(tenant.With(context.Background(), tenant.Main))
	if err != nil {
		t.Fatal(err)
	}
	spaces := shared
	for _, p := range private {
		spaces = append(spaces, p.Node)
	}
	ctx := tenant.With(context.Background(), tenant.Main)
	roots, _, err := database.AllFilesWithTrash(ctx)
	if err != nil {
		t.Fatal(err)
	}
	links, err := database.AllSpaceFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rights, err := database.RightsOut(as)
	if err != nil {
		t.Fatal(err)
	}
	store := WikiStore{Roots: map[string]*db.FileNode{}, Rights: &rights, Open: func(sha string) (io.ReadCloser, error) {
		data, ok := testBlobs[sha]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return io.NopCloser(bytes.NewReader(data)), nil
	}}
	if store.Tools, err = database.AllTools(ctx); err != nil {
		t.Fatal(err)
	}
	for space, root := range links {
		for _, r := range roots {
			if r.ID == root {
				store.Roots[space] = r
			}
		}
	}
	files := map[string]string{}
	done, err := WriteWiki(spaces, store, func(name string, data []byte) error {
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
	// New tags on a file of the store: meta.json is written anew, as the wiki writes it.
	roots, _, err := database.AllFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var lid *db.FileNode
	var find func(n *db.FileNode)
	find = func(n *db.FileNode) {
		if n.Title == "lid.png" {
			lid = n
		}
		for _, k := range n.Kids {
			find(k)
		}
	}
	for _, r := range roots {
		find(r)
	}
	if _, err := database.SetTags(ctx, lid.ID, anna.ID, []string{"neu"}); err != nil {
		t.Fatal(err)
	}
	// A description changed in UnderDoc changes its line only, in double quotes where it needs them.
	if _, err := database.SetDescription(ctx, printer.ID, anna.ID, "Now: in the hall"); err != nil {
		t.Fatal(err)
	}
	// Tables changed in UnderDoc: a filter of the overview, the joined tables deleted, a new table on the log, which the
	// wiki has no front matter for and keeps as a block.
	tables := overview.Blocks[len(overview.Blocks)-2]
	if _, err := database.EditBlock(ctx, overview.ID, tables.ID, anna.ID, strings.Replace(tables.Body, "filter: Typ=Laser|Typ~Ink&!Raum", "filter: Typ=Laser", 1)); err != nil {
		t.Fatal(err)
	}
	joined := at["team/Wiki/daten/joined.md"]
	if err := database.DeleteBlock(ctx, joined.ID, joined.Blocks[len(joined.Blocks)-1].ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	log := at["team/log.md"]
	if _, err := database.AddBlock(ctx, log.ID, anna.ID, log.Blocks[len(log.Blocks)-1].ID, "```data\nsource: file:new.csv\n```"); err != nil {
		t.Fatal(err)
	}
	made, err := database.CreatePage(ctx, anna, "New page", wiki)
	if err != nil {
		t.Fatal(err)
	}
	// Links made in UnderDoc to headings, of a page elsewhere, of the moved page and of the page itself, go out by the
	// slugs GitHub gives those headings (T-57).
	first, err := database.AddBlock(ctx, made.ID, anna.ID, "", "See [devices](/o/"+overview.ID+") and [the team](/o/"+notes.ID+
		"#h-first-steps) and [small](/o/"+printer.ID+"#h-small).")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.AddBlock(ctx, made.ID, anna.ID, first.ID, "## Two words & more\n\n[up](#h-two-words-more)"); err != nil {
		t.Fatal(err)
	}
	got, written := exportWiki(t, database)
	if len(written.Warnings) > 0 {
		t.Errorf("warnings of the export: %v", written.Warnings)
	}
	want := wikiExpected()
	delete(want, "company/Wiki/geräte/drucker.md")
	want["company/Wiki/drucker.md"] = strings.Replace(strings.Replace(wikiCorpus()["company/Wiki/geräte/drucker.md"], "# Printer\n", "# Printer and copier\n", 1),
		"description: 'Quoted: single'\n", "description: \"Now: in the hall\"\n", 1)
	// The links of the moved page were relative to where it lay; they follow it, the anchor stays.
	want["company/Wiki/drucker.md"] = strings.Replace(want["company/Wiki/drucker.md"], "](übersicht.md#abc", "](geräte/übersicht.md#abc", 1)
	want["company/.umzuege"] += "Wiki/geräte/drucker.md\tWiki/drucker.md\n"
	want["company/Wiki/geräte/übersicht.md"] = strings.Replace(want["company/Wiki/geräte/übersicht.md"], "art: referenz", "art: anleitung", 1)
	want["company/start.md"] = strings.Replace(strings.Replace(want["company/start.md"], "Tags: #start #overview", "Tags: #start", 1),
		"[[drucker]]", "[Printer](Wiki/drucker.md)", 1)
	want["team/Wiki/notes.md"] = strings.Replace(want["team/Wiki/notes.md"], "(firma:Wiki/geräte/drucker.md).\n\n", "(firma:Wiki/drucker.md).\n\nAdded.\n", 1)
	want["company/Wiki/new-page.md"] = "# New page\n\nSee [devices](geräte/übersicht.md) and [the team](team:Wiki/notes.md#first-steps) and " +
		"[small](drucker.md#small).\n\n## Two words & more\n\n[up](#two-words--more)\n"
	want["store:company/meta.json"] = storeMetaText(",\n  \"tags\": [\n   \"neu\"\n  ]")
	// The changed table writes the keys of the tables anew at the end of the front matter, the file of the store by its
	// name; the deleted one takes them out; the new one stays a block.
	want["company/Wiki/geräte/übersicht.md"] = strings.Replace(strings.Replace(want["company/Wiki/geräte/übersicht.md"],
		"daten: datei:list.csv\r\ndaten_titel: All devices\r\ndaten_filter: Typ=Laser|Typ~Ink&!Raum\r\ndaten_spalten: Name, Größe in cm, Raum\r\ndaten2: other.csv\r\ndaten2_spalten: \"fixed\", src:field\r\n---",
		"---", 1), "plus: [AB, CD]\r\n---", "plus: [AB, CD]\r\ndaten: list.csv\r\ndaten_titel: All devices\r\ndaten_filter: Typ=Laser\r\ndaten_spalten: Name, Größe in cm, Raum\r\n"+
		"daten2: other.csv\r\ndaten2_spalten: \"fixed\", src:field\r\n---", 1)
	want["team/Wiki/daten/joined.md"] = "---\ntype: Register\n---\n# Joined\n\nTwo lists in one.\n"
	want["team/log.md"] += "\n```data\nsource: file:new.csv\n```\n"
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
	// The lines as the wiki reads them (T-189): trimmed, a key of ASCII with or without a blank after its colon, the
	// value trimmed at both ends, in double quotes only \" unescaped, in single quotes two for one, the last key holds.
	values = frontValues("---\n  indented: yes  \nnospace:value\nKey: case\nkey: lower\n" +
		`back: "a\\b \n c \"q\" "` + "\nsq: ' it''s '\nlone: \"\ntwice: first\ntwice: last\n" +
		"9digit: no\nwith space: no\nümlaut: no\nhash: a # not a comment\nbracket: [a, b]\ncolon: a: b\n---\n")
	for k, want := range map[string]string{
		"indented": "yes", "nospace": "value", "Key": "case", "key": "lower", "back": `a\\b \n c "q" `, "sq": " it's ",
		"lone": `"`, "twice": "last", "hash": "a # not a comment", "bracket": "[a, b]", "colon": "a: b",
	} {
		if values[k] != want {
			t.Errorf("value %s = %q, want %q", k, values[k], want)
		}
	}
	// Who checked a page, a key beyond ASCII that the import reads all the same.
	checked := (&wikiReader{byWikiID: map[string][]*wikiPage{}}).pageOf(&wikiArea{pages: map[string]*wikiPage{}}, "p.md", "p.md",
		[]byte("---\n  geprüft:AB 2026-11-02 \n---\n# P\n"))
	if checked.CheckedName != "AB" || checked.CheckedAt.Format(time.DateOnly) != "2026-11-02" {
		t.Errorf("checked: %q %v", checked.CheckedName, checked.CheckedAt)
	}
	for _, k := range []string{"9digit", "with space", "ümlaut"} {
		if v, ok := values[k]; ok {
			t.Errorf("%q is no key, but holds %q", k, v)
		}
	}
	// What the export writes in quotes comes back the same; a key twice goes away as a whole.
	for _, v := range []string{`a\"b`, `"`, `x "y" z`, `back\slash: and "quote"`, " blank ", "it's"} {
		front := setFront("---\n---\n", "description", v)
		if got := frontValues(front)["description"]; got != v {
			t.Errorf("setFront %q wrote %q, read back %q", v, front, got)
		}
		if got := frontValues(setFrontRaw("---\n---\n", "daten", v))["daten"]; got != v {
			t.Errorf("setFrontRaw %q read back %q", v, got)
		}
	}
	if got := setFront("---\ntwice: a\nother: x\ntwice: b\n---\n", "twice", ""); got != "---\nother: x\n---\n" {
		t.Errorf("a key twice taken out: %q", got)
	}
	if got := setFront("---\ntwice: a\ntwice: b\n---\n", "twice", "c"); frontValues(got)["twice"] != "c" {
		t.Errorf("a key twice set: %q", got)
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
		"[a manual](/o/", "[Notes of the team](/o/" + pages["Wiki/notes.md"].ID + "#h-first-steps)", "[top](#h-links)"} {
		if !strings.Contains(text(start), want) {
			t.Errorf("the start page lacks %q:\n%s", want, text(start))
		}
	}
	// The store of the company is the root of its files: the manual with its two earlier versions, oldest first, its
	// description and tags; the start page links it at its page, the overview shows the image of the lid.
	roots, _, err := database.AllFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	links, err := database.AllSpaceFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	stored := map[string]*db.FileNode{}
	var walkFiles func(n *db.FileNode)
	walkFiles = func(n *db.FileNode) {
		stored[n.Title] = n
		for _, k := range n.Kids {
			walkFiles(k)
		}
	}
	for _, r := range roots {
		if r.ID == links[start.Parent] {
			walkFiles(r)
		}
	}
	manual, lid := stored["manual.pdf"], stored["lid.png"]
	if manual == nil || lid == nil {
		t.Fatalf("files of the company: %v", slices.Sorted(maps.Keys(stored)))
	}
	if len(manual.Versions) != 3 || manual.Versions[0].Blob != shaOf(storePDFOlder) || manual.Versions[1].Blob != shaOf(storePDFOld) ||
		manual.Versions[2].Blob != shaOf(storePDF) || manual.Description != "Plan für A/B <Test> & Co" || !slices.Equal(manual.Tags, []string{"plan", "prüfung"}) {
		t.Errorf("the manual: %+v", manual)
	}
	if !strings.Contains(text(start), "[a manual](/o/"+manual.ID+"#page=3)") || !strings.Contains(text(overview), "![Lid]("+db.FilePath(lid.ID)+")") {
		t.Errorf("links to the files:\n%s\n%s", text(start), text(overview))
	}
	// The files are no wider to read than the space: without rights its owner's only.
	for _, f := range []*db.FileNode{stored[done.Tops[0].Title], manual} {
		if f == nil {
			t.Fatal("no root of the files of the company")
		}
		if got, err := database.May(ctx, f.ID, bob.ID, "read"); err != nil || got {
			t.Errorf("bob reads %s of the store: %v %v", f.Title, got, err)
		}
	}
	// The tables of the front matter are data blocks at the end of the page (T-30): the file of the store by its ID, one
	// not found by its name; the values as written; a join is one block.
	list := stored["list.csv"]
	if list == nil {
		t.Fatal("no list.csv in the store")
	}
	wantData := "```data\nsource: underdoc:" + list.ID + "\ntitle: All devices\nfilter: Typ=Laser|Typ~Ink&!Raum\ncolumns: Name, Größe in cm, Raum\n```\n" +
		"```data\nsource: file:other.csv\ncolumns: \"fixed\", src:field\n```\n"
	if got := text(overview); !strings.HasSuffix(got, wantData) {
		t.Errorf("the tables of the overview:\n%s\nwant it to end with\n%s", got, wantData)
	}
	joined := pages["Wiki/daten/joined.md"]
	wantJoined := "```data\ntitle: Both lists\ncolumns: Name, Größe\nsources:\n  - source: file:a.csv\n    filter: Status=offen|Status=neu&!Erledigt\n" +
		"    columns: Name, Größe in cm\n  - source: file:b.csv\n    columns: Titel, \"fest\"\n```\n"
	if joined == nil || !strings.HasSuffix(text(joined), wantJoined) {
		t.Errorf("the joined tables:\n%s", text(joined))
	}
	for _, b := range overview.Blocks[len(overview.Blocks)-2:] {
		if spec, err := datapage.Parse(b.Body); err != nil || spec.Get(datapage.KeySource) == "" {
			t.Errorf("block %s is no data table: %v", b.ID, err)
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

// TestWikiPasswords: notes and summaries of files go through the rule of the editor for a password typed as text; a hit
// is named, and the text never shows (T-28).
func TestWikiPasswords(t *testing.T) {
	for text, want := range map[string]bool{
		"Router password: hunter2":           true,
		"- Admin-Passwort: geheim123":        true,
		"| Admin-Passwort | geheim123 |":     true,
		"api key = abcd1234":                 true,
		"**Password:** hunter2":              true,
		"password: ****":                     false,
		"password: <password>":               false,
		"Passwort: ab":                       false,
		"```\npassword: hunter2\n```":        false,
		"The password policy: long ones win": false,
		"Link: https://example.org/x":        false,
		"Wiring key: red-blue":               false,
	} {
		if got := looksLikePassword(text); got != want {
			t.Errorf("looksLikePassword(%q) = %v, want %v", text, got, want)
		}
	}
	files := map[string]string{
		WikiManifest:                   "format: 1\nspaces:\n    - dir: x\n      title: X\n",
		"spaces/x/repo/a.md":           "# A\n",
		"spaces/x/store/dateien/f.txt": "f",
		"spaces/x/store/meta.json":     `[{"ordner":"dateien","name":"f.txt","groesse":1,"sha256":"` + shaOf("f") + `","von":"AB","erstellt":"2026-01-01 00:00","notizen":"Router password: hunter2"}]`,
	}
	fsys := fstest.MapFS{}
	for name, text := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(text)}
	}
	read, err := ReadWiki(fsys, WikiOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(read.Warnings, func(w string) bool {
		return strings.Contains(w, "dateien/f.txt: its notes hold what looks like a password")
	}) {
		t.Errorf("warnings %v", read.Warnings)
	}
}

// TestWikiStoreNeedsContent: the files of a store come in only with the content store that holds them.
func TestWikiStoreNeedsContent(t *testing.T) {
	database := open(t)
	read, err := ReadWiki(mapFS(wikiCorpus()), WikiOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.ImportAll(tenant.With(context.Background(), tenant.Main), "anna", read.Set); err == nil || !strings.Contains(err.Error(), "no content store") {
		t.Errorf("files without a content store: %v", err)
	}
}

// TestWikiStoreDeleted: a file the wiki deleted, of which its archive keeps versions only, comes in the trash of the
// store at its place with every version, and not as a file to see (B-23); the archive is no folder then; whoever owns
// the store brings it back from the trash to its folder; the export writes it back to the archive (TestWikiRoundTrip).
func TestWikiStoreDeleted(t *testing.T) {
	database := open(t)
	ctx := tenant.With(context.Background(), tenant.Main)
	importWiki(t, database, wikiCorpus())
	files := func(trash bool) map[string]*db.FileNode {
		read := database.AllFiles
		if trash {
			read = database.AllFilesWithTrash
		}
		roots, _, err := read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]*db.FileNode{}
		var walk func(n *db.FileNode, at string)
		walk = func(n *db.FileNode, at string) {
			for _, k := range n.Kids {
				out[path.Join(at, k.Title)] = k
				walk(k, path.Join(at, k.Title))
			}
		}
		for _, r := range roots {
			if r.Title == "Company" {
				walk(r, "")
			}
		}
		return out
	}
	alive, all := files(false), files(true)
	if alive["dateien/manual.pdf"] == nil {
		t.Fatalf("the files of the company: %v", slices.Sorted(maps.Keys(alive)))
	}
	for name := range alive {
		if strings.Contains(name, "gone") || strings.HasPrefix(name, storeArchive) {
			t.Errorf("%s is to see", name)
		}
	}
	gone := all["dateien/gone.pdf"]
	if gone == nil || !gone.Trashed || len(gone.Versions) != 2 || gone.Versions[0].Blob != shaOf("%PDF gone v1") ||
		gone.Versions[1].Blob != shaOf("%PDF gone") || gone.Versions[1].Number != 2 {
		t.Fatalf("the deleted file: %+v (all: %v)", gone, slices.Sorted(maps.Keys(all)))
	}
	if all["dateien/manual.pdf"].Trashed {
		t.Error("a file to see came marked as in the trash")
	}
	trash, err := database.Trash(ctx, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(trash) != 1 || trash[0].ID != gone.ID || !strings.HasSuffix(trash[0].Place, "dateien") {
		t.Fatalf("the trash of anna: %+v", trash)
	}
	if _, err := database.Restore(ctx, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	// It comes back as the wiki had it: what its last sidecar says (B-26).
	if back := files(false)["dateien/gone.pdf"]; back == nil || len(back.Versions) != 2 || back.Trashed || back.Description != "Old plan" ||
		!slices.Equal(back.Tags, []string{"plan"}) || back.Notes == nil || back.Notes.Notes != "Keep for the audit." {
		t.Errorf("the file brought back: %+v, notes %+v", back, back.Notes)
	}
}

// TestWikiStoreNewVersion: a version made in UnderDoc goes to .archiv under the time it was made (Berlin), with a
// compact sidecar, and meta.json names the file as it is now.
func TestWikiStoreNewVersion(t *testing.T) {
	at := time.Date(2026, 12, 10, 8, 30, 15, 0, time.UTC)
	entry := wikiFileMeta{Folder: "dateien", Name: "a.txt", Size: 3, SHA256: shaOf("old"), By: "AB", Created: "2026-12-01 09:05"}
	rec, _ := json.Marshal(fileSource{Path: "dateien/a.txt", Entry: &entry})
	meta, _ := json.Marshal(storeSource{Store: true, HasMeta: true, Meta: []byte("[]"), Entries: []wikiFileMeta{entry}})
	root := &db.FileNode{Object: db.Object{Kind: db.KindCollection}, Source: meta, Kids: []*db.FileNode{{
		Object: db.Object{Kind: db.KindFolder, Title: "dateien"},
		Kids: []*db.FileNode{{Object: db.Object{Kind: db.KindFile, Title: "a.txt"}, Source: rec, Versions: []db.FileVersion{
			{Number: 1, Blob: shaOf("old"), Size: 3, At: at.Add(-time.Hour), Author: "ab"},
			{Number: 2, Blob: shaOf("new!"), Size: 4, At: at, Author: "cd"},
		}}},
	}}}
	blobs := map[string]string{shaOf("old"): "old", shaOf("new!"): "new!"}
	got := map[string]string{}
	_, _, err := storeOut(root, "s", func(sha string) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(blobs[sha])), nil },
		func(name string, data []byte) error { got[name] = string(data); return nil }, strings.ToUpper)
	if err != nil {
		t.Fatal(err)
	}
	// The old version came at 07:30:15 UTC, 08:30:15 in Berlin; the new one at 09:30 in Berlin, by CD.
	want := map[string]string{
		"s/dateien/a.txt":                              "new!",
		"s/.archiv/dateien/20261210-083015-a.txt":      "old",
		"s/.archiv/dateien/20261210-083015-a.txt.json": `{"ordner":"dateien","name":"a.txt","groesse":3,"sha256":"` + shaOf("old") + `","von":"AB","erstellt":"2026-12-01 09:05"}`,
		"s/meta.json":                                  "[\n {\n  \"ordner\": \"dateien\",\n  \"name\": \"a.txt\",\n  \"groesse\": 4,\n  \"sha256\": \"" + shaOf("new!") + "\",\n  \"von\": \"CD\",\n  \"erstellt\": \"2026-12-10 09:30\"\n }\n]",
	}
	for name, text := range want {
		if got[name] != text {
			t.Errorf("%s = %q, want %q (all: %v)", name, got[name], text, slices.Sorted(maps.Keys(got)))
		}
	}
}

// TestWikiDataKept: a table changed in UnderDoc to hold what the front matter of the wiki cannot (the key of an outside
// system, T-31) stays a block in the text, and its keys leave the front matter; an unchanged one goes back as it came.
func TestWikiDataKept(t *testing.T) {
	spec := "```data\nsource: file:a.csv\n```"
	src := &pageSource{Front: "---\ndaten: a.csv\nowner: AB\n---\n", Data: []dataSource{{ID: "b2", Markdown: spec}},
		Blocks: map[string]blockSource{"b1": {Gap: 1, Next: ""}}}
	self := &wikiTarget{ID: "p", Path: "x.md"}
	render := func(blocks ...db.Block) string {
		return string((&renderer{index: newWikiIndex()}).page(&db.Node{Object: db.Object{Title: "x"}, Blocks: blocks}, src, self, "x"))
	}
	text := db.Block{ID: "b1", Body: "Text"}
	if got := render(text, db.Block{ID: "b2", Body: spec}); got != src.Front+"Text\n" {
		t.Errorf("unchanged:\n%q", got)
	}
	withKey := "```data\nsource: file:a.csv\nkey: Nr\ncolumns: Nr, erp:name\n```"
	if got, want := render(text, db.Block{ID: "b2", Body: withKey}), "---\nowner: AB\n---\nText\n\n"+withKey+"\n"; got != want {
		t.Errorf("with a key:\n%q\nwant\n%q", got, want)
	}
	if got, want := render(text, db.Block{ID: "b2", Body: "```data\nsource: file:b.csv\n```"}), "---\nowner: AB\ndaten: b.csv\n---\nText\n"; got != want {
		t.Errorf("changed:\n%q\nwant\n%q", got, want)
	}
}
