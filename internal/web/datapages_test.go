// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/sheet"
)

// withSheets is a site with files whose spreadsheets are read (ADR-31), as data tables need.
func withSheets(t *testing.T) *filesSite {
	t.Helper()
	f := withFiles(t)
	options := Options{DB: f.db, Store: f.store}
	options.Sheets = sheet.NewCache(f.store, slog.New(slog.DiscardHandler))
	f.db.SetSheets(options.Sheets)
	f.site = newSite(t, options, sample)
	return f
}

// dataPage makes a page in a shared space with the blocks given and returns its ID.
func dataPage(t *testing.T, s *filesSite, parent, title string, bodies ...string) string {
	t.Helper()
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"`+title+`","parent":"`+parent+`"}`, sameSite))
	addBlocks(t, s.site, page.ID, bodies...)
	return page.ID
}

// TestDataPages: a data block shows the rows of a CSV file that pass its filter, in its columns, computed when the page
// shows; joined files make one table; the text of the page keeps only the block. A CSV with a byte order mark and
// semicolons, a Latin-1 CSV and column names with umlauts and spaces are read; values with | and & in the filter.
// Through MCP a table has at most 20 rows with the total. Attack: bob, who may not read the file, sees no row of it and
// is not told whether it exists; anna's private file named by a data block in a shared page shows nothing to bob.
func TestDataPages(t *testing.T) {
	s := withSheets(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	files := s.root(nil, "tenant")
	var csv strings.Builder
	csv.WriteString("\xef\xbb\xbfName;Standort Name;Typ\n")
	for i := range 25 {
		fmt.Fprintf(&csv, "sw%d;Haus A & B;Switch\n", i)
	}
	csv.WriteString("r1;Haus | C;Router\n")
	devices := decode[finished](t, s.put(nil, `"parent":"`+files.ID+`"`, "geraete.csv", []byte(csv.String()), 1<<16)).ID
	latin := decode[finished](t, s.put(nil, `"parent":"`+files.ID+`"`, "lager.csv", []byte("hostname,adresse\nap-k\xfcche,port-9\n"), 1<<16)).ID
	mine := s.root(nil, "user")
	secret := decode[finished](t, s.put(nil, `"parent":"`+mine.ID+`"`, "gehalt.csv", []byte("Name,Gehalt\nAnna,5000\n"), 1<<16)).ID

	page := dataPage(t, s, team.ID, "Geräte", "Alle Geräte im Haus.",
		"```data\nsource: underdoc:"+devices+"\ntitle: Router\nfilter: Typ=Router | Standort Name=\"Haus | C\" & Typ!=Switch\ncolumns: Name, Standort Name\n```",
		"```data\ntitle: Alles\ncolumns: Gerät, Ort\nsources:\n  - source: underdoc:"+devices+"\n    filter: Standort Name~\"A & B\"\n    columns: Name, \"Haus\"\n  - source: underdoc:"+latin+"\n    columns: hostname, \"Lager\"\n```",
		"```data\nsource: underdoc:"+secret+"\n```")
	doc := decode[apiDocument](t, s.get("/api/doc/"+page))
	router, joined, private := doc.Blocks[1].HTML, doc.Blocks[2].HTML, doc.Blocks[3].HTML
	if !strings.Contains(router, "<figcaption") || !strings.Contains(router, "<td>r1</td><td>Haus | C</td>") || strings.Contains(router, "sw1") ||
		!strings.Contains(router, "<th>Standort Name</th>") || !strings.Contains(router, "1 row.") {
		t.Errorf("the table of one file:\n%s", router)
	}
	if !strings.Contains(joined, "<td>sw0</td><td>Haus</td>") || !strings.Contains(joined, "<td>ap-küche</td><td>Lager</td>") || !strings.Contains(joined, "26 rows.") {
		t.Errorf("the joined table:\n%s", joined)
	}
	if !strings.Contains(private, "<td>Anna</td>") {
		t.Errorf("anna reads her own file in the table:\n%s", private)
	}
	if doc.Blocks[1].Markdown != "```data\nsource: underdoc:"+devices+"\ntitle: Router\nfilter: Typ=Router | Standort Name=\"Haus | C\" & Typ!=Switch\ncolumns: Name, Standort Name\n```" {
		t.Errorf("the text keeps only the block: %q", doc.Blocks[1].Markdown)
	}

	// Through MCP: counted, and with automatic at most 20 rows with the total.
	session := mcpSession(t, s.http, annasAgent)
	got, _ := call(t, session, "read", map[string]any{"pages": []string{page}})
	if !strings.Contains(got, "computed, not in the text: data tables (3); read with automatic: true") || strings.Contains(got, "| sw0 |") {
		t.Errorf("read counts the tables:\n%s", got)
	}
	if got, _ := call(t, session, "create_page", map[string]any{"parent": team.ID, "title": "Vorher", "markdown": "Nichts gelesen."}); strings.Contains(got, "readers:") {
		t.Fatalf("before the tables were read, a page in Team names its readers:\n%s", got)
	}
	got, _ = call(t, session, "read", map[string]any{"pages": []string{page}, "automatic": true})
	if !strings.Contains(got, "| Gerät | Ort |") || !strings.Contains(got, "| sw19 | Haus |") || strings.Contains(got, "| sw20 |") ||
		!strings.Contains(got, "20 of 26 rows; narrow them with the filter.") || !strings.Contains(got, `| r1 | Haus \| C |`) {
		t.Errorf("read with the tables:\n%s", got)
	}
	// The rows of anna's own file count as read (T-38): a page her agent makes in Team now names its readers.
	if got, _ := call(t, session, "create_page", map[string]any{"parent": team.ID, "title": "Nachher", "markdown": "Etwas."}); !strings.Contains(got, "readers: everyone") {
		t.Errorf("the rows of a table do not count as read:\n%s", got)
	}

	// Bob reads the page, not anna's own file: nothing of it, and the same words as for a file that is not there.
	bobs := decode[apiDocument](t, s.getWith("/api/doc/"+page, merged(plain)))
	if strings.Contains(bobs.Blocks[3].HTML, "Anna") || strings.Contains(bobs.Blocks[3].HTML, "gehalt") || !strings.Contains(bobs.Blocks[3].HTML, errSource.Error()) {
		t.Errorf("bob sees anna's file through the table:\n%s", bobs.Blocks[3].HTML)
	}
	missing := dataPage(t, s, team.ID, "Nichts", "```data\nsource: underdoc:zzzzzzzzzz\n```", "```data\nsource: file:geraete-alt.csv\n```")
	got2 := decode[apiDocument](t, s.getWith("/api/doc/"+missing, merged(plain)))
	if !strings.Contains(got2.Blocks[0].HTML, errSource.Error()) || !strings.Contains(got2.Blocks[1].HTML, "was not found when this page was imported") {
		t.Errorf("a file that is not there, and one not imported: %s | %s", got2.Blocks[0].HTML, got2.Blocks[1].HTML)
	}
	if got, _ := call(t, mcpSession(t, s.http, bobsAgent), "read", map[string]any{"pages": []string{page}, "automatic": true}); strings.Contains(got, "5000") {
		t.Errorf("bob's agent reads anna's file through the table:\n%s", got)
	}
}

