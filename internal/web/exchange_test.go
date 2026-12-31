// SPDX-License-Identifier: MIT

package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/markdown"
	"github.com/Ollornog/gridport"
)

// readTable reads a downloaded table back with gridport: every visible cell as it shows in English, by address.
func readTable(t *testing.T, got *httptest.ResponseRecorder, contentType string) map[string]string {
	t.Helper()
	if got.Code != http.StatusOK {
		t.Fatalf("download = %d %s", got.Code, got.Body.String())
	}
	b := got.Body.Bytes()
	wb, err := gridport.Read(context.Background(), bytes.NewReader(b), int64(len(b)), contentType, "x.csv")
	if err != nil {
		t.Fatalf("the download does not read as %s: %v", contentType, err)
	}
	out := map[string]string{}
	for _, s := range wb.Sheets {
		for _, r := range s.Rows {
			for _, c := range r.Cells {
				out[gridport.CellName(r.N, c.Col)] = wb.Display(c, gridport.English)
			}
		}
	}
	return out
}

// mdJSON is the body of a request that writes a block.
func mdJSON(md string) string {
	b, _ := json.Marshal(map[string]string{"md": md})
	return string(b)
}

var downloads = map[string]string{"csv": gridport.TypeCSV, "xlsx": gridport.TypeXLSX, "ods": gridport.TypeODS}

// TestATableOfAPageDownloads (ADR-37): a Markdown table of a block downloads as CSV, XLSX and ODS with its cells as
// text; a password stays a word, an embedded part its reader may not read stays out, and whoever may not read the page
// gets nothing.
func TestATableOfAPageDownloads(t *testing.T) {
	s := withDatabase(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	plan := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`, sameSite))
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	secret := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Mine","parent":"`+notes.ID+`"}`, sameSite))
	part := decode[apiBlock](t, s.send(http.MethodPost, "/api/pages/"+secret.ID+"/blocks", `{"md":"The <!-- part t1 -->hidden word<!-- /part t1 --> here."}`, sameSite))
	body := "Before.\n\n| Device | Note |\n|---|---|\n| **Router** | =1+1 |\n| Switch | ::secret{id=\"7k2m9q4x1c\"} |\n| AP | :embed{ref=\"" + secret.ID + "#" + part.ID + ".t1\"} |"
	b := decode[apiBlock](t, s.send(http.MethodPost, "/api/pages/"+plan.ID+"/blocks", mdJSON(body), sameSite))
	if b.ID == "" {
		t.Fatal("the block was not made")
	}
	for format, contentType := range downloads {
		url := "/api/pages/" + plan.ID + "/blocks/" + b.ID + "/table?format=" + format
		// Anna reads the part she embedded; Bob may not read her notes.
		anna := readTable(t, s.get(url), contentType)
		formula := "=1+1" // a text in XLSX and ODS, defused in a CSV
		if format == "csv" {
			formula = "'=1+1"
		}
		if anna["A1"] != "Device" || anna["A2"] != "Router" || anna["B2"] != formula || anna["B3"] != "(password)" || anna["B4"] != "hidden word" {
			t.Errorf("%s for Anna: %v", format, anna)
		}
		bobs := readTable(t, s.getWith(url, bob), contentType)
		if strings.Contains(fmt.Sprint(bobs), "hidden word") || bobs["A4"] != "AP" {
			t.Errorf("%s for Bob: %v", format, bobs)
		}
	}
	raw := s.get("/api/pages/" + plan.ID + "/blocks/" + b.ID + "/table?format=csv").Body.String()
	if strings.Contains(raw, "7k2m9q4x1c") || !strings.Contains(raw, `"'=1+1"`) {
		t.Errorf("the CSV names the password or starts a formula:\n%s", raw)
	}
	for target, want := range map[string]int{
		"/api/pages/" + plan.ID + "/blocks/" + b.ID + "/table?n=1":           http.StatusNotFound,
		"/api/pages/" + plan.ID + "/blocks/b99/table":                        http.StatusNotFound,
		"/api/pages/" + plan.ID + "/blocks/" + b.ID + "/table?format=pdf":    http.StatusBadRequest,
		"/api/pages/" + secret.ID + "/blocks/" + part.ID + "/table":          http.StatusNotFound,
		"/api/pages/" + team.ID + "/blocks/b1/table":                         http.StatusNotFound,
		"/api/pages/" + secret.ID + "/blocks/" + part.ID + "/table?format=x": http.StatusBadRequest,
	} {
		if got := s.get(target).Code; got != want {
			t.Errorf("%s = %d, want %d", target, got, want)
		}
	}
	// Bob may not read Anna's notes: the same 404 as a page that is not there.
	if got := s.getWith("/api/pages/"+secret.ID+"/blocks/"+part.ID+"/table", bob).Code; got != http.StatusNotFound {
		t.Errorf("Anna's page for Bob = %d", got)
	}
}

