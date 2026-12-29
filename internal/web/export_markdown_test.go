// SPDX-License-Identifier: MIT

package web

import (
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/sheet"
)

// TestExportAsMarkdown (T-102): a folder goes out as Markdown files with their pictures, what is embedded and frozen
// written out and named. Attack: bob and his agent get no page he may not read, nothing embedded from one, no picture,
// data or title of what he may not read, and no export holds a password or the reference to one outside code.
func TestExportAsMarkdown(t *testing.T) {
	s := withSheets(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Ops"}`, sameSite)
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	newPage := func(title, parent string) string {
		t.Helper()
		return decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"`+title+`","parent":"`+parent+`"}`, sameSite)).ID
	}
	block := func(page, md string) {
		t.Helper()
		if got := s.send(http.MethodPost, "/api/pages/"+page+"/blocks", mdJSON(md), sameSite); got.Code >= 300 {
			t.Fatalf("block %q = %d %s", md, got.Code, got.Body.String())
		}
	}
	picture := func(page, content string) string {
		t.Helper()
		return decode[finished](t, s.put(nil, `"page":"`+page+`"`, "shot.png", []byte("\x89PNG\r\n\x1a\n"+content), 64)).URL
	}
	hidden := newPage("Vaultpage", notes.ID)
	block(hidden, "The <!-- part t1 -->hidden word<!-- /part t1 --> here.")
	block(hidden, "HIDDENBODY")
	facts := newPage("Facts", team.ID)
	block(facts, "## Racks")
	block(facts, "The <!-- part t1 -->open *word*<!-- /part t1 --> here.")
	plan := newPage("Plan", team.ID)
	payroll := newPage("Payroll", plan)
	block(payroll, "PAYROLLBODY")
	if got := s.send(http.MethodPut, "/api/objects/"+payroll+"/grants", `{"kind":"person","who":"1002","actions":{"read":"deny"}}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("deny = %d %s", got.Code, got.Body.String())
	}
	open, closed := picture(plan, "open"), picture(hidden, "closed")
	shared, mine := s.root(nil, "tenant"), s.root(nil, "user")
	devices := decode[finished](t, s.put(nil, `"parent":"`+shared.ID+`"`, "devices.csv", []byte("Name,Typ\nr1,Router\n"), 1<<16)).ID
	salary := decode[finished](t, s.put(nil, `"parent":"`+mine.ID+`"`, "salary.csv", []byte("Name,Pay\nAnna,5000\n"), 1<<16)).ID
	// Pictures of the view Files: one bob reads, one of anna's own.
	png := func(folder, name, content string) string {
		t.Helper()
		return decode[finished](t, s.put(nil, `"parent":"`+folder+`"`, name, []byte("\x89PNG\r\n\x1a\n"+content), 64)).ID
	}
	logo, own := png(shared.ID, "logo.png", "logo"), png(mine.ID, "own.png", "PRIVATEPIC")
	for _, md := range []string{
		"![logo](/api/files/" + logo + "/content)",
		"![own](/api/files/" + own + "/content?v=1)",
		"## Switches\n\n![rack](" + open + ")",
		`::embed{ref="` + facts + `#b2"}`,
		`::embed{ref="` + hidden + `#b2"}`,
		`Open: :embed{ref="` + facts + `#b2.t1"} Hidden: :embed{ref="` + hidden + `#b1.t1"}`,
		"Login ::secret{id=\"7k2m9q4x1c\"} and in code `::secret{id=\"7k2m9q4x1c\"}`",
		"```data\nsource: underdoc:" + devices + "\ntitle: Devices\n```",
		"```data\nsource: underdoc:" + salary + "\ntitle: Pay\n```",
		"![pay](" + closed + ")",
		"```\n![in code](" + open + ")\n```",
		`::embed{ref="` + plan + `"}`,
		`::embed{ref="` + facts + `#b1.section"}`,
		`::embed{ref="` + devices + "#" + chooseTable(t, s, devices, `{"kind":"sheet","sheet":"devices","head":true}`, nil, http.StatusCreated).ID + `"}`,
		`::embed{ref="` + salary + "#" + chooseTable(t, s, salary, `{"kind":"sheet","sheet":"salary","head":true}`, nil, http.StatusCreated).ID + `"}`,
	} {
		block(plan, md)
	}

	export := func(headers map[string]string) map[string]string {
		t.Helper()
		got := s.getWith("/api/objects/"+team.ID+"/export?format=markdown", merged(headers))
		if got.Code != http.StatusOK || got.Header().Get("Content-Type") != "application/zip" {
			t.Fatalf("export = %d %s", got.Code, got.Body.String())
		}
		return unzip(t, got.Body.Bytes())
	}
	names := func(files map[string]string) []string { return slices.Sorted(maps.Keys(files)) }
	openName, closedName := "_pictures/"+plan+"-a1.png", "_pictures/"+hidden+"-a1.png"
	logoName, ownName := "_pictures/"+logo+".png", "_pictures/"+own+"-v1.png"

	// The zip comes back through the import of a zip (T-111): the folder itself with its four pictures and nothing left
	// out, and "(password)" is no password typed as text.
	raw := s.getWith("/api/objects/"+team.ID+"/export?format=markdown", merged(sameSite)).Body.Bytes()
	back := s.importZip(s.sharedCollection(`{"title":"Back"}`, sameSite).ID, raw, nil, nil)
	if back.Code != http.StatusCreated {
		t.Fatalf("import of the export = %d %s", back.Code, back.Body.String())
	}
	if in := decode[zipAnswer](t, back); in.Node.Title != "Ops" || in.Pictures != 4 || len(in.Warnings) != 0 {
		t.Errorf("the export came back as %+v", in)
	}

	anna := export(sameSite)
	want := []string{"Ops/Facts.md", "Ops/Plan.md", "Ops/Plan/Payroll.md", openName, closedName, logoName, ownName}
	slices.Sort(want)
	if got := names(anna); !slices.Equal(got, want) {
		t.Fatalf("anna's files: %q", got)
	}
	page := anna["Ops/Plan.md"]
	for _, part := range []string{
		"title: Plan\n", "\n# Plan\n",
		"![rack](../" + openName + ")", "![logo](../" + logoName + ")", "![own](../" + ownName + ")",
		"> **Embedded** from [Facts · \\#b2](/o/" + facts + "#b2)",
		"> The open *word* here.", // the part marker is gone
		"Open: open word Hidden: hidden word",
		"HIDDENBODY", "![pay](../" + closedName + ")",
		"Login (password) and in code `::secret{id=\"7k2m9q4x1c\"}`",
		"**Frozen data** as of ", ": Devices", "| r1 | Router |", "| Anna | 5000 |",
		"```\n![in code](" + open + ")\n```",
		"This embeds itself",
		"Embedded and frozen content on this page", "- Data table: Devices (frozen data)", "- Embedded: [Facts · \\#b2]",
		"> ## Racks",
		"> **Embedded** from [devices.csv · ", "> | Name | Typ |", "> | r1 | Router |", "> | Anna | 5000 |",
	} {
		if !strings.Contains(page, part) {
			t.Errorf("anna's page lacks %q:\n%s", part, page)
		}
	}
	// A section is its blocks and no more of the page.
	if section := "#b1.section), as of " + time.Now().UTC().Format("2006-01-02") + ":\n>\n> ## Racks\n\n"; !strings.Contains(page, section) {
		t.Errorf("the section is not %q:\n%s", section, page)
	}
	if anna[openName] != "\x89PNG\r\n\x1a\nopen" {
		t.Errorf("the picture: %q", anna[openName])
	}

	for who, headers := range map[string]map[string]string{"bob": bob, "bob's agent": bobsAgent} {
		files := export(headers)
		want := []string{"Ops/Facts.md", "Ops/Plan.md", openName, logoName}
		slices.Sort(want)
		if got := names(files); !slices.Equal(got, want) {
			t.Errorf("%s gets the files %q", who, got)
		}
		for name, content := range files {
			for _, secret := range []string{"hidden word", "HIDDENBODY", "PAYROLLBODY", "Payroll", "Vaultpage", "5000", "salary", "closed", "PRIVATEPIC"} {
				if strings.Contains(content, secret) {
					t.Errorf("%s reads %q in %s:\n%s", who, secret, name, content)
				}
			}
		}
		page := files["Ops/Plan.md"]
		for _, part := range []string{"> **Embedded content not included:** Not to be found", "Open: open word Hidden: Not to be found", "| r1 | Router |", "![pay](" + closed + ")", "![logo](../" + logoName + ")", "![own](/api/files/" + own + "/content?v=1)"} {
			if !strings.Contains(page, part) {
				t.Errorf("%s's page lacks %q:\n%s", who, part, page)
			}
		}
	}

	// A page alone lies at the top with its pictures beside it; other formats are none.
	alone := unzip(t, s.get("/api/objects/"+plan+"/export?format=markdown").Body.Bytes())
	if !strings.Contains(alone["Plan.md"], "![rack]("+openName+")") || !strings.Contains(alone["Plan/Payroll.md"], "PAYROLLBODY") {
		t.Errorf("a page alone: %q", names(alone))
	}
	if got := s.get("/api/objects/" + plan + "/export?format=html"); got.Code != http.StatusBadRequest {
		t.Errorf("an unknown format = %d", got.Code)
	}
	if got := s.getWith("/api/objects/"+notes.ID+"/export?format=markdown", bob); got.Code != http.StatusNotFound {
		t.Errorf("anna's notes for bob = %d", got.Code)
	}
}

