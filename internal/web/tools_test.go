// SPDX-License-Identifier: MIT

package web

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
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