// TestAutomaticSectionsShow: a page shows who links here (records apart), where it is embedded and what it embeds, an
// overview the pages of its folder it does not lead to and the pages per tag; MCP counts them and lists them when
// asked. Attack: what bob may not read is in none of them.
func TestAutomaticSectionsShow(t *testing.T) {
	s, _ := adminSite(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := func(title, parent, kind string, bodies ...string) string {
		n := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"`+title+`","parent":"`+parent+`","kind":"`+kind+`"}`, sameSite))
		addBlocks(t, s, n.ID, bodies...)
		return n.ID
	}
	customer := page("Kiosk am Markt", team.ID, "reference", "Ein Kunde.")
	page("Fall 1", team.ID, "record", "Für [den Kunden](/o/"+customer+").")
	page("Notiz", team.ID, "reference", "Siehe underdoc:"+customer+".", `::embed{ref="`+customer+`"}`)
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	page("Privat", notes.ID, "", "Über /o/"+customer+" ganz privat.")
	folder := decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"Projekte","parent":"`+team.ID+`"}`, sameSite))
	overview := page("Projekte", folder.ID, "overview", "Alle Projekte.")
	loose := page("Turm", folder.ID, "plan", "Ein Turm.")
	s.send(http.MethodPut, "/api/objects/"+loose+"/tags", `{"tags":["bau"]}`, sameSite)

	auto := func(headers map[string]string, id string) map[string][]string {
		out := map[string][]string{}
		for _, a := range decode[apiDocument](t, s.getWith("/api/doc/"+id, merged(headers))).Auto {
			for _, item := range a.Items {
				out[a.Key] = append(out[a.Key], item.Title)
			}
		}
		return out
	}
	got := auto(nil, customer)
	if fmt.Sprint(got[autoRecords]) != "[Fall 1]" || fmt.Sprint(got[autoLinks]) != "[Notiz Privat]" || fmt.Sprint(got[autoUsedIn]) != "[Notiz]" {
		t.Errorf("anna's sections of the customer: %v", got)
	}
	if got := auto(nil, overview); fmt.Sprint(got[autoNotLinked]) != "[Turm]" || fmt.Sprint(got[autoTags]) != "[Turm]" {
		t.Errorf("the overview: %v", got)
	}
	s.send(http.MethodGet, "/api/state", "", plain)
	if got := auto(plain, customer); fmt.Sprint(got[autoLinks]) != "[Notiz]" {
		t.Errorf("bob sees anna's private page link here: %v", got)
	}
	read, _ := call(t, mcpSession(t, s.http, annasAgent), "read", map[string]any{"pages": []string{customer}})
	if !strings.Contains(read, "records that link here (1), links here (2), embedded in (1)") {
		t.Errorf("read counts the sections:\n%s", read)
	}
	read, _ = call(t, mcpSession(t, s.http, bobsAgent), "read", map[string]any{"pages": []string{customer}, "automatic": true})
	if !strings.Contains(read, "### Records that link here (automatic)\n- Fall 1 underdoc:") || strings.Contains(read, "Privat") {
		t.Errorf("bob's agent reads the sections:\n%s", read)
	}
}