// The limits of a Markdown export answer 413 with nothing sent: the bytes of the pictures, of the texts, and the number
// of embeddings.
func TestExportAsMarkdownHasLimits(t *testing.T) {
	s := withSheets(t)
	team := s.sharedCollection(`{"title":"Ops"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`, sameSite)).ID
	s.send(http.MethodPost, "/api/pages/"+page+"/blocks", mdJSON(strings.Repeat("word ", 40)), sameSite)
	s.send(http.MethodPost, "/api/pages/"+page+"/blocks", mdJSON(`:embed{ref="`+page+`#b1.t1"} :embed{ref="`+page+`#b1.t1"}`), sameSite)
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 4000)...)
	url := decode[finished](t, s.put(nil, `"page":"`+page+`"`, "shot.png", png, 1<<16)).URL
	export := func(bytes int64, embeds int) int {
		t.Helper()
		oldBytes, oldEmbeds := readableBytes, readableEmbeds
		readableBytes, readableEmbeds = bytes, embeds
		defer func() { readableBytes, readableEmbeds = oldBytes, oldEmbeds }()
		got := s.get("/api/objects/" + team.ID + "/export?format=markdown")
		if got.Code == http.StatusRequestEntityTooLarge && !strings.Contains(got.Body.String(), "too large") {
			t.Errorf("too large says %s", got.Body.String())
		}
		return got.Code
	}
	if got := export(readableBytes, readableEmbeds); got != http.StatusOK {
		t.Fatalf("within the limits = %d", got)
	}
	if got := export(150, readableEmbeds); got != http.StatusRequestEntityTooLarge {
		t.Errorf("texts over the limit = %d", got)
	}
	if got := export(readableBytes, 1); got != http.StatusRequestEntityTooLarge {
		t.Errorf("embeddings over the limit = %d", got)
	}
	s.send(http.MethodPost, "/api/pages/"+page+"/blocks", mdJSON("![shot]("+url+")"), sameSite)
	if got := export(3000, readableEmbeds); got != http.StatusRequestEntityTooLarge {
		t.Errorf("a picture over the limit = %d", got)
	}
	// Each of two pictures is below the limit, both together are not.
	second := decode[finished](t, s.put(nil, `"page":"`+page+`"`, "two.png", png, 1<<16)).URL
	if got := export(7000, readableEmbeds); got != http.StatusOK {
		t.Fatalf("one picture = %d", got)
	}
	s.send(http.MethodPost, "/api/pages/"+page+"/blocks", mdJSON("![two]("+second+")"), sameSite)
	if got := export(7000, readableEmbeds); got != http.StatusRequestEntityTooLarge {
		t.Errorf("two pictures over the limit = %d", got)
	}
}

