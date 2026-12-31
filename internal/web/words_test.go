// SPDX-License-Identifier: MIT

package web

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/ai"
	"github.com/Ollornog/UnderDoc/internal/datapage"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/markdown"
)

// literals are the string literals a file hands to the calls of one of the names, by the position of the argument, and
// the strings of the []string literals among them.
func literals(t *testing.T, file string, calls map[string]int) []string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	add := func(e ast.Expr) {
		if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
	}
	ast.Inspect(parsed, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		name, ok := call.Fun.(*ast.Ident)
		if !ok {
			return true
		}
		at, ok := calls[name.Name]
		if !ok || len(call.Args) <= at {
			return true
		}
		add(call.Args[at])
		if list, ok := call.Args[at].(*ast.CompositeLit); ok {
			for _, el := range list.Elts {
				add(el)
			}
		}
		return true
	})
	return out
}

// TestTheWordsOfTheTables checks what TestTheWordsOfThePages cannot see (B-36): the words of the data tables, the
// tables of fields and of spreadsheets and the network plans are not literals at a call of translate. Each has a German
// entry with the same values in the same order.
func TestTheWordsOfTheTables(t *testing.T) {
	verbs := regexp.MustCompile(`%[sdqvw]`)
	check := func(table map[string]string, what string, words []string) {
		t.Helper()
		if len(words) == 0 {
			t.Errorf("%s: no words found: the check does not see them", what)
		}
		for _, en := range words {
			de, ok := table[en]
			if !ok {
				t.Errorf("%s: no German for %q", what, en)
				continue
			}
			if want, got := verbs.FindAllString(en, -1), verbs.FindAllString(de, -1); !slices.Equal(want, got) {
				t.Errorf("%s: %q has %v, its German %v", what, en, want, got)
			}
		}
	}
	check(german, "data tables", literals(t, "../datapage/build.go", map[string]int{"say": 0}))
	check(german, "data table errors", []string{datapage.ErrFilter.Error(), datapage.ErrSort.Error(), datapage.ErrSpec.Error(), errSource.Error(),
		pageQueryText.Name, pageQueryText.Shared, pageQueryText.More})
	fields := []string{fieldTableText.Page}
	for _, c := range fieldColumns {
		fields = append(fields, c.name)
	}
	check(german, "tables of fields", fields)
	var lost []string
	for _, s := range lostSentences {
		lost = append(lost, s[0], s[1])
	}
	check(german, "lost tables", lost)

	var plan []string
	v := reflect.ValueOf(netPlanText)
	for i := range v.NumField() {
		// Name is a heading the script says; Actual and Target stand in no sentence.
		if name := v.Type().Field(i).Name; v.Field(i).Kind() == reflect.String && name != "Name" && name != "Actual" && name != "Target" {
			plan = append(plan, v.Field(i).String())
		}
	}
	for _, name := range netPlanText.Tables {
		plan = append(plan, name)
	}
	check(planGerman, "net plan", plan)
	check(planGerman, "what netplan.go says", literals(t, "netplan.go", map[string]int{"say": 0}))
	check(planGerman, "what a plan error says", literals(t, "../netplan/plan.go", map[string]int{"say": 0}))
	check(planGerman, "columns of a net plan", literals(t, "../netplan/compare.go", map[string]int{"add": 1}))
	for _, file := range []string{"../netplan/plan.go", "../netplan/devices.go"} {
		check(planGerman, file, literals(t, file, map[string]int{"errorf": 0}))
	}
	check(planGerman, "lines of a plan", literals(t, "../netplan/plan.go", map[string]int{"lineError": 1}))

	check(german, "reasons of a source", sourceReasons)
	for said, want := range map[string]string{
		"wetter gives no fields":                           "wetter liefert keine Felder",
		"not a valid source: wetter has no credential yet": "wetter hat noch keine Zugangsdaten",
		"wetter: did not answer within 10s":                "wetter: hat nicht innerhalb von 10s geantwortet",
		"wetter: the service answered 503":                 "wetter: der Dienst antwortete 503",
		"wetter: the source failed":                        "wetter: die Quelle ist gescheitert",
		"wetter: a word of the remote system":              "wetter: a word of the remote system",
	} {
		if got := fieldsError("de", "wetter", errors.New(said)).Error(); got != want {
			t.Errorf("a source that fails: %q, want %q", got, want)
		}
		if got := fieldsError("en", "wetter", errors.New(said)).Error(); got != said {
			t.Errorf("a source that fails, in English: %q", got)
		}
	}

	// The badges as the renderer writes them, so a change of their form turns this red.
	rendered, err := markdown.Parse([]byte("[a](gone.md) ![b](gone.png) [c](ftp:x) ![d](ftp:x) [[e]]")).Render(nowhere{})
	if err != nil {
		t.Fatal(err)
	}
	said := brokenIn("de", rendered.HTML)
	for _, want := range []string{
		`title="keine solche Seite oder Datei">keine solche Seite oder Datei: a<`, ">kein solches Bild: b<",
		">Art des Links nicht erlaubt: c<", ">Art des Bildes nicht erlaubt: d<", ">keine solche Seite: e<",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("a broken reference lacks %q:\n%s", want, said)
		}
	}
	if brokenIn("en", rendered.HTML) != rendered.HTML {
		t.Error("the English badges changed")
	}
	fits := `<span class="badge" data-variant="destructive" title="ambiguous, fits a.md, b.md">ambiguous, fits a.md, b.md: x</span>`
	if got := brokenIn("de", fits); !strings.Contains(got, ">mehrdeutig, passt auf a.md, b.md: x<") {
		t.Errorf("an ambiguous link: %q", got)
	}

	seen := map[string]bool{}
	for _, w := range slices.Concat(germanBroken, germanTables, germanSources, planWords) {
		key := w[0] + "\x00" + strconv.FormatBool(planGerman[w[0]] == w[1])
		if seen[key] {
			t.Errorf("%q stands twice", w[0])
		}
		seen[key] = true
	}

	if got := reasonIn("de", "this file is too large to show as tables: more than 256 sheets"); got != "diese Datei ist zu groß, um als Tabellen gezeigt zu werden: mehr als 256 Blätter" {
		t.Errorf("a limit: %q", got)
	}
	gone := tableView{rec: db.FileTable{Kind: db.TableSheet, Sheet: "Plan", Lost: lostGone}, title: "Liste.xlsx", version: db.FileVersion{Number: 2}}.place()
	if got := gone.problem("de"); got != "Blatt Plan ist nicht mehr in Liste.xlsx (Version 2 vom 01.01.0001)" {
		t.Errorf("a lost sheet: %q", got)
	}
	if got := gone.problem("en"); got != "Sheet Plan is no longer in Liste.xlsx (version 2 of 1 Jan 0001)" {
		t.Errorf("a lost sheet in English: %q", got)
	}

	// A reference to a password in a page of the folder source.
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Accept-Language", "de")
	if got := (&handler{}).noPasswords(r, markdown.SecretSentinel("0123456789")); !strings.Contains(got, ">Passwort hier nicht verfügbar<") || strings.Contains(got, "0123456789") {
		t.Errorf("a password of a folder page: %q", got)
	}
}

