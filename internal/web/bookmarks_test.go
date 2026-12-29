// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/module"
)

// bookmarksOn is the policy of an instance with the module Bookmarks on.
func bookmarksOn(t *testing.T) module.Policy {
	t.Helper()
	policy, err := module.ParsePolicy("documents,files,bookmarks")
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

const browserFile = `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<DL><p>
<DT><H3>Dev</H3>
<DL><p>
<DT><A HREF="https://go.example.com/" ADD_DATE="1600000000" TAGS="go">Go</A>
<DD>the language
<DT><A HREF="javascript:alert(1)">Script</A>
</DL><p>
<DT><A HREF="https://known.example.com/#top">Known again</A>
</DL><p>
`

func (c *client) importBookmarks(into, file, title string) *httptest.ResponseRecorder {
	c.t.Helper()
	body, contentType := multipartFile(c.t, "bookmarks.html", []byte(file), map[string]string{"title": title})
	return c.do(http.MethodPost, "/api/objects/"+into+"/import-bookmarks", contentType, body)
}

type bookmarkImport struct {
	Node      apiNode  `json:"node"`
	Folders   int      `json:"folders"`
	Bookmarks int      `json:"bookmarks"`
	Known     int      `json:"known"`
	Skipped   []string `json:"skipped"`
}

// TestBookmarksThroughTheAPI: a bookmark made as an object of the module gets its address, an import of a file of a
// browser leaves out scripts and what is known, and the export is a file browsers take back, and nothing that runs here
// (T-118, T-119).
func TestBookmarksThroughTheAPI(t *testing.T) {
	if db.KindBookmark != "bookmark" || !slices.ContainsFunc(bookmarksOn(t).Kinds(), func(k module.Kind) bool { return k.ID == db.KindBookmark }) {
		t.Fatal("the module Bookmarks registers the kind of the database")
	}
	s, _ := dbSite(t, Options{Modules: bookmarksOn(t)})
	anna := newClientWith(t, s, gateHeaders)
	team := anna.sharedCollection(`{"title":"Team"}`)
	made := anna.post("/api/objects", `{"kind":"bookmark","title":"Known","parent":"`+team.ID+`"}`)
	if made.Code != http.StatusCreated {
		t.Fatalf("a bookmark: %d %s", made.Code, made.Body.String())
	}
	id := decode[apiNode](t, made).ID
	if got := decode[apiBookmark](t, anna.get("/api/bookmarks/"+id)); got.URL != "" || got.Title != "Known" {
		t.Fatalf("a new bookmark has no address yet: %+v", got)
	}
	for _, bad := range []string{`{"url":"javascript:alert(1)"}`, `{"url":"https://user:pw@example.com/"}`, `{"url":"https://a.example.com/","note":"` + strings.Repeat("x", 4001) + `"}`} {
		if got := anna.do(http.MethodPut, "/api/bookmarks/"+id, "application/json", bad); got.Code != http.StatusBadRequest {
			t.Errorf("%.40s: %d %s", bad, got.Code, got.Body.String())
		}
	}
	if got := anna.do(http.MethodPut, "/api/bookmarks/"+id, "application/json", `{"url":"https://known.example.com/","note":"known"}`); got.Code != http.StatusOK {
		t.Fatalf("an address: %d %s", got.Code, got.Body.String())
	}
	if got := decode[apiBookmark](t, anna.get("/api/bookmarks/"+id)); got.URL != "https://known.example.com/" || got.Note != "known" {
		t.Fatalf("%+v", got)
	}

	answer := anna.importBookmarks(team.ID, browserFile, "From the browser")
	if answer.Code != http.StatusCreated {
		t.Fatalf("the import: %d %s", answer.Code, answer.Body.String())
	}
	done := decode[bookmarkImport](t, answer)
	if done.Folders != 1 || done.Bookmarks != 1 || done.Known != 1 || len(done.Skipped) != 1 || !strings.Contains(done.Skipped[0], "Script") {
		t.Fatalf("%+v", done)
	}
	if got := anna.importBookmarks(team.ID, "<html><body>no bookmarks</body></html>", "x"); got.Code != http.StatusUnprocessableEntity {
		t.Errorf("a file that holds no bookmarks: %d %s", got.Code, got.Body.String())
	}

	lonely := decode[apiNode](t, anna.post("/api/folders", `{"title":"Only an empty one","parent":"`+team.ID+`"}`))
	if got := anna.post("/api/objects", `{"kind":"bookmark","title":"No address yet","parent":"`+lonely.ID+`"}`); got.Code != http.StatusCreated {
		t.Fatalf("%d %s", got.Code, got.Body.String())
	}
	exported := anna.get("/api/objects/" + team.ID + "/bookmarks")
	body := exported.Body.String()
	if exported.Code != http.StatusOK || !strings.Contains(exported.Header().Get("Content-Disposition"), "attachment") ||
		!strings.Contains(exported.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("the export: %d %v", exported.Code, exported.Header())
	}
	for _, want := range []string{`<H3>From the browser</H3>`, `<H3>Dev</H3>`, `HREF="https://go.example.com/" ADD_DATE="1600000000" TAGS="go">Go</A>`, `<DD>the language`, `HREF="https://known.example.com/"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the export lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "javascript") || strings.Contains(body, "Only an empty one") || strings.Contains(body, "No address yet") {
		t.Errorf("the export carries a script:\n%s", body)
	}
}

// TestTheRightsOfBookmarks: each door of bookmarks is refused to a stranger, a visitor of a share link and, for what
// changes, a reader and one who took a link to read; the import also to every agent and app password, and from another
// site. With the module off, none answers.
func TestTheRightsOfBookmarks(t *testing.T) {
	s, _ := dbSite(t, Options{Modules: bookmarksOn(t)})
	anna := newClientWith(t, s, gateHeaders)
	anna.get("/api/state")
	bob, carl := newClientWith(t, s, listCaller("1002", "bob", "session")), newClientWith(t, s, listCaller("1003", "carl", "session"))
	bob.get("/api/state")
	carl.get("/api/state")
	team := decode[apiNode](t, anna.post("/api/collections", `{"title":"Team"}`))
	if got := anna.do(http.MethodPut, "/api/objects/"+team.ID+"/grants", "application/json", `{"kind":"person","who":"1002","role":"read"}`); got.Code != http.StatusNoContent {
		t.Fatalf("bob reads: %d %s", got.Code, got.Body.String())
	}
	id := decode[apiNode](t, anna.post("/api/objects", `{"kind":"bookmark","title":"Secret place","parent":"`+team.ID+`"}`)).ID
	if got := anna.do(http.MethodPut, "/api/bookmarks/"+id, "application/json", `{"url":"https://secret.example.com/"}`); got.Code != http.StatusOK {
		t.Fatal(got.Body.String())
	}
	link := anna.post("/api/objects/"+team.ID+"/links", `{"mode":"comment"}`)
	if link.Code != http.StatusCreated {
		t.Fatalf("a link: %d %s", link.Code, link.Body.String())
	}
	path := pathOf(t, decode[apiLink](t, link).URL)
	dora := newClientWith(t, s, listCaller("1004", "dora", "session"))
	dora.get("/api/state")
	dora.get("/link/" + strings.TrimPrefix(path, "/s/"))

	type door struct {
		target string
		body   string
		file   bool
		reads  bool
	}
	cases := map[string]door{
		"GET /api/bookmarks/{id}": {target: "/api/bookmarks/" + id, reads: true},
		"PUT /api/bookmarks/{id}": {target: "/api/bookmarks/" + id, body: `{"url":"https://evil.example.com/"}`},
		// The file is none: the place is checked before the file is read, so each refusal is one of the place.
		"POST /api/objects/{id}/import-bookmarks": {target: "/api/objects/" + team.ID + "/import-bookmarks", file: true},
		"GET /api/objects/{id}/bookmarks":         {target: "/api/objects/" + team.ID + "/bookmarks", reads: true},
	}
	var patterns []string
	for _, d := range (&handler{}).bookmarkDoors() {
		patterns = append(patterns, d.pattern)
	}
	if len(patterns) != len(cases) {
		t.Errorf("%d doors, %d cases", len(patterns), len(cases))
	}
	off, _ := dbSite(t, Options{Modules: listsOn(t)})
	offAnna := newClientWith(t, off, gateHeaders)
	for _, pattern := range patterns {
		c, known := cases[pattern]
		if !known {
			t.Errorf("the door %q has no case of its rights", pattern)
			continue
		}
		method, _, _ := strings.Cut(pattern, " ")
		send := func(client *client) *httptest.ResponseRecorder {
			if c.file {
				body, contentType := multipartFile(t, "bookmarks.html", []byte("<html>no bookmarks</html>"), map[string]string{"title": "Theirs"})
				return client.do(method, c.target, contentType, body)
			}
			return client.do(method, c.target, "application/json", c.body)
		}
		check := func(who string, client *client, want ...int) {
			t.Helper()
			got := send(client)
			if !slices.Contains(want, got.Code) {
				t.Errorf("%s, %s: %d %s, want %v", who, pattern, got.Code, got.Body.String(), want)
			}
			if got.Code >= 300 && strings.Contains(got.Body.String(), "secret.example.com") {
				t.Errorf("%s, %s: the refusal shows the address: %s", who, pattern, got.Body.String())
			}
		}
		check("a stranger", carl, http.StatusNotFound)
		if c.file {
			// An import refuses an agent before it looks at the place, which so tells nothing (as T-111 does).
			check("an agent of a stranger", newClientWith(t, s, listCaller("1003", "carl", "oauth")), http.StatusForbidden)
		} else {
			check("an agent of a stranger", newClientWith(t, s, listCaller("1003", "carl", "oauth")), http.StatusNotFound)
		}
		check("with the module off", offAnna, http.StatusNotFound)
		var visitor *httptest.ResponseRecorder
		if c.file {
			body, contentType := multipartFile(t, "bookmarks.html", []byte(browserFile), nil)
			visitor = s.anonymous(method, c.target, []byte(body), map[string]string{"Content-Type": contentType})
		} else {
			visitor = s.anonymous(method, c.target, []byte(c.body), nil)
		}
		if visitor.Code < 400 || strings.Contains(visitor.Body.String(), "secret.example.com") {
			t.Errorf("a visitor of the link, %s: %d %s", pattern, visitor.Code, visitor.Body.String())
		}
		if c.reads {
			check("a reader", bob, http.StatusOK)
			check("one who took the link", dora, http.StatusOK)
			continue
		}
		check("a reader", bob, http.StatusForbidden)
		check("one who took the link", dora, http.StatusForbidden)
		foreign := newClientWith(t, s, gateHeaders)
		foreign.crossSite = true
		check("another site", foreign, http.StatusForbidden)
		if c.file {
			check("an agent of the owner", newClientWith(t, s, listCaller("1007", "anna", "oauth")), http.StatusForbidden)
			check("an app password of the owner", newClientWith(t, s, listCaller("1007", "anna", "apikey")), http.StatusForbidden)
		}
	}
	// Nothing of the refused imports came in, nor did a change of the address.
	if got := decode[apiBookmark](t, anna.get("/api/bookmarks/"+id)); got.URL != "https://secret.example.com/" {
		t.Fatalf("%+v", got)
	}
	if exported := anna.get("/api/objects/" + team.ID + "/bookmarks").Body.String(); strings.Contains(exported, "Theirs") || strings.Contains(exported, "go.example.com") {
		t.Fatalf("a refused import made something:\n%s", exported)
	}
}

// TestBookmarksGoAndComeWithTheirModule: a file the export wrote comes back whole through the import, with its folders
// and links (T-119); with the module off, bookmarks are gone from the tree and their doors, and on again they are there
// as they were (T-118).
func TestBookmarksGoAndComeWithTheirModule(t *testing.T) {
	s, database := dbSite(t, Options{Modules: bookmarksOn(t)})
	anna := newClientWith(t, s, gateHeaders)
	team := anna.sharedCollection(`{"title":"Team"}`)
	if got := anna.importBookmarks(team.ID, browserFile, "Bar"); got.Code != http.StatusCreated {
		t.Fatalf("%d %s", got.Code, got.Body.String())
	}
	first := anna.get("/api/objects/" + team.ID + "/bookmarks").Body.String()
	other := anna.sharedCollection(`{"title":"Other"}`)
	again := decode[bookmarkImport](t, anna.importBookmarks(other.ID, first, "Back"))
	if again.Folders != 2 || again.Bookmarks != 0 || again.Known != 2 {
		t.Fatalf("all of it is known: %+v", again)
	}
	empty := anna.sharedCollection(`{"title":"Empty"}`)
	// In a place of its own, with nothing known: what was exported comes back.
	if got := anna.do(http.MethodDelete, "/api/objects/"+team.ID, "", ""); got.Code >= 300 {
		t.Fatalf("deleting the team: %d %s", got.Code, got.Body.String())
	}
	back := decode[bookmarkImport](t, anna.importBookmarks(empty.ID, first, "Team"))
	if back.Folders != 2 || back.Bookmarks != 2 {
		t.Fatalf("the round trip: %+v", back)
	}
	// The folder the import made is the team as it was exported, under the same name.
	if second := anna.get("/api/objects/" + back.Node.ID + "/bookmarks").Body.String(); second != first {
		t.Errorf("the round trip changed the file:\n%s\nwant\n%s", second, first)
	}

	off, err := module.ParsePolicy("documents,files,bookmarks:off")
	if err != nil {
		t.Fatal(err)
	}
	without := newClientWith(t, newSite(t, Options{DB: database, Modules: off}, nil), gateHeaders)
	var found func(nodes []apiNode) []string
	found = func(nodes []apiNode) []string {
		var out []string
		for _, n := range nodes {
			if n.Kind == db.KindBookmark {
				out = append(out, n.ID)
			}
			out = append(out, found(n.Kids)...)
		}
		return out
	}
	shown := found(stateOf(t, anna).Collections)
	if len(shown) != 2 {
		t.Fatalf("with the module on: %v", shown)
	}
	if hidden := found(stateOf(t, without).Collections); len(hidden) != 0 {
		t.Errorf("with the module off the tree shows %v", hidden)
	}
	if got := without.get("/api/bookmarks/" + shown[0]); got.Code != http.StatusNotFound {
		t.Errorf("with the module off: %d", got.Code)
	}
	if got := without.get("/api/objects/" + empty.ID + "/bookmarks"); got.Code != http.StatusNotFound {
		t.Errorf("the export with the module off: %d", got.Code)
	}
	if got := without.importBookmarks(empty.ID, browserFile, "Off"); got.Code != http.StatusNotFound {
		t.Errorf("an import with the module off: %d %s", got.Code, got.Body.String())
	}
	if got := decode[apiBookmark](t, anna.get("/api/bookmarks/"+shown[0])); got.URL == "" {
		t.Errorf("on again, the bookmark lost its address: %+v", got)
	}
}
