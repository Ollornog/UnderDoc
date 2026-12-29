// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/module"
)

// TestFileTags: a file carries tags, set in its window through the API, and is found by them, by its readers only
// (T-101). Attack: another person, their agent, a reader who may not write, a request from another site, and the route
// of files used on what is no file.
func TestFileTags(t *testing.T) {
	s := withFiles(t)
	mine := s.root(nil, "user")
	id := decode[finished](t, s.put(nil, `"parent":"`+mine.ID+`"`, "offer.txt", []byte("an offer\n"), 1<<16)).ID
	url := "/api/files/" + id + "/tags"
	finds := func(headers map[string]string, query string) bool {
		t.Helper()
		r := s.getWith("/api/search?"+query, merged(headers))
		if r.Code != http.StatusOK {
			t.Fatalf("search %s = %d %s", query, r.Code, r.Body.String())
		}
		// Neither the hit nor its tag, as a count by tag would give it away, for one who may not read the file.
		return strings.Contains(r.Body.String(), id) || strings.Contains(r.Body.String(), "roofing")
	}
	got := s.send(http.MethodPut, url, `{"tags":["#Roofing","2027","roofing"]}`, sameSite)
	if got.Code != http.StatusOK || strings.TrimSpace(got.Body.String()) != `{"tags":["roofing","2027"]}` {
		t.Fatalf("the owner tags = %d %s", got.Code, got.Body.String())
	}
	if file := s.getWith("/api/files/"+id, merged(sameSite)).Body.String(); !strings.Contains(file, `"tags":["roofing","2027"]`) {
		t.Errorf("the window of the file has no tags: %s", file)
	}
	for _, query := range []string{"tag=roofing", "q=offer&tag=2027", "q=offer"} {
		if !finds(sameSite, query) {
			t.Errorf("the owner does not find it by %s", query)
		}
		if finds(plain, query) || finds(bobsAgent, query) || finds(carlOf, query) {
			t.Errorf("one who may not read it finds it by %s", query)
		}
	}
	if r := s.getWith("/api/search?tag=roofing&tag=absent", merged(sameSite)); strings.Contains(r.Body.String(), id) {
		t.Errorf("found by a tag it does not carry: %s", r.Body.String())
	}

	refused := func(why, target, body string, headers map[string]string, want int) {
		t.Helper()
		if got := s.send(http.MethodPut, target, body, headers); got.Code != want {
			t.Errorf("%s = %d %s", why, got.Code, got.Body.String())
		}
	}
	refused("bob", url, `{"tags":[]}`, plain, http.StatusNotFound)
	refused("bob's agent", url, `{"tags":[]}`, merged2(bobsAgent, sameSite), http.StatusNotFound)
	refused("carl of the editors", url, `{"tags":[]}`, carlOf, http.StatusNotFound)
	refused("another site", url, `{"tags":[]}`, map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden)
	refused("no tag", url, `{"tags":["two words"]}`, sameSite, http.StatusBadRequest)
	refused("a folder through the route of files", "/api/files/"+mine.ID+"/tags", `{"tags":["x"]}`, sameSite, http.StatusNotFound)

	// A file of the folder of the workspace, which bob reads and does not write: he finds it, and may not tag it.
	tenant := s.root(nil, db.RootTenant)
	shared := decode[finished](t, s.put(nil, `"parent":"`+tenant.ID+`"`, "plan.txt", []byte("a plan\n"), 1<<16)).ID
	sharedURL := "/api/files/" + shared + "/tags"
	s.send(http.MethodPut, sharedURL, `{"tags":["minutes"]}`, sameSite)
	if r := s.getWith("/api/search?tag=minutes", merged(plain)); !strings.Contains(r.Body.String(), shared) {
		t.Errorf("a reader does not find it by its tag: %s", r.Body.String())
	}
	refused("a reader", sharedURL, `{"tags":[]}`, plain, http.StatusForbidden)
	refused("a reader's agent", sharedURL, `{"tags":[]}`, merged2(bobsAgent, sameSite), http.StatusForbidden)
	if file := s.getWith("/api/files/"+shared, merged(sameSite)).Body.String(); !strings.Contains(file, `"tags":["minutes"]`) {
		t.Errorf("after the refusals: %s", file)
	}
}