// TestWhyAModelIsRefusedIsSaidInGerman: the page of the AI model says in the language of its reader why a setting is
// refused, the numbers kept (T-202). The sentences come from the check itself, so a changed one turns this red.
func TestWhyAModelIsRefusedIsSaidInGerman(t *testing.T) {
	good := ai.Defaults()
	good.URL, good.Name = "https://ai.example.org/v1", "m"
	for name, change := range map[string]func(*ai.Model){
		"address": func(m *ai.Model) { m.URL = "ftp://x" },
		"long":    func(m *ai.Model) { m.URL = "https://ai.example.org/" + strings.Repeat("a", 500) },
		"name":    func(m *ai.Model) { m.Name = "" },
		"timeout": func(m *ai.Model) { m.Timeout = 0 },
		"tokens":  func(m *ai.Model) { m.MaxTokens = 0 },
		"person":  func(m *ai.Model) { m.PerPersonHour = 0 },
		"day":     func(m *ai.Model) { m.PerTenantDay = 0 },
		"target":  func(m *ai.Model) { m.URL = "http://127.0.0.1:9/v1" },
	} {
		m := good
		change(&m)
		err := m.Validate()
		if err == nil {
			t.Errorf("%s: not refused", name)
			continue
		}
		reason := strings.TrimPrefix(err.Error(), ai.ErrSetup.Error()+": ")
		if got := modelReason("en", reason); got != reason {
			t.Errorf("%s, in English: %q, want %q", name, got, reason)
		}
		if got := modelReason("de", reason); got == reason || strings.Contains(got, "%") {
			t.Errorf("%s: no German for %q: %q", name, reason, got)
		}
	}
	if got := modelReason("de", "the timeout is 1 to 120 seconds"); got != "die Zeitgrenze ist 1 bis 120 Sekunden" {
		t.Errorf("the numbers: %q", got)
	}
}

// nowhere resolves nothing: every reference is broken.
type nowhere struct{}

func (nowhere) Wiki(string) (markdown.Target, error) { return markdown.Target{}, errors.New("gone") }
func (nowhere) Link(string) (markdown.Target, bool)  { return markdown.Target{}, false }
func (nowhere) Image(string) (markdown.Target, bool) { return markdown.Target{}, false }

