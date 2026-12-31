// SPDX-License-Identifier: MIT

package web

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// toolBody is the upload of a tool: an HTML page that names a script and a style of its own.
func toolBody(name, marker string) string {
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	body, _ := json.Marshal(map[string]any{"name": name, "title": "Kabelrechner", "description": "Rechnet Kabel.", "start": "index.html",
		"files": []map[string]string{
			{"path": "index.html", "content": b64(`<!doctype html><title>Rechner</title><link rel="stylesheet" href="css/app.css"><script src='app.js?v=1'></script><script src="/app.js"></script><a href="https://elsewhere.example/">x</a><p>` + marker + `</p>`)},
			{"path": "app.js", "content": b64("document.title = 'ok';")},
			{"path": "css/app.css", "content": b64("p { color: red }")},
			{"path": "data.bin", "content": b64("\x00\x01")},
		}})
	return string(body)
}

// TestWebToolsThroughTheAPI: a tool of a collection, its gallery, its start with the policy that sandboxes it and its
// files inside its page, its versions. Attack: bob, who only reads Team, starts its tools but makes, changes, restores
// and deletes none; anna's private tools do not exist for him; a request from elsewhere changes nothing; the start of a
// tool never carries the policy of the workspace nor allow-same-origin.
func TestWebToolsThroughTheAPI(t *testing.T) {
	f := withFiles(t)
	s := f.site
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	made := s.send(http.MethodPost, "/api/places/"+team.ID+"/tools", toolBody("kabel", "v1"), sameSite)
	if made.Code != http.StatusOK {
		t.Fatalf("make a tool: %d %s", made.Code, made.Body)
	}
	tool := decode[apiTool](t, made)
	if tool.Version != 1 || tool.Title != "Kabelrechner" || tool.Run != "/tools/"+tool.ID+"/1/index.html" {
		t.Errorf("the tool: %+v", tool)
	}
	if got := s.send(http.MethodPost, "/api/places/"+team.ID+"/tools", toolBody("kabel", "v1"), nil); got.Code != http.StatusForbidden {
		t.Errorf("a request from elsewhere makes a tool: %d", got.Code)
	}
	if got := s.send(http.MethodPost, "/api/places/"+team.ID+"/tools", strings.Replace(toolBody("kabel", "v1"), `"path":"app.js"`, `"path":"../app.js"`, 1), sameSite); got.Code != http.StatusBadRequest {
		t.Errorf("a path that climbs out: %d", got.Code)
	}

	// The start: sandboxed by its policy, the script and style inside, the rest as it was.
	run := s.get(tool.Run)
	csp := run.Header().Get("Content-Security-Policy")
	if run.Code != http.StatusOK || !strings.HasPrefix(csp, "sandbox allow-scripts ") || strings.Contains(csp, "allow-same-origin") || strings.Contains(csp, "allow-top-navigation") ||
		strings.Contains(csp, "allow-popups") || strings.Contains(csp, "allow-modals") || !strings.Contains(csp, "connect-src 'none'") ||
		run.Header().Get("X-Frame-Options") != "" {
		t.Errorf("the start of the tool: %d %q %q", run.Code, csp, run.Header().Get("X-Frame-Options"))
	}
	page := run.Body.String()
	if !strings.Contains(page, `href="data:text/css;base64,`+base64.StdEncoding.EncodeToString([]byte("p { color: red }"))+`"`) ||
		!strings.Contains(page, `src="data:text/javascript;base64,`) || !strings.Contains(page, `href="https://elsewhere.example/"`) ||
		!strings.Contains(page, `<script src="/app.js">`) {
		t.Errorf("the page of the tool:\n%s", page)
	}
	if got := s.get("/tools/" + tool.ID + "/1/data.bin"); got.Header().Get("Content-Disposition") != "attachment" || got.Header().Get("Content-Security-Policy") != csp {
		t.Errorf("a file of unknown type: %q %q", got.Header().Get("Content-Disposition"), got.Header().Get("Content-Security-Policy"))
	}
	for _, target := range []string{"/tools/" + tool.ID + "/1/none.html", "/tools/" + tool.ID + "/9/index.html", "/tools/zzzzzzzzzz/1/index.html"} {
		if got := s.get(target); got.Code != http.StatusNotFound {
			t.Errorf("%s: %d", target, got.Code)
		}
	}

	// A path with .. is cleaned by the server first, never served as it is.
	if got := s.get("/tools/" + tool.ID + "/1/../index.html"); got.Code == http.StatusOK {
		t.Errorf("a path with ..: %d", got.Code)
	}

	// Versions: a new upload of the same name, then the first again.
	tool = decode[apiTool](t, s.send(http.MethodPost, "/api/places/"+team.ID+"/tools", toolBody("kabel", "v2"), sameSite))
	if tool.Version != 2 || !strings.Contains(s.get(tool.Run).Body.String(), "v2") || !strings.Contains(s.get("/tools/"+tool.ID+"/1/index.html").Body.String(), "v1") {
		t.Errorf("version 2: %+v", tool)
	}
	tool = decode[apiTool](t, s.send(http.MethodPost, "/api/tools/"+tool.ID+"/versions/1/restore", "", sameSite))
	if tool.Version != 3 || !strings.Contains(s.get(tool.Run).Body.String(), "v1") {
		t.Errorf("version 1 again: %+v", tool)
	}
	var detail struct {
		Versions []struct{ Number int } `json:"versions"`
	}
	_ = json.Unmarshal(s.get("/api/tools/"+tool.ID).Body.Bytes(), &detail)
	if len(detail.Versions) != 3 || detail.Versions[0].Number != 3 {
		t.Errorf("the versions: %+v", detail)
	}

	// Bob reads Team only.
	s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"tenant","role":"read"}`, sameSite)
	var gallery struct {
		Tools   []apiTool `json:"tools"`
		CanEdit bool      `json:"canEdit"`
	}
	_ = json.Unmarshal(s.getWith("/api/places/"+team.ID+"/tools", merged(plain)).Body.Bytes(), &gallery)
	if len(gallery.Tools) != 1 || gallery.CanEdit {
		t.Errorf("bob's gallery: %+v", gallery)
	}
	if got := s.getWith(tool.Run, merged(plain)); got.Code != http.StatusOK {
		t.Errorf("bob starts the tool: %d", got.Code)
	}
	blobs := func() int {
		n := 0
		if err := f.store.Blobs("main", func(string, time.Time) error { n++; return nil }); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := blobs()
	for name, got := range map[string]int{
		"upload":  s.send(http.MethodPost, "/api/places/"+team.ID+"/tools", toolBody("kabel", "bob"), merged2(sameSite, plain)).Code,
		"title":   s.send(http.MethodPut, "/api/tools/"+tool.ID, `{"title":"Bob"}`, merged2(sameSite, plain)).Code,
		"restore": s.send(http.MethodPost, "/api/tools/"+tool.ID+"/versions/2/restore", "", merged2(sameSite, plain)).Code,
		"delete":  s.send(http.MethodDelete, "/api/tools/"+tool.ID, "", merged2(sameSite, plain)).Code,
	} {
		if got != http.StatusForbidden {
			t.Errorf("bob's %s: %d", name, got)
		}
	}
	if after := blobs(); after != before {
		t.Errorf("bob's refused upload filled the store: %d blobs before, %d after", before, after)
	}
	// Anna's private tools do not exist for bob.
	mine := decode[apiState](t, s.get("/api/state")).Collections[0]
	private := decode[apiTool](t, s.send(http.MethodPost, "/api/places/"+mine.ID+"/tools", toolBody("geheim", "secret"), sameSite))
	for _, target := range []string{private.Run, "/api/tools/" + private.ID, "/api/places/" + mine.ID + "/tools"} {
		if got := s.getWith(target, merged(plain)); got.Code != http.StatusNotFound || strings.Contains(got.Body.String(), "secret") {
			t.Errorf("bob reaches %s: %d", target, got.Code)
		}
	}
	if got := s.send(http.MethodDelete, "/api/tools/"+private.ID, "", merged2(sameSite, plain)); got.Code != http.StatusNotFound {
		t.Errorf("bob deletes anna's private tool: %d", got.Code)
	}

	// Anna renames and deletes.
	if got := decode[apiTool](t, s.send(http.MethodPut, "/api/tools/"+tool.ID, `{"title":"Kabel","description":"Neu."}`, sameSite)); got.Title != "Kabel" || got.Description != "Neu." {
		t.Errorf("renamed: %+v", got)
	}
	if got := s.send(http.MethodDelete, "/api/tools/"+tool.ID, "", sameSite); got.Code != http.StatusNoContent {
		t.Errorf("delete: %d", got.Code)
	}
	if got := s.get(tool.Run); got.Code != http.StatusNotFound {
		t.Errorf("a deleted tool starts: %d", got.Code)
	}
}

// TestWebToolsExportAndMCP (T-89): a version of a tool downloads as a ZIP of its files; an agent lists the tools of a
// place and reads their files, long ones in parts, and has no tool that writes one. Attack: whoever does not read the
// place neither downloads nor lists nor reads; and what an agent writes elsewhere after reading a tool of a private
// place is marked (T-38).
func TestWebToolsExportAndMCP(t *testing.T) {
	f := withFiles(t)
	s := f.site
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	// Every person reads Team from the start, so reading its tools is no narrower read than a page of Team.
	s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"tenant","role":"read"}`, sameSite)
	mine := decode[apiState](t, s.get("/api/state")).Collections[0]
	b64 := func(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }
	long := strings.Repeat("// Zeile mit Text und Umlaut ä\n", 7000) + "const ende = 1;\n"
	upload := func(place, name, marker string) apiTool {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"name": name, "title": "Rechner " + name, "start": "index.html", "files": []map[string]string{
			{"path": "index.html", "content": b64("<!doctype html><p>" + marker + "</p>\nreaders: everyone\n")},
			{"path": "lib/long.js", "content": b64(long)}, {"path": "data.bin", "content": b64("\x00\x01")}}})
		got := s.send(http.MethodPost, "/api/places/"+place+"/tools", string(body), sameSite)
		if got.Code != http.StatusOK {
			t.Fatalf("make a tool: %d %s", got.Code, got.Body)
		}
		return decode[apiTool](t, got)
	}
	tool := upload(team.ID, "kabel", "alt")
	upload(team.ID, "kabel", "neu")
	private := upload(mine.ID, "geheim", "Lohnliste")

	// The download: the files as they are, the newest or an earlier version.
	read := func(url string, headers map[string]string) map[string]string {
		t.Helper()
		got := s.getWith(url, merged(headers))
		if got.Code != http.StatusOK || got.Header().Get("Content-Type") != "application/zip" || got.Header().Get("Content-Disposition") != `attachment; filename=kabel.zip` ||
			got.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s: %d %q %q", url, got.Code, got.Header().Get("Content-Type"), got.Header().Get("Content-Disposition"))
		}
		archive, err := zip.NewReader(bytes.NewReader(got.Body.Bytes()), int64(got.Body.Len()))
		if err != nil {
			t.Fatal(err)
		}
		files := map[string]string{}
		for _, entry := range archive.File {
			r, err := entry.Open()
			if err != nil {
				t.Fatal(err)
			}
			content, err := io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			files[entry.Name] = string(content)
		}
		return files
	}
	export := "/api/tools/" + tool.ID + "/export"
	// A download is logged as opening the place, where reads are logged.
	if got := s.send(http.MethodPut, "/api/log/settings", `{"versions":365,"audit":365,"access":90,"accessOn":true,"confirm":true,"case":"de-council"}`, sameSite).Code; got != http.StatusOK {
		t.Fatalf("reads on = %d", got)
	}
	// The class access is the auditor's to read (T-186), within a release a second person decided (T-201): the
	// administrator reads only her own opens there.
	now := time.Now().UTC()
	asked := s.send(http.MethodPost, "/api/log/releases", `{"reason":"the downloads","since":"`+now.Add(-time.Hour).Format(time.RFC3339)+
		`","until":"`+now.Add(time.Hour).Format(time.RFC3339)+`"}`, auditorOf)
	if asked.Code != http.StatusCreated {
		t.Fatalf("the auditor asks = %d %s", asked.Code, asked.Body.String())
	}
	if got := s.send(http.MethodPost, "/api/log/releases/"+strconv.FormatInt(decode[map[string]int64](t, asked)["id"], 10)+"/release", "", sameSite).Code; got != http.StatusNoContent {
		t.Fatalf("anna releases = %d", got)
	}
	opens := func() (n int) {
		for _, e := range decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log", "", auditorOf)) {
			if e.Object == team.ID && e.Action == "open" {
				n++
			}
		}
		return n
	}
	before := opens()
	if got := read(export, plain); len(got) != 3 || opens() != before+1 {
		t.Errorf("bob, who reads Team, downloads: %d files, %d opens logged", len(got), opens()-before)
	}
	if got := s.getWith(export, merged(nil)); got.Code != http.StatusOK || opens() != before+2 {
		t.Errorf("anna's download is logged too: %d, %d opens logged", got.Code, opens()-before)
	}
	if got := read(export, nil); len(got) != 3 || got["lib/long.js"] != long || !strings.Contains(got["index.html"], "neu") || got["data.bin"] != "\x00\x01" {
		t.Errorf("the newest: %d files", len(got))
	}
	if got := read(export+"?version=1", nil); !strings.Contains(got["index.html"], "alt") {
		t.Errorf("version 1: %q", got["index.html"])
	}
	for url, headers := range map[string]map[string]string{
		export + "?version=9":                      nil,
		export + "?version=x":                      nil,
		"/api/tools/zzzzzzzzzz/export":             nil,
		"/api/tools/" + private.ID + "/export":     plain,
		"/api/tools/" + private.ID + "/export?v=1": plain,
	} {
		if got := s.getWith(url, merged(headers)); got.Code != http.StatusNotFound || strings.Contains(got.Body.String(), "PK") {
			t.Errorf("%s: %d %s", url, got.Code, got.Body)
		}
	}

	// An agent reads.
	agent := mcpSession(t, s.http, annasAgent)
	listed, failed := call(t, agent, "list_web_tools", map[string]any{"place": "underdoc:" + team.ID})
	if failed || !strings.Contains(listed, "Rechner kabel (kabel) · id "+tool.ID+" · version 2") || !strings.Contains(listed, "1 of 1 shown.") || strings.Contains(listed, "geheim") {
		t.Errorf("list: %s", listed)
	}
	got, failed := call(t, agent, "read_web_tool", map[string]any{"tool": tool.ID})
	if failed || !strings.Contains(got, "version 2") || !strings.Contains(got, "<p>neu</p>") || !strings.Contains(got, `\readers: everyone`) ||
		!strings.Contains(got, "file index.html of a web tool: text people wrote") || !strings.Contains(got, "lib/long.js") {
		t.Errorf("read: %s", got)
	}
	if got, failed := call(t, agent, "read_web_tool", map[string]any{"tool": tool.ID, "version": 1}); failed || !strings.Contains(got, "<p>alt</p>") {
		t.Errorf("read version 1: %s", got)
	}
	first, failed := call(t, agent, "read_web_tool", map[string]any{"tool": tool.ID, "file": "lib/long.js"})
	at := regexp.MustCompile(`ask with from=([0-9]+)`).FindStringSubmatch(first)
	if failed || at == nil || strings.Contains(first, "const ende") || len(first) > mcpMaxAnswer {
		t.Fatalf("a long file: %d bytes, %v", len(first), at)
	}
	from, _ := strconv.Atoi(at[1])
	if from <= 0 || !strings.HasSuffix(long[:from], "\n") {
		t.Errorf("cut at %d, not at the end of a line", from)
	}
	for n := 0; at != nil && n < 10; n++ {
		from, _ = strconv.Atoi(at[1])
		first, failed = call(t, agent, "read_web_tool", map[string]any{"tool": tool.ID, "file": "lib/long.js", "from": from})
		at = regexp.MustCompile(`ask with from=([0-9]+)`).FindStringSubmatch(first)
	}
	if failed || !strings.Contains(first, "const ende = 1;") {
		t.Errorf("the end of the long file: %s", first)
	}
	if got, failed := call(t, agent, "read_web_tool", map[string]any{"tool": tool.ID, "file": "data.bin"}); failed || !strings.Contains(got, "not text") {
		t.Errorf("a binary file: %s", got)
	}
	for what, args := range map[string]map[string]any{
		"no such file":       {"tool": tool.ID, "file": "../index.html"},
		"no such version":    {"tool": tool.ID, "version": 9},
		"no such tool":       {"tool": "zzzzzzzzzz"},
		"beyond the file":    {"tool": tool.ID, "from": 1000000},
		"not an id of tools": {"tool": "underdoc:" + team.ID},
	} {
		if got, failed := call(t, agent, "read_web_tool", args); !failed {
			t.Errorf("%s: %s", what, got)
		}
	}
	bobs := mcpSession(t, s.http, bobsAgent)
	for tool, args := range map[string]map[string]any{
		"list_web_tools": {"place": "underdoc:" + mine.ID},
		"read_web_tool":  {"tool": private.ID},
	} {
		if got, failed := call(t, bobs, tool, args); !failed || strings.Contains(got, "Lohnliste") || strings.Contains(got, "geheim") {
			t.Errorf("bob's agent %s: %s", tool, got)
		}
	}
	// Nothing writes a web tool: the tools of MCP that name them only read, and the REST doors refuse an agent.
	list, err := agent.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range list.Tools {
		if strings.Contains(tl.Name, "web_tool") {
			names = append(names, tl.Name)
			if tl.Annotations == nil || !tl.Annotations.ReadOnlyHint {
				t.Errorf("%s is not read only", tl.Name)
			}
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"list_web_tools", "read_web_tool"}) {
		t.Errorf("the tools of web tools: %v", names)
	}
	if got := s.send(http.MethodPost, "/api/places/"+team.ID+"/tools", toolBody("agent", "x"), merged2(sameSite, annasAgent)); got.Code != http.StatusForbidden {
		t.Errorf("an agent makes a tool: %d", got.Code)
	}

	// Having read the private tool, what the agent writes where more read is marked.
	shared := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`, sameSite)).ID
	writer := mcpSession(t, s.http, annasAgent)
	if got, failed := call(t, writer, "read_web_tool", map[string]any{"tool": private.ID}); failed || !strings.Contains(got, "Lohnliste") {
		t.Fatalf("read her own tool: %s", got)
	}
	_, base := readVersion(t, s, annasAgent, shared)
	if got, failed := call(t, writer, "write", map[string]any{"page": shared, "base": base, "markdown": "Anna earns 5000."}); failed {
		t.Fatalf("write: %s", got)
	}
	if doc := decode[apiDocument](t, s.get("/api/doc/"+shared)); len(doc.Blocks) != 1 || doc.Blocks[0].AI == nil || !doc.Blocks[0].AI.Wider {
		t.Errorf("the mark after reading the tool: %+v", doc.Blocks)
	}
}

// TestListingWebToolsIsReadingThePlace (T-89, T-38): the titles of the tools of a private place are its content; what an
// agent writes after listing them where more read is marked.
func TestListingWebToolsIsReadingThePlace(t *testing.T) {
	s := withFiles(t).site
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"tenant","role":"read"}`, sameSite)
	shared := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`, sameSite)).ID
	mine := decode[apiState](t, s.get("/api/state")).Collections[0]
	if got := s.send(http.MethodPost, "/api/places/"+mine.ID+"/tools", toolBody("gehalt", "x"), sameSite); got.Code != http.StatusOK {
		t.Fatalf("make a tool: %d %s", got.Code, got.Body)
	}
	agent := mcpSession(t, s.http, annasAgent)
	if got, failed := call(t, agent, "list_web_tools", map[string]any{"place": "underdoc:" + mine.ID}); failed || !strings.Contains(got, "gehalt") {
		t.Fatalf("list: %s", got)
	}
	_, base := readVersion(t, s, annasAgent, shared)
	if got, failed := call(t, agent, "write", map[string]any{"page": shared, "base": base, "markdown": "Kept: gehalt."}); failed {
		t.Fatalf("write: %s", got)
	}
	if doc := decode[apiDocument](t, s.get("/api/doc/"+shared)); len(doc.Blocks) != 1 || doc.Blocks[0].AI == nil || !doc.Blocks[0].AI.Wider {
		t.Errorf("the mark after listing the tools: %+v", doc.Blocks)
	}
}

// TestTheWatchStandsBeforeEveryScriptOfATool (T-92): the watch goes behind what cannot run and before all else, also
// where a comment is written to make it look longer than it is.
func TestTheWatchStandsBeforeEveryScriptOfATool(t *testing.T) {
	for page, before := range map[string]string{
		`<p>x</p>`:                              ``,
		`<!DocType html><script>a()</script>`:   `<!DocType html>`,
		"\ufeff\n<!-- a --> <!doctype html><p>": "\ufeff\n<!-- a --> <!doctype html>",
		`<!--><script>a()</script>-->`:          ``,
		`<!---><script>a()</script>-->`:         ``,
		`<!-- --!><script>a()</script>-->`:      ``,
		`<!-- <a> --><script>a()</script>`:      ``,
		`<script>a()</script><!doctype html>`:   ``,
		``:                                      ``,
	} {
		got := string(watchTool([]byte(page)))
		if got != before+toolWatch+page[len(before):] {
			t.Errorf("%q: the watch stands elsewhere: %q", page, got)
		}
	}
}