// TestADataTableDownloadsWhatItsReaderReads: a data table of a page downloads with the rows of its file for whoever may
// read the file, and with none for whoever may not, as the page shows it.
func TestADataTableDownloadsWhatItsReaderReads(t *testing.T) {
	s := withFiles(t)
	mine := s.root(nil, db.RootUser)
	up := decode[finished](t, s.put(nil, fmt.Sprintf(`"parent":%q`, mine.ID), "devices.csv", []byte("Name,Port\nrouter,9100\nswitch,515\n"), 4096))
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	plan := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`, sameSite))
	b := decode[apiBlock](t, s.send(http.MethodPost, "/api/pages/"+plan.ID+"/blocks", "{\"md\":\"```data\\nsource: underdoc:"+up.ID+"\\ntitle: Devices\\n```\"}", sameSite))
	for format, contentType := range downloads {
		url := "/api/pages/" + plan.ID + "/blocks/" + b.ID + "/table?format=" + format
		got := s.get(url)
		if format == "xlsx" && !strings.Contains(got.Header().Get("Content-Disposition"), `filename=Devices.xlsx`) {
			t.Errorf("named %q", got.Header().Get("Content-Disposition"))
		}
		anna := readTable(t, got, contentType)
		if anna["A1"] != "Name" || anna["A3"] != "switch" || anna["B2"] != "9100" {
			t.Errorf("%s for Anna: %v", format, anna)
		}
		if bobs := s.getWith(url, bob).Body.String(); strings.Contains(bobs, "router") || strings.Contains(bobs, "9100") {
			t.Errorf("%s for Bob holds the rows of a file he may not read", format)
		}
	}
}

// TestASheetRangeExports: a range of a sheet downloads as XLSX and ODS with the visible cells only; whoever may not read
// the file gets nothing.
func TestASheetRangeExports(t *testing.T) {
	s := withFiles(t)
	mine := s.root(nil, db.RootUser)
	up := decode[finished](t, s.put(nil, fmt.Sprintf(`"parent":%q`, mine.ID), "budget.xlsx", sheetFixture(t, "budget.xlsx"), 4096))
	for format, contentType := range downloads {
		url := "/api/files/" + up.ID + "/sheets/export?sheet=Budget&format=" + format
		cells := readTable(t, s.get(url), contentType)
		if cells["A1"] != "Item" || cells["A2"] != "Rent" {
			t.Errorf("%s: %v", format, cells)
		}
		for _, v := range cells {
			if strings.Contains(v, "hidden") || strings.Contains(v, "Hidden") {
				t.Errorf("%s holds a hidden cell: %q", format, v)
			}
		}
		if got := s.getWith(url, bob).Code; got != http.StatusNotFound {
			t.Errorf("%s for Bob = %d", format, got)
		}
	}
	if got := s.get("/api/files/" + up.ID + "/sheets/export?sheet=Secret&format=xlsx").Code; got != http.StatusBadRequest {
		t.Errorf("the hidden sheet = %d", got)
	}
}

// multipartFile is a form with the file and the fields given.
func multipartFile(t *testing.T, name string, content []byte, fields map[string]string) (string, string) {
	t.Helper()
	var b bytes.Buffer
	form := multipart.NewWriter(&b)
	for k, v := range fields {
		_ = form.WriteField(k, v)
	}
	part, err := form.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(content)
	_ = form.Close()
	return b.String(), form.FormDataContentType()
}

func (s *site) importTable(parent, name string, content []byte, fields map[string]string, who map[string]string) *httptest.ResponseRecorder {
	s.t.Helper()
	body, contentType := multipartFile(s.t, name, content, fields)
	return s.send(http.MethodPost, "/api/objects/"+parent+"/import-table", body, merged2(merged2(sameSite, who), map[string]string{"Content-Type": contentType}))
}

// TestAForeignTableComesInAsAPage (ADR-37): a CSV and a workbook become a new page of Markdown tables under a place the
// person may create in; the page inherits its rights; nothing of the file becomes markup, a link, an embedding or a
// password reference; a reader of the place cannot import into it; passwords typed as text stop it.
func TestAForeignTableComesInAsAPage(t *testing.T) {
	s := withDatabase(t)
	team := decode[apiNode](t, s.send(http.MethodPost, "/api/collections", `{"title":"Team"}`, sameSite))
	if got := s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"tenant","role":"read"}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("grant: %d", got.Code)
	}
	csv := []byte("Name,Link,Note\nrouter,[x](https://example.org),:embed{ref=\"8p3n5v2w6h#b2.t1\"}\nswitch,<b>bold</b>,::secret{id=\"7k2m9q4x1c\"}\n")
	got := s.importTable(team.ID, "devices.csv", csv, nil, nil)
	if got.Code != http.StatusCreated {
		t.Fatalf("import = %d %s", got.Code, got.Body.String())
	}
	page := decode[apiNode](t, got)
	if page.Title != "devices" {
		t.Errorf("title %q", page.Title)
	}
	doc := decode[apiDocument](t, s.getWith("/api/doc/"+page.ID, bob))
	if len(doc.Blocks) != 1 {
		t.Fatalf("Bob reads the imported page as the team does: %+v", doc)
	}
	html := doc.Blocks[0].HTML
	for _, bad := range []string{"<a ", "<b>", "data-embed", "data-secret", "editor-embed"} {
		if strings.Contains(html, bad) {
			t.Errorf("the file became %s: %s", bad, html)
		}
	}
	for _, want := range []string{"<table", "router", "[x](https://example.org)", ":embed{ref=", "&lt;b&gt;bold&lt;/b&gt;", "::secret{id="} {
		if !strings.Contains(html, want) {
			t.Errorf("the text %q is not in the table: %s", want, html)
		}
	}
	// A workbook: one heading and one table per visible sheet, the hidden sheet left out, the cells as they show.
	wb := s.importTable(team.ID, "budget.xlsx", sheetFixture(t, "budget.xlsx"), map[string]string{"title": "Budget 2026"}, nil)
	if wb.Code != http.StatusCreated {
		t.Fatalf("workbook = %d %s", wb.Code, wb.Body.String())
	}
	md := decode[apiDocument](t, s.get("/api/doc/"+decode[apiNode](t, wb).ID))
	if md.Title != "Budget 2026" || len(md.Blocks) != 4 || md.Blocks[0].Markdown != "## Budget" || !strings.Contains(md.Blocks[1].Markdown, "| Rent |") {
		t.Errorf("the workbook as a page: %q %d %+v", md.Title, len(md.Blocks), md.Blocks)
	}
	for _, blk := range md.Blocks {
		if strings.Contains(blk.Markdown, "Secret") || strings.Contains(blk.Markdown, "salary") {
			t.Errorf("the hidden sheet came in: %s", blk.Markdown)
		}
	}
	// Bob reads the team: he may not make a page in it.
	if got := s.importTable(team.ID, "devices.csv", csv, nil, bob); got.Code != http.StatusForbidden && got.Code != http.StatusNotFound {
		t.Errorf("Bob imports into a place he reads = %d", got.Code)
	}
	// A place Bob cannot see is not there for him, as any object he may not read.
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	if got := s.importTable(notes.ID, "devices.csv", csv, nil, bob); got.Code != http.StatusNotFound {
		t.Errorf("Bob imports into Anna's notes = %d", got.Code)
	}
	// Passwords typed as text stop it until the person says they are none.
	pw := []byte("Router,Password\nr1,Sommer2026x\n")
	if got := s.importTable(team.ID, "pw.csv", pw, nil, nil); got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), "password") {
		t.Errorf("a password typed as text = %d %s", got.Code, got.Body.String())
	}
	if got := s.importTable(team.ID, "pw.csv", pw, map[string]string{"plain": "1"}, nil); got.Code != http.StatusCreated {
		t.Errorf("named plain = %d %s", got.Code, got.Body.String())
	}
	// The import reads a table as the editor does (T-84): a value after a cell that names a password stops it too, a
	// head after a head that names one does not, unless the table has two columns: then the heads may be a pair as
	// well, and the column under Password still counts (review of T-84).
	if got := s.importTable(team.ID, "pairs.csv", []byte("Key,Value\nPassword,Sommer2026x\n"), nil, nil); got.Code != http.StatusUnprocessableEntity {
		t.Errorf("a password after its label in the row = %d %s", got.Code, got.Body.String())
	}
	if got := s.importTable(team.ID, "heads.csv", []byte("Password,Notes,Owner\n,the router,anna\n"), nil, nil); got.Code != http.StatusCreated {
		t.Errorf("a head after the head Password = %d %s", got.Code, got.Body.String())
	}
	for name, content := range map[string]string{"pair-head.csv": "Password,Sommer2026SECRET\n", "pair-column.csv": "Password,Notes\nSommer2026x,the router\n"} {
		if got := s.importTable(team.ID, name, []byte(content), nil, nil); got.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: a password of a table of two columns = %d %s", name, got.Code, got.Body.String())
		}
	}
	for name, content := range map[string][]byte{"notes.txt": []byte("just text"), "broken.xlsx": []byte("PK\x03\x04broken")} {
		if got := s.importTable(team.ID, name, content, nil, nil); got.Code != http.StatusBadRequest && got.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d", name, got.Code)
		}
	}
	body, contentType := multipartFile(t, "devices.csv", csv, nil)
	if got := s.send(http.MethodPost, "/api/objects/"+team.ID+"/import-table", body, map[string]string{"Content-Type": contentType, "Sec-Fetch-Site": "cross-site"}); got.Code != http.StatusForbidden {
		t.Errorf("an import from another site = %d", got.Code)
	}
	// The place is looked at before the file: one Bob cannot see is not there, whatever he sends.
	if got := s.send(http.MethodPost, "/api/objects/"+notes.ID+"/import-table", "", merged2(sameSite, merged2(bob, map[string]string{"Content-Type": "text/plain"}))); got.Code != http.StatusNotFound {
		t.Errorf("Bob sends nothing to Anna's notes = %d", got.Code)
	}
}

// TestPrintableLoadsNothing: what a block renders to loses every element that loads or runs something before it goes to
// the converter; a picture is named by its alternative text.
func TestPrintableLoadsNothing(t *testing.T) {
	in := `<p>a<img src="/api/files/x/content" alt="Rack &amp; plan">b<img src='//evil/x'></p><script>alert(1)</script><SCRIPT src=x></SCRIPT>` +
		`<iframe src="https://example.org"></iframe><link rel="stylesheet" href="https://example.org/x.css"><style>@import url(x)</style>` +
		`<video src="x"></video><object data="x"></object><embed src="x"><audio src="x"></audio>`
	out := printable(in, "en")
	for _, bad := range []string{"<img", "<script", "<SCRIPT", "<iframe", "<link", "<style", "<video", "<object", "<embed", "<audio", "src=", "href=", "@import"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q left in %s", bad, out)
		}
	}
	if !strings.Contains(out, "Picture: Rack &amp; plan") || !strings.Contains(out, ">Picture</span></p>") {
		t.Errorf("the pictures are not named: %s", out)
	}
}

// printOffice stands in for the Office module that converts HTML: it keeps the page it was sent.
type printOffice struct {
	fakeOffice
	page string
}

func (p *printOffice) HTMLToPDF(_ context.Context, page []byte, out io.Writer) error {
	p.page = string(page)
	_, err := io.WriteString(out, "%PDF-1.7 printed")
	return err
}

// TestAPageSavesAsPDF (ADR-37): with the Office module a page goes to it as one HTML document of what its reader sees,
// which names nothing outside itself; a password never leaves; without the module, or for a page the person may not
// read, there is no PDF.
func TestAPageSavesAsPDF(t *testing.T) {
	s := withFiles(t)
	office := &printOffice{}
	s.site = newSite(t, Options{DB: s.db, Store: s.store, Office: office}, sample)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	plan := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan <&>","parent":"`+team.ID+`"}`, sameSite))
	if b := decode[apiBlock](t, s.send(http.MethodPost, "/api/pages/"+plan.ID+"/blocks", mdJSON("## Network\n\n| A | B |\n|---|---|\n| 1 | ::secret{id=\"7k2m9q4x1c\"} |\n\n![rack](/api/files/7k2m9q4x1c/content)\n\n<script>alert(1)</script>"), sameSite)); b.ID == "" {
		t.Fatal("the block was not made")
	}
	got := s.getWith("/api/pages/"+plan.ID+"/pdf", bob)
	if got.Code != http.StatusOK || got.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(got.Body.String(), "%PDF-") {
		t.Fatalf("pdf = %d %v %.40q", got.Code, got.Header(), got.Body.String())
	}
	page := office.page
	for _, want := range []string{"Content-Security-Policy", "default-src 'none'", "<h1>Plan &lt;&amp;&gt;</h1>", "Network", "<table", "Picture: rack"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q:\n%s", want, page)
		}
	}
	for _, bad := range []string{"<script", "<img", "7k2m9q4x1c", "<link", "src="} {
		if strings.Contains(page, bad) {
			t.Errorf("the page holds %q:\n%s", bad, page)
		}
	}
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	mine := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Mine","parent":"`+notes.ID+`"}`, sameSite))
	if got := s.getWith("/api/pages/"+mine.ID+"/pdf", bob).Code; got != http.StatusNotFound {
		t.Errorf("Anna's page for Bob = %d", got)
	}
	if got := s.get("/api/pages/" + team.ID + "/pdf").Code; got != http.StatusNotFound {
		t.Errorf("a collection = %d", got)
	}
	s.site = newSite(t, Options{DB: s.db, Store: s.store, Office: &fakeOffice{}}, sample)
	if got := s.get("/api/pages/" + plan.ID + "/pdf").Code; got != http.StatusNotFound {
		t.Errorf("an Office module without HTML = %d", got)
	}
}