// TestMCPFileTags: an agent sets the tags of a file and finds it by them; a file takes nothing else of a front matter,
// and bob's agent neither tags nor finds it.
func TestMCPFileTags(t *testing.T) {
	s := withFiles(t)
	mine := s.root(nil, "user")
	id := decode[finished](t, s.put(nil, `"parent":"`+mine.ID+`"`, "offer.txt", []byte("an offer\n"), 1<<16)).ID
	session := mcpSession(t, s.http, annasAgent)
	if got, failed := call(t, session, "set_front_matter", map[string]any{"page": "underdoc:" + id, "tags": []string{"roofing"}}); failed {
		t.Fatalf("tag a file: %s", got)
	}
	if got, failed := call(t, session, "list_files", map[string]any{"in": mine.ID}); failed || !strings.Contains(got, "tags: roofing") {
		t.Errorf("the list does not name the tags: %s", got)
	}
	if got, failed := call(t, session, "search", map[string]any{"tags": []string{"roofing"}}); failed || !strings.Contains(got, id) {
		t.Errorf("the agent does not find it by its tag: %s", got)
	}
	for field, value := range map[string]any{"title": "other.txt", "kind": "record", "description": "An offer.", "fields": map[string]any{"status": "open"}} {
		got, failed := call(t, session, "set_front_matter", map[string]any{"page": id, "tags": []string{"changed"}, field: value})
		if !failed || !strings.Contains(got, "tags only") {
			t.Errorf("%s of a file: %s", field, got)
		}
	}
	if file := s.getWith("/api/files/"+id, merged(sameSite)).Body.String(); !strings.Contains(file, `"tags":["roofing"]`) || !strings.Contains(file, `"n":"offer.txt"`) {
		t.Errorf("after the refusals: %s", file)
	}
	bobs := mcpSession(t, s.http, bobsAgent)
	if got, failed := call(t, bobs, "set_front_matter", map[string]any{"page": id, "tags": []string{}}); !failed || got != errNotFound {
		t.Errorf("bob's agent tags: %s", got)
	}
	if got, _ := call(t, bobs, "search", map[string]any{"tags": []string{"roofing"}}); strings.Contains(got, id) {
		t.Errorf("bob's agent finds it: %s", got)
	}
	// A folder is no file: its front matter stays closed to agents.
	if got, failed := call(t, session, "set_front_matter", map[string]any{"page": mine.ID, "tags": []string{"x"}}); !failed || got != errNotFound {
		t.Errorf("a folder: %s", got)
	}
}

// The tags of a file go by the module Files: they are set where Documents is off, and not where Files is.
func TestFileTagsGoWithTheModuleFiles(t *testing.T) {
	for modules, want := range map[string]int{"files": http.StatusOK, "documents": http.StatusNotFound} {
		s := withFiles(t)
		mine := s.root(nil, "user")
		id := decode[finished](t, s.put(nil, `"parent":"`+mine.ID+`"`, "offer.txt", []byte("an offer\n"), 1<<16)).ID
		policy, err := module.ParsePolicy(modules)
		if err != nil {
			t.Fatal(err)
		}
		limited := newSite(t, Options{DB: s.db, Store: s.store, Modules: policy}, sample)
		if got := limited.send(http.MethodPut, "/api/files/"+id+"/tags", `{"tags":["x"]}`, sameSite); got.Code != want {
			t.Errorf("%s: %d %s", modules, got.Code, got.Body.String())
		}
		if modules != "documents" {
			continue
		}
		// Nor does an agent tag a file through the front matter while the module is off.
		got, failed := call(t, mcpSession(t, limited.http, annasAgent), "set_front_matter", map[string]any{"page": id, "tags": []string{"x"}})
		if !failed || got != errNotFound {
			t.Errorf("an agent tags a file with Files off: %s", got)
		}
	}
}