// TestComputedPartsSpeakGerman:what the server computes for a page is in the language of its reader, with the values
// put in; the same account's agent reads all of it in English (B-36).
func TestComputedPartsSpeakGerman(t *testing.T) {
	s := withSheets(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	files := s.root(nil, "tenant")
	put := func(name, content string) string {
		return decode[finished](t, s.put(nil, `"parent":"`+files.ID+`"`, name, []byte(content), 1<<16)).ID
	}
	devices := put("geraete.csv", "Name,Typ\nr1,Router\nsw1,Switch\n")
	actual, target := put("ist.yaml", webActualPlan), put("soll.yaml", webTargetPlan)
	folder := decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"Ideen","parent":"`+team.ID+`"}`, sameSite)).ID
	overview := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Übersicht","parent":"`+folder+`","kind":"overview"}`, sameSite)).ID
	addBlocks(t, s.site, overview, "Text.")
	idea := dataPage(t, s, folder, "Idee", "Text.")
	for id, fields := range map[string]string{
		overview: `{"lists":"here","netplan":"underdoc:` + actual + `","netplan_target":"underdoc:` + target + `"}`,
		idea:     `{"status":"open","category":"tools"}`,
	} {
		if got := s.send(http.MethodPut, "/api/pages/"+id+"/fields", fields, sameSite); got.Code != http.StatusOK {
			t.Fatalf("fields: %d %s", got.Code, got.Body)
		}
	}
	addBlocks(t, s.site, overview,
		"```data\nsource: underdoc:"+devices+"\nfilter: Ort=Haus\n```",
		"```data\nsource: underdoc:"+devices+"\n```",
		"```data\nsource: file:alt.csv\n```")
	if got := s.send(http.MethodPut, "/api/language", `{"language":"de"}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("choose German: %d %s", got.Code, got.Body)
	}

	doc := decode[apiDocument](t, s.get("/api/doc/"+overview))
	var page strings.Builder
	for _, b := range doc.Blocks {
		page.WriteString(b.HTML)
	}
	for _, a := range doc.Auto {
		page.WriteString(a.HTML)
	}
	for _, want := range []string{"geraete.csv hat keine Spalte &#34;Ort&#34;, die der Filter nennt.", ">2 Zeilen.<",
		"Die Datei &#34;alt.csv&#34; wurde beim Import dieser Seite nicht gefunden",
		"Der Soll-Plan enthält die Änderungen auf ist.yaml.", "Soll gegen Ist: 1 neu, 1 entfällt, 1 geändert.",
		"<td>~ geändert</td>", "<th>Änderung</th><th>Standort</th><th>Netz</th>", ">Netze</figcaption>", "(entfällt)",
		"<th>Seite</th><th>Kategorie</th><th>Status</th>"} {
		if !strings.Contains(page.String(), want) {
			t.Errorf("the German page lacks %q:\n%s", want, page.String())
		}
	}

	// A plan that breaks the form: UnderDoc's own sentence is German too, with the line and the key.
	broken := put("kaputt.yaml", "titel: x\nstandorte:\n  - id: a\n    farbe: rot\n")
	wrong := dataPage(t, s, team.ID, "Kaputt", "Text.")
	s.send(http.MethodPut, "/api/pages/"+wrong+"/fields", `{"netplan":"underdoc:`+broken+`"}`, sameSite)
	var said strings.Builder
	for _, a := range decode[apiDocument](t, s.get("/api/doc/"+wrong)).Auto {
		said.WriteString(a.HTML)
	}
	if want := "Der Ist-Plan kaputt.yaml kann nicht gelesen werden: Zeile 4: der Schlüssel &#34;farbe&#34; gehört nicht zur Form"; !strings.Contains(said.String(), want) {
		t.Errorf("the broken plan lacks %q:\n%s", want, said.String())
	}

	// The API names UnderDoc's own templates in English; the workspace says them in the chosen language (T-202).
	if got := s.get("/api/templates").Body.String(); !strings.Contains(got, "Meeting notes") {
		t.Errorf("the templates of a German account: %s", got)
	}

	got, _ := call(t, mcpSession(t, s.http, annasAgent), "read", map[string]any{"pages": []string{overview}, "automatic": true})
	for _, want := range []string{`geraete.csv has no column "Ort", which the filter names.`, "2 rows.", "was not found when this page was imported",
		"Target against actual: 1 added, 1 removed, 1 changed.", "| Change | Site | Network |", "| ~ changed |", "| Page | Category | Status |"} {
		if !strings.Contains(got, want) {
			t.Errorf("the agent of a German account lacks %q:\n%s", want, got)
		}
	}
}
