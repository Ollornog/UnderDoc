// SPDX-License-Identifier: MIT

package web

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/module"
)

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(files[name]))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func (s *site) importZip(into string, content []byte, fields, who map[string]string) *httptest.ResponseRecorder {
	s.t.Helper()
	body, contentType := multipartFile(s.t, "upload.zip", content, fields)
	return s.send(http.MethodPost, "/api/objects/"+into+"/import-zip", body, merged2(merged2(sameSite, who), map[string]string{"Content-Type": contentType}))
}

type zipAnswer struct {
	Node     apiNode  `json:"node"`
	Objects  int      `json:"objects"`
	Pictures int      `json:"pictures"`
	Warnings []string `json:"warnings"`
}

// TestImportAZipOfMarkdown (T-111): the folders, pages, pictures and links of a zip become a folder of pages under the
// place, with its rights; nothing in the zip sets a right, an owner, privacy or an ID; passwords typed as text stop it.
func TestImportAZipOfMarkdown(t *testing.T) {
	s := withFiles(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	if got := s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"tenant","role":"read"}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("grant: %d", got.Code)
	}
	old := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Old","parent":"`+team.ID+`"}`, sameSite))
	png := "\x89PNG\r\n\x1a\nrack"
	files := map[string]string{
		"Handbook/.underdoc.yaml": "title: Handbook\nkind: collection\naccess: edit\nprivate: true\ninherit: false\nrights:\n  - everyone: true\n    allow: [write]\n",
		"Handbook/Start.md": "---\nid: " + old.ID + "\nowner: bob\naccess: edit\ntags: [net]\n---\n# Start\n\n" +
			"See [the rack](Sub/Rack.md) and [[Rack]].\n\n![rack](img/rack.png)\n\n```\n![code](img/rack.png)\n```\n",
		"Handbook/Sub/Rack.md":    "---\nid: 8p3n5v2w6h\n---\n# Rack\n\n![again](../img/rack.png) back to [start](../Start.md), by ID [old](/o/" + old.ID + ").\n",
		"Handbook/img/rack.png":   png,
		"Handbook/img/unused.pdf": "%PDF-1.4",
		"__MACOSX/Handbook/._x":   "junk",
	}
	got := s.importZip(team.ID, zipOf(t, files), nil, nil)
	if got.Code != http.StatusCreated {
		t.Fatalf("import = %d %s", got.Code, got.Body.String())
	}
	in := decode[zipAnswer](t, got)
	if in.Node.Title != "Handbook" || in.Node.Kind != "folder" || in.Objects != 4 || in.Pictures != 2 {
		t.Fatalf("imported %+v", in)
	}
	if len(in.Warnings) != 1 || !strings.Contains(in.Warnings[0], "img/unused.pdf") {
		t.Errorf("warnings: %q", in.Warnings)
	}
	ids := map[string]string{}
	var walk func(n apiNode)
	walk = func(n apiNode) {
		ids[n.Title] = n.ID
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(in.Node)
	start, rack := ids["Start"], ids["Rack"]
	if start == "" || rack == "" || ids["Sub"] == "" || ids["img"] != "" || start == old.ID || rack == "8p3n5v2w6h" {
		t.Fatalf("tree: %v", ids)
	}
	doc := decode[apiDocument](t, s.get("/api/doc/"+start))
	var text []string
	for _, b := range doc.Blocks {
		text = append(text, b.Markdown)
	}
	page := strings.Join(text, "\n\n")
	for _, want := range []string{"[the rack](/o/" + rack + ")", "[Rack](/o/" + rack + ")", "![rack](/api/pages/" + start + "/attachments/a1)", "```\n![code](img/rack.png)\n```"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q:\n%s", want, page)
		}
	}
	back := decode[apiDocument](t, s.get("/api/doc/"+rack))
	md := back.Blocks[len(back.Blocks)-1].Markdown
	for _, want := range []string{"![again](/api/pages/" + rack + "/attachments/a1)", "[start](/o/" + start + ")", "[old](/o/" + start + ")"} {
		if !strings.Contains(md, want) {
			t.Errorf("the second page lacks %q: %s", want, md)
		}
	}
	if c := s.getWith("/api/pages/"+start+"/attachments/a1", merged(bob)); c.Code != http.StatusOK || c.Body.String() != png {
		t.Errorf("the picture = %d %q", c.Code, c.Body.String())
	}
	// The rights are those of the place: bob reads and may not write, and nothing became private or his.
	if w := s.send(http.MethodPost, "/api/pages/"+start+"/blocks", mdJSON("no"), merged2(sameSite, bob)); w.Code != http.StatusForbidden {
		t.Errorf("bob writes in the imported page = %d", w.Code)
	}
	if w := s.send(http.MethodPost, "/api/pages", `{"title":"x","parent":"`+in.Node.ID+`"}`, merged2(sameSite, bob)); w.Code != http.StatusForbidden {
		t.Errorf("bob makes a page in the imported folder = %d", w.Code)
	}

	// Who may not create there imports nothing, and a place one cannot see is not there, before the file is read.
	small := zipOf(t, map[string]string{"A.md": "# A\n"})
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	root := s.root(nil, "tenant")
	for name, c := range map[string]struct {
		into string
		who  map[string]string
		code int
	}{
		"a reader":        {team.ID, bob, http.StatusForbidden},
		"another's notes": {notes.ID, bob, http.StatusNotFound},
		"an agent":        {team.ID, map[string]string{"Remote-Auth": "apikey"}, http.StatusForbidden},
		"another site":    {team.ID, map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		"the view Files":  {root.ID, nil, http.StatusBadRequest},
	} {
		if got := s.importZip(c.into, small, map[string]string{"title": "A"}, c.who); got.Code != c.code {
			t.Errorf("%s: %d %s", name, got.Code, got.Body.String())
		}
	}

	// The place is looked at before the file: one Bob cannot see is not there, whatever he sends.
	if got := s.send(http.MethodPost, "/api/objects/"+notes.ID+"/import-zip", "", merged2(sameSite, merged2(bob, map[string]string{"Content-Type": "text/plain"}))); got.Code != http.StatusNotFound {
		t.Errorf("Bob sends nothing to Anna's notes = %d", got.Code)
	}
	// Text a write of the editor would be refused for (T-20) stops the whole import, naming its page.
	twice := zipOf(t, map[string]string{"A.md": "# A\n", "Twice.md": "# Twice\n\n<!-- part t1 -->a<!-- /part t1 --> <!-- part t1 -->b<!-- /part t1 -->\n"})
	if got := s.importZip(team.ID, twice, map[string]string{"title": "Bad"}, nil); got.Code != http.StatusBadRequest || !strings.Contains(got.Body.String(), "Twice") {
		t.Errorf("a blocking writing rule = %d %s", got.Code, got.Body.String())
	}

	// A password typed as text stops it, in the text or in the description, until the person says it is none.
	for _, md := range []string{"# Router\n\nRouter password: Sommer2026x\n", "---\ndescription: 'Router password: Sommer2026x'\n---\n# Router\n"} {
		pw := zipOf(t, map[string]string{"Net/Router.md": md})
		got := s.importZip(team.ID, pw, nil, nil)
		if got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), "Router.md") || strings.Contains(got.Body.String(), "Sommer2026x") {
			t.Errorf("a password typed as text = %d %s", got.Code, got.Body.String())
		}
	}
	before := len(decode[apiState](t, s.get("/api/state")).Collections)
	pw := zipOf(t, map[string]string{"Net/Router.md": "# Router\n\nRouter password: Sommer2026x\n"})
	if got := s.importZip(team.ID, pw, map[string]string{"plain": "1"}, nil); got.Code != http.StatusCreated {
		t.Errorf("named plain = %d %s", got.Code, got.Body.String())
	}
	if after := len(decode[apiState](t, s.get("/api/state")).Collections); after != before {
		t.Errorf("collections %d, before %d", after, before)
	}

	// A zip that leads outside its folder, or is none, is refused whole.
	for name, content := range map[string][]byte{
		"outside": zipOf(t, map[string]string{"A.md": "# A\n", "../evil.md": "# E\n"}),
		"rooted":  zipOf(t, map[string]string{"/etc/evil.md": "# E\n"}),
		"no zip":  []byte("just text"),
	} {
		if got := s.importZip(team.ID, content, map[string]string{"title": "Bad"}, nil); got.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, got.Code, got.Body.String())
		}
	}
	if strings.Contains(s.get("/api/state").Body.String(), `"Bad"`) {
		t.Error("a refused zip left something behind")
	}

	// A picture larger than a file may be, or an instance without files: nothing is imported.
	big := zipOf(t, map[string]string{"B.md": "# B\n\n![big](big.png)\n", "big.png": png + strings.Repeat("x", 1<<20)})
	if got := s.importZip(team.ID, big, map[string]string{"title": "TooBig"}, nil); got.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("a picture too large = %d %s", got.Code, got.Body.String())
	}
	if err := s.db.SetTenantModules(inMain(), []string{module.Documents}); err != nil {
		t.Fatal(err)
	}
	if got := s.importZip(team.ID, zipOf(t, files), map[string]string{"title": "NoFiles"}, nil); got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), "pictures") {
		t.Errorf("pictures without files = %d %s", got.Code, got.Body.String())
	}
	if got := s.importZip(team.ID, small, map[string]string{"title": "TextOnly"}, nil); got.Code != http.StatusCreated {
		t.Errorf("text without files = %d %s", got.Code, got.Body.String())
	}
	state := s.get("/api/state").Body.String()
	if strings.Contains(state, "TooBig") || strings.Contains(state, "NoFiles") {
		t.Error("a refused import left something behind")
	}
}