// A text that grows past the limit stops the export where it grows, before any file is written.
func TestExportAsMarkdownStopsAGrowingText(t *testing.T) {
	old := readableBytes
	readableBytes = 3
	defer func() { readableBytes = old }()
	x := &readableExport{}
	if got := x.block("hello world", nil); got != "" || x.err != errExportTooLarge {
		t.Errorf("block = %q %v", got, x.err)
	}
}

// A network plan of a page is frozen into the export for its reader: bob gets the plan of a file he reads, and nothing
// of the plan in anna's own file.
func TestExportAsMarkdownHasNetworkPlans(t *testing.T) {
	s := withFiles(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	files, mine := s.root(nil, "tenant"), s.root(nil, "user")
	actual := decode[finished](t, s.put(nil, `"parent":"`+files.ID+`"`, "ist.yaml", []byte(webActualPlan), 1<<16)).ID
	secret := decode[finished](t, s.put(nil, `"parent":"`+mine.ID+`"`, "own.yaml", []byte("standorte:\n  - id: vault\n    name: Hidden vault\n"), 1<<16)).ID
	for title, file := range map[string]string{"Net": actual, "Other": secret} {
		page := dataPage(t, s, team.ID, title, "A plan.")
		if got := s.send(http.MethodPut, "/api/pages/"+page+"/fields", `{"netplan":"underdoc:`+file+`"}`, sameSite); got.Code != http.StatusOK {
			t.Fatalf("set the fields: %d %s", got.Code, got.Body)
		}
	}
	export := func(headers map[string]string) map[string]string {
		t.Helper()
		return unzip(t, s.getWith("/api/objects/"+team.ID+"/export?format=markdown", merged(headers)).Body.Bytes())
	}
	anna := export(sameSite)
	for _, part := range []string{"\n## Network plan\n", "> **Frozen data** as of ", "fw-hq", "- Network plan (frozen data)"} {
		if !strings.Contains(anna["Team/Net.md"], part) {
			t.Errorf("the plan lacks %q:\n%s", part, anna["Team/Net.md"])
		}
	}
	if !strings.Contains(anna["Team/Other.md"], "Hidden vault") {
		t.Errorf("anna's own plan:\n%s", anna["Team/Other.md"])
	}
	bobs := export(bob)
	if !strings.Contains(bobs["Team/Net.md"], "fw-hq") || bobs["Team/Other.md"] == "" || strings.Contains(bobs["Team/Other.md"], "Hidden vault") {
		t.Errorf("bob's plans:\n%s\n%s", bobs["Team/Net.md"], bobs["Team/Other.md"])
	}
}

// A table of a spreadsheet and a data table stop the export themselves once the texts are too large.
func TestExportAsMarkdownStopsAtATable(t *testing.T) {
	s := withSheets(t)
	mine := s.root(nil, "user")
	file := decode[finished](t, s.put(nil, `"parent":"`+mine.ID+`"`, "devices.csv", []byte("Name,Typ\nr1,Router\n"), 1<<16)).ID
	table := chooseTable(t, s, file, `{"kind":"sheet","sheet":"devices","head":true}`, nil, http.StatusCreated).ID
	old := readableBytes
	readableBytes = 3
	defer func() { readableBytes = old }()
	anna := decode[struct {
		User struct{ ID string }
	}](t, s.get("/api/state")).User.ID
	export := func() *readableExport {
		r := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(account.With(inMain(), account.User{ID: anna}))
		return &readableExport{viewer: anna, r: r, h: &handler{log: slog.New(slog.DiscardHandler),
			options: Options{DB: s.db, Store: s.store, Sheets: sheet.NewCache(s.store, slog.New(slog.DiscardHandler))}}}
	}
	x := export()
	if content, _, why := x.fileTable(db.Object{ID: file}, db.Address{Object: file, Block: table}); content != "" || why == "" || x.err != errExportTooLarge {
		t.Errorf("a table of a spreadsheet: %q %q %v", content, why, x.err)
	}
	x = export()
	if got := x.dataTable("```data\nsource: underdoc:" + file + "\n```"); got != "" || x.err != errExportTooLarge {
		t.Errorf("a data table: %q %v", got, x.err)
	}
}