// TestAnImportKeepsPasswordsAsPasswords (ADR-37, ADR-7): with keep=1 each value that looks like a password typed as
// text becomes a password of the new page in the same step, as the editor's Keep it as a password does: the page holds
// only its reference, the rest of the cell stays text, the value reveals as it was and is in no answer and no log.
// Without a vault nothing is imported.
func TestAnImportKeepsPasswordsAsPasswords(t *testing.T) {
	s, logged, _ := withVault(t, testKey(t))
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	under, own := testValue(t), testValue(t)
	csv := []byte("Router,Password,Note\nr1," + under + ",password: " + own + "\nr2,,no secret here\n")
	got := s.importTable(team.ID, "routers.csv", csv, map[string]string{"keep": "1"}, nil)
	if got.Code != http.StatusCreated {
		t.Fatalf("import with keep = %d %s", got.Code, got.Body.String())
	}
	page := decode[apiNode](t, got).ID
	doc := s.get("/api/doc/" + page).Body.String()
	md := decode[apiDocument](t, s.get("/api/doc/"+page)).Blocks[0].Markdown
	refs := markdown.SecretRef.FindAllStringSubmatch(md, -1)
	if len(refs) != 2 || !strings.Contains(md, "password\\: ::secret{id=") || !strings.Contains(md, "no secret here") {
		t.Fatalf("the table holds %d references: %s", len(refs), md)
	}
	for i, want := range []string{under, own} {
		if code, value := s.reveal(refs[i][1], "show", sameSite); code != http.StatusOK || value != want {
			t.Errorf("password %d reveals %d", i, code)
		}
	}
	for _, value := range []string{under, own} {
		if strings.Contains(doc, value) || strings.Contains(got.Body.String(), value) || strings.Contains(logged.String(), value) {
			t.Errorf("a kept password shows as text in the page, the answer or the log")
		}
	}
	// Keeping passwords opens no way past the right to create: Bob cannot import into Anna's own collection.
	own2 := decode[apiNode](t, s.send(http.MethodPost, "/api/collections", `{"title":"Anna's"}`, sameSite))
	if got := s.importTable(own2.ID, "routers.csv", csv, map[string]string{"keep": "1"}, plain); got.Code != http.StatusNotFound {
		t.Errorf("Bob keeps passwords in Anna's collection = %d", got.Code)
	}
	// Without a vault no password can be kept: nothing is imported.
	plainSite := withDatabase(t)
	other := decode[apiNode](t, plainSite.send(http.MethodPost, "/api/collections", `{"title":"Team"}`, sameSite))
	if got := plainSite.importTable(other.ID, "routers.csv", csv, map[string]string{"keep": "1"}, nil); got.Code != http.StatusServiceUnavailable {
		t.Errorf("keep without a vault = %d %s", got.Code, got.Body.String())
	}
	for _, c := range decode[apiState](t, plainSite.get("/api/state")).Collections {
		if c.ID == other.ID && len(c.Kids) != 0 {
			t.Errorf("keep without a vault made a page: %+v", c.Kids)
		}
	}
}