// TestImportAZipWithManyPictures (T-111): every picture of a later page arrives as itself, its address in the text
// leading to its own content.
func TestImportAZipWithManyPictures(t *testing.T) {
	s := withFiles(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	png := "\x89PNG\r\n\x1a\n"
	files := map[string]string{"W/A.md": "# A\n\n![a](a.png)\n", "W/a.png": png + "a"}
	b := "# B\n\n"
	for i := range 25 {
		b += fmt.Sprintf("![%02d](p%d.png)\n\n", i, i)
		files[fmt.Sprintf("W/p%d.png", i)] = png + fmt.Sprintf("picture %d", i)
	}
	files["W/B.md"] = b
	got := s.importZip(team.ID, zipOf(t, files), nil, nil)
	if got.Code != http.StatusCreated {
		t.Fatalf("import = %d %s", got.Code, got.Body.String())
	}
	in := decode[zipAnswer](t, got)
	if in.Pictures != 26 || len(in.Node.Kids) != 2 {
		t.Fatalf("imported %+v", in)
	}
	var text strings.Builder
	for _, block := range decode[apiDocument](t, s.get("/api/doc/"+in.Node.Kids[1].ID)).Blocks {
		text.WriteString(block.Markdown + "\n")
	}
	found := regexp.MustCompile(`!\[(\d\d)\]\(([^)]*)\)`).FindAllStringSubmatch(text.String(), -1)
	if len(found) != 25 {
		t.Fatalf("%d pictures in the text: %s", len(found), text.String())
	}
	for _, m := range found {
		n, _ := strconv.Atoi(m[1])
		if c := s.getWith(m[2], merged(nil)); c.Code != http.StatusOK || c.Body.String() != png+fmt.Sprintf("picture %d", n) {
			t.Errorf("picture %d at %s = %d %q", n, m[2], c.Code, c.Body.String())
		}
	}
}

// A large import of a zip brings the statistics up to date at most once in ten minutes (review of T-80): the second
// one right after the first comes in and names that in its warnings.
func TestASecondLargeZipWarns(t *testing.T) {
	s := withFiles(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	files := map[string]string{}
	for i := range db.AnalyzeAfter {
		files[fmt.Sprintf("Many/P%d.md", i)] = fmt.Sprintf("# P%d\n", i)
	}
	content := zipOf(t, files)
	first := s.importZip(team.ID, content, nil, nil)
	if first.Code != http.StatusCreated || strings.Contains(first.Body.String(), "statistics") {
		t.Fatalf("the first large zip = %d %s", first.Code, first.Body.String())
	}
	second := s.importZip(team.ID, content, nil, nil)
	if second.Code != http.StatusCreated {
		t.Fatalf("the second large zip = %d %s", second.Code, second.Body.String())
	}
	if in := decode[zipAnswer](t, second); !slices.ContainsFunc(in.Warnings, func(w string) bool { return strings.Contains(w, "less than 10 minutes") }) {
		t.Errorf("the second large zip warns: %q", in.Warnings)
	}
}

func (s *site) importHTML(into, name string, content []byte, fields, who map[string]string) *httptest.ResponseRecorder {
	s.t.Helper()
	body, contentType := multipartFile(s.t, name, content, fields)
	return s.send(http.MethodPost, "/api/objects/"+into+"/import-html", body, merged2(merged2(sameSite, who), map[string]string{"Content-Type": contentType}))
}

func (s *site) pageText(id string) string {
	s.t.Helper()
	var text []string
	for _, b := range decode[apiDocument](s.t, s.get("/api/doc/"+id)).Blocks {
		text = append(text, b.Markdown)
	}
	return strings.Join(text, "\n\n")
}

// TestImportHTML (T-208): one HTML file becomes a page of the place with its rights, a zip of HTML files a folder of
// pages with their pictures as attachments and the links between them; scripts, event attributes and javascript:
// addresses stay out; who may not create there imports nothing; a password typed as text stops it.
func TestImportHTML(t *testing.T) {
	s := withFiles(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	if got := s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"tenant","role":"read"}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("grant: %d", got.Code)
	}
	page := `<html><head><title>Runbook</title><script>alert("x")</script></head><body onload="alert(1)">
<h2>Steps</h2><ol><li>Check <a href="javascript:alert(2)">this</a></li><li>Call <a href="https://example.com/help">help</a></li></ol>
<p><img src="x.png" onerror="alert(3)" alt="A rack"></p></body></html>`
	got := s.importHTML(team.ID, "runbook.html", []byte(page), nil, nil)
	if got.Code != http.StatusCreated {
		t.Fatalf("import = %d %s", got.Code, got.Body.String())
	}
	in := decode[zipAnswer](t, got)
	if in.Node.Title != "Runbook" || in.Node.Kind != "page" || len(in.Warnings) != 3 {
		t.Fatalf("imported %+v", in)
	}
	text := s.pageText(in.Node.ID)
	if want := "## Steps\n\n1. Check this\n2. Call [help](https://example.com/help)\n\nA rack"; text != want {
		t.Errorf("the page:\n%s\nwant\n%s", text, want)
	}
	if doc := s.get("/api/doc/" + in.Node.ID).Body.String(); strings.Contains(doc, "alert") || strings.Contains(doc, "javascript") {
		t.Errorf("something that runs came in: %s", doc)
	}
	// Bob reads it, as the place says, and may not write in it.
	if w := s.send(http.MethodPost, "/api/pages/"+in.Node.ID+"/blocks", mdJSON("no"), merged2(sameSite, bob)); w.Code != http.StatusForbidden {
		t.Errorf("bob writes in the imported page = %d", w.Code)
	}
	if got := s.importHTML(team.ID, "named.htm", []byte("<p>x</p>"), map[string]string{"title": "Named"}, nil); got.Code != http.StatusCreated ||
		decode[zipAnswer](t, got).Node.Title != "Named" {
		t.Errorf("a title of the form = %d %s", got.Code, got.Body.String())
	}

	// A zip of HTML pages: a folder, the pictures attachments, the link between the pages a link to the page.
	png := "\x89PNG\r\n\x1a\nrack"
	z := zipOf(t, map[string]string{
		"Site/index.html":    `<h1>Index</h1><p><a href="sub/rack.html">the rack</a></p><p><img src="img/rack.png" alt="rack" onerror="alert(4)"></p>`,
		"Site/sub/rack.html": `<title>Rack</title><p>Back to <a href="../index.html">the index</a>.</p>`,
		"Site/img/rack.png":  png,
	})
	got = s.importZip(team.ID, z, nil, nil)
	if got.Code != http.StatusCreated {
		t.Fatalf("zip = %d %s", got.Code, got.Body.String())
	}
	zin := decode[zipAnswer](t, got)
	ids := map[string]string{}
	var walk func(n apiNode)
	walk = func(n apiNode) {
		ids[n.Title] = n.ID
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(zin.Node)
	if zin.Node.Title != "Site" || zin.Pictures != 1 || ids["Index"] == "" || ids["Rack"] == "" {
		t.Fatalf("zip imported %+v %v", zin, ids)
	}
	index := s.pageText(ids["Index"])
	for _, want := range []string{"[the rack](/o/" + ids["Rack"] + ")", "![rack](/api/pages/" + ids["Index"] + "/attachments/a1)"} {
		if !strings.Contains(index, want) {
			t.Errorf("the index lacks %q:\n%s", want, index)
		}
	}
	if back := s.pageText(ids["Rack"]); !strings.Contains(back, "[the index](/o/"+ids["Index"]+")") {
		t.Errorf("the rack: %s", back)
	}
	if c := s.getWith("/api/pages/"+ids["Index"]+"/attachments/a1", merged(bob)); c.Code != http.StatusOK || c.Body.String() != png {
		t.Errorf("the picture = %d %q", c.Code, c.Body.String())
	}

	// Who may not create there imports nothing; a place one cannot see is not there.
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	for name, c := range map[string]struct {
		into string
		who  map[string]string
		code int
	}{
		"a reader":        {team.ID, bob, http.StatusForbidden},
		"another's notes": {notes.ID, bob, http.StatusNotFound},
		"an agent":        {team.ID, map[string]string{"Remote-Auth": "apikey"}, http.StatusForbidden},
		"another site":    {team.ID, map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
	} {
		if got := s.importHTML(c.into, "a.html", []byte("<h1>Refused "+name+"</h1>"), nil, c.who); got.Code != c.code {
			t.Errorf("%s: %d %s", name, got.Code, got.Body.String())
		}
	}
	if got := s.send(http.MethodPost, "/api/objects/"+notes.ID+"/import-html", "", merged2(sameSite, merged2(bob, map[string]string{"Content-Type": "text/plain"}))); got.Code != http.StatusNotFound {
		t.Errorf("Bob sends nothing to Anna's notes = %d", got.Code)
	}
	if got := s.importHTML(team.ID, "a.txt", []byte("<h1>Refused text</h1>"), nil, nil); got.Code != http.StatusBadRequest {
		t.Errorf("no HTML file = %d %s", got.Code, got.Body.String())
	}

	// A password typed as text stops it, and the value is not named, until the person says it is none.
	pw := []byte("<h1>Router</h1><p>Router password: <b>Sommer2026x</b></p>")
	if got := s.importHTML(team.ID, "router.html", pw, nil, nil); got.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(got.Body.String(), "router.html") || strings.Contains(got.Body.String(), "Sommer2026x") {
		t.Errorf("a password typed as text = %d %s", got.Code, got.Body.String())
	}
	if got := s.importHTML(team.ID, "router.html", pw, map[string]string{"plain": "1"}, nil); got.Code != http.StatusCreated {
		t.Errorf("named plain = %d %s", got.Code, got.Body.String())
	}
	if state := s.get("/api/state").Body.String(); strings.Contains(state, "Refused") {
		t.Error("a refused import left something behind")
	}
}