// TestAnExportReplacesTheFileInPlace: an outside system exports into the CSV file of a data page as a service account
// allowed only that file (ADR-35): its upload is a new version of the file, the old one stays among the versions, and
// the table shows the new rows. Attack: the same account makes no other file, reads neither the page nor another file.
func TestAnExportReplacesTheFileInPlace(t *testing.T) {
	f := withFiles(t)
	f.site = newSite(t, Options{DB: f.db, Store: f.store, GateClient: gateOf(t, account.GateConfig{ServiceAccounts: []string{"4242"}})}, sample)
	team := f.sharedCollection(`{"title":"Team"}`, sameSite)
	files := f.root(nil, "tenant")
	devices := decode[finished](t, f.put(nil, `"parent":"`+files.ID+`"`, "geraete.csv", []byte("Name,Typ\nsw1,Switch\n"), 1<<16)).ID
	other := decode[finished](t, f.put(nil, `"parent":"`+files.ID+`"`, "andere.csv", []byte("Name\ngeheim\n"), 1<<16)).ID
	page := dataPage(t, f, team.ID, "Geräte", "```data\nsource: underdoc:"+devices+"\n```")
	service := map[string]string{"Remote-Auth": "apikey", "Remote-Kind": "service", "Remote-User": "export-bot", "Remote-Id": "4242",
		"Remote-Name": "Export", "Remote-Groups": "", "Sec-Fetch-Site": "same-origin"}
	f.send(http.MethodGet, "/api/state", "", service)
	if got := f.send(http.MethodPut, "/api/objects/"+devices+"/grants", `{"kind":"person","who":"4242","role":"edit"}`, sameSite).Code; got != http.StatusNoContent {
		t.Fatalf("grant = %d", got)
	}
	if got := f.put(service, `"file":"`+devices+`"`, "geraete.csv", []byte("Name,Typ\nsw1,Switch\nsw2,Switch\n"), 1<<16); got.Code != http.StatusCreated {
		t.Fatalf("the export = %d %s", got.Code, got.Body)
	}
	if html := decode[apiDocument](t, f.get("/api/doc/"+page)).Blocks[0].HTML; !strings.Contains(html, "<td>sw2</td>") || !strings.Contains(html, "2 rows.") {
		t.Errorf("the table after the export:\n%s", html)
	}
	if got := decode[apiFile](t, f.get("/api/files/"+devices)); got.Versions != 2 {
		t.Errorf("the old version is kept: %d versions", got.Versions)
	}
	if got := f.put(service, `"parent":"`+files.ID+`"`, "neu.csv", []byte("x\n"), 1<<16); got.Code == http.StatusCreated {
		t.Errorf("the service account makes another file: %d", got.Code)
	}
	for _, target := range []string{"/api/doc/" + page, "/api/files/" + other, "/api/files/" + other + "/content"} {
		if got := f.send(http.MethodGet, target, "", service).Code; got != http.StatusNotFound {
			t.Errorf("the service account reads %s = %d", target, got)
		}
	}
}

// TestNavigationData (T-29): the tree names the kind of a page, so a folder finds its overview, and a file names the
// pages that link to it or read it as a data table, among those the viewer reads.
func TestNavigationData(t *testing.T) {
	s := withSheets(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	folder := decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"Projekte","parent":"`+team.ID+`"}`, sameSite))
	overview := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Alle","parent":"`+folder.ID+`","kind":"overview"}`, sameSite))
	var kind string
	for _, c := range decode[apiState](t, s.get("/api/state")).Collections {
		if c.ID != team.ID {
			continue
		}
		for _, f := range c.Kids {
			for _, p := range f.Kids {
				if p.ID == overview.ID {
					kind = p.PageKind
				}
			}
		}
	}
	if kind != "overview" {
		t.Errorf("the tree names the kind of the overview: %q", kind)
	}
	files := s.root(nil, "tenant")
	csv := decode[finished](t, s.put(nil, `"parent":"`+files.ID+`"`, "liste.csv", []byte("A\n1\n"), 1<<16)).ID
	dataPage(t, s, team.ID, "Liste", "```data\nsource: underdoc:"+csv+"\n```")
	dataPage(t, s, team.ID, "Verweis", "Die [Liste](/o/"+csv+").")
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	dataPage(t, s, notes.ID, "Privat", "Meine [Liste](/o/"+csv+").")
	got := decode[apiFile](t, s.get("/api/files/"+csv)).UsedIn
	if fmt.Sprint(got) != "[Liste (link) Privat (link) Verweis (link)]" {
		t.Errorf("anna's pages that use the file: %v", got)
	}
	s.send(http.MethodGet, "/api/state", "", plain)
	if got := decode[apiFile](t, s.getWith("/api/files/"+csv, merged(plain))).UsedIn; fmt.Sprint(got) != "[Liste (link) Verweis (link)]" {
		t.Errorf("bob's: %v", got)
	}
}
