// SPDX-License-Identifier: MIT

package web

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/module"
)

// listsOn is the policy of an instance with the module Lists on.
func listsOn(t *testing.T) module.Policy {
	t.Helper()
	policy, err := module.ParsePolicy("documents,files,lists")
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

// listCaller is a signed-in user of the gate with the ID and login; kind is how it signed in: "session" or, for an agent,
// "oauth".
func listCaller(userID, login, kind string) map[string]string {
	return map[string]string{"Remote-Auth": kind, "Remote-Kind": "user", "Remote-User": login, "Remote-Id": userID, "Remote-Name": login, "Remote-Groups": ""}
}

type listAnswer struct {
	ID       string       `json:"id"`
	Title    string       `json:"title"`
	Fields   []listFieldT `json:"fields"`
	Rows     []apiListRow `json:"rows"`
	Total    int          `json:"total"`
	CanWrite bool         `json:"canWrite"`
}

type listFieldT struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Choices []string `json:"choices"`
}

// TestListsThroughTheAPI: a list made as an object of the module, its fields, rows and history through their doors, the
// answers to what cannot be, and the log of who changed it (T-107).
func TestListsThroughTheAPI(t *testing.T) {
	s, _ := dbSite(t, Options{Modules: listsOn(t)})
	anna := newClientWith(t, s, gateHeaders)
	team := anna.sharedCollection(`{"title":"Team"}`)
	made := anna.post("/api/objects", `{"kind":"list","title":"Orders","parent":"`+team.ID+`"}`)
	if made.Code != http.StatusCreated {
		t.Fatalf("a list: %d %s", made.Code, made.Body.String())
	}
	list := "/api/lists/" + decode[apiNode](t, made).ID
	send := func(method, target, body string, want int) string {
		t.Helper()
		got := anna.do(method, target, "application/json", body)
		if got.Code != want {
			t.Errorf("%s %s %s: %d %s, want %d", method, target, body, got.Code, got.Body.String(), want)
		}
		return got.Body.String()
	}
	read := func(target string) listAnswer {
		t.Helper()
		var out listAnswer
		if err := json.Unmarshal([]byte(send(http.MethodGet, target, "", http.StatusOK)), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	var field listFieldT
	if err := json.Unmarshal([]byte(send(http.MethodPost, list+"/fields", `{"name":"Item","type":"text"}`, http.StatusCreated)), &field); err != nil {
		t.Fatal(err)
	}
	send(http.MethodPost, list+"/fields", `{"name":"item","type":"text"}`, http.StatusBadRequest)
	send(http.MethodPost, list+"/fields", `{"name":"Sum","type":"formula"}`, http.StatusBadRequest)
	send(http.MethodPatch, list+"/fields/"+field.ID, `{"name":"Article"}`, http.StatusOK)
	var row apiListRow
	if err := json.Unmarshal([]byte(send(http.MethodPost, list+"/rows", `{"values":{"`+field.ID+`":"Cable"}}`, http.StatusCreated)), &row); err != nil {
		t.Fatal(err)
	}
	send(http.MethodPost, list+"/rows", `{"values":{"`+field.ID+`":7}}`, http.StatusBadRequest)
	send(http.MethodPatch, list+"/rows/"+row.ID, `{"version":1,"values":{"`+field.ID+`":"Plug"}}`, http.StatusOK)
	send(http.MethodPatch, list+"/rows/"+row.ID, `{"version":1,"values":{"`+field.ID+`":"Fuse"}}`, http.StatusConflict)
	got := read(list)
	if got.Title != "Orders" || got.Total != 1 || len(got.Rows) != 1 || got.Rows[0].Values[field.ID] != "Plug" || got.Rows[0].Version != 2 ||
		len(got.Fields) != 1 || got.Fields[0].Name != "Article" || !got.CanWrite {
		t.Errorf("the list: %+v", got)
	}
	if page := read(list + "?offset=1&limit=1"); page.Total != 1 || len(page.Rows) != 0 {
		t.Errorf("a page past the end: %+v", page)
	}
	if found := read(list + "?sort=" + field.ID + "&desc=1&filter=" + field.ID + ":plu"); found.Total != 1 || len(found.Rows) != 1 {
		t.Errorf("filtered and sorted: %+v", found)
	}
	if none := read(list + "?filter=" + field.ID + ":cable"); none.Total != 0 {
		t.Errorf("a filter that fits nothing: %+v", none)
	}
	send(http.MethodGet, list+"?filter=nocolon", "", http.StatusBadRequest)
	send(http.MethodGet, list+"?sort=nothing", "", http.StatusBadRequest)
	history := send(http.MethodGet, list+"/rows/"+row.ID+"/history", "", http.StatusOK)
	if !strings.Contains(history, "Cable") || !strings.Contains(history, "Plug") {
		t.Errorf("the history: %s", history)
	}
	// A change of a list is logged under the list, once an hour per account: bob's first.
	bob := newClientWith(t, s, listCaller("1002", "bob", "session"))
	if got := bob.do(http.MethodPatch, list+"/rows/"+row.ID, "application/json", `{"version":2,"values":{"`+field.ID+`":"Plug"}}`); got.Code != http.StatusOK {
		t.Errorf("bob changes a row: %d %s", got.Code, got.Body.String())
	}
	if log := anna.get("/api/log").Body.String(); !strings.Contains(log, "PATCH lists/") {
		t.Errorf("a change of a list is logged: %s", log)
	}
	// An agent reads the list and is told that it changes nothing.
	agent := newClientWith(t, s, listCaller("1007", "anna", "oauth"))
	var seen listAnswer
	if answer := agent.get(list); answer.Code != http.StatusOK || json.Unmarshal(answer.Body.Bytes(), &seen) != nil || seen.CanWrite || seen.Total != 1 {
		t.Errorf("an agent reads: %d %s", answer.Code, answer.Body.String())
	}
	send(http.MethodDelete, list+"/rows/"+row.ID, "", http.StatusNoContent)
	send(http.MethodDelete, list+"/fields/"+field.ID, "", http.StatusNoContent)
	send(http.MethodGet, list+"/rows/"+row.ID+"/history", "", http.StatusNotFound)
	if empty := read(list); empty.Total != 0 || len(empty.Fields) != 0 {
		t.Errorf("after deleting: %+v", empty)
	}
}

// TestEveryDoorOfListsChecksTheRights: each route of the module has a case for who has no rights, only reads, is an
// agent, holds only a share link, comes from another site, or finds the module off; a route without a case fails
// (T-107, ADR-36).
func TestEveryDoorOfListsChecksTheRights(t *testing.T) {
	s, database := dbSite(t, Options{Modules: listsOn(t)})
	anna := newClientWith(t, s, gateHeaders)
	bobHeaders, carlHeaders := listCaller("1002", "bob", "session"), listCaller("1003", "carl", "session")
	bob, carl := newClientWith(t, s, bobHeaders), newClientWith(t, s, carlHeaders)
	bob.get("/api/state")
	carl.get("/api/state")
	made := decode[apiNode](t, anna.post("/api/collections", `{"title":"Team"}`))
	if got := anna.do(http.MethodPut, "/api/objects/"+made.ID+"/grants", "application/json", `{"kind":"person","who":"1002","role":"read"}`); got.Code != http.StatusNoContent {
		t.Fatalf("bob reads: %d %s", got.Code, got.Body.String())
	}
	listID := decode[apiNode](t, anna.post("/api/objects", `{"kind":"list","title":"Orders","parent":"`+made.ID+`"}`)).ID
	list := "/api/lists/" + listID
	field := decode[listFieldT](t, anna.post(list+"/fields", `{"name":"Item","type":"text"}`))
	row := decode[apiListRow](t, anna.post(list+"/rows", `{"values":{"`+field.ID+`":"Secretrow"}}`))

	type door struct {
		body  string
		reads bool
	}
	cases := map[string]door{
		"GET /api/lists/{id}":                    {reads: true},
		"GET /api/lists/{id}/rows/{row}/history": {reads: true},
		"POST /api/lists/{id}/fields":            {body: `{"name":"New","type":"text"}`},
		"PATCH /api/lists/{id}/fields/{field}":   {body: `{"name":"Other"}`},
		"DELETE /api/lists/{id}/fields/{field}":  {},
		"POST /api/lists/{id}/rows":              {body: `{"values":{}}`},
		"PATCH /api/lists/{id}/rows/{row}":       {body: `{"version":1,"values":{"` + field.ID + `":"x"}}`},
		"DELETE /api/lists/{id}/rows/{row}":      {},
	}
	var patterns []string
	for _, d := range (&handler{}).listDoors() {
		patterns = append(patterns, d.pattern)
	}
	if len(patterns) != len(cases) {
		t.Errorf("%d doors, %d cases", len(patterns), len(cases))
	}
	fill := strings.NewReplacer("{id}", listID, "{field}", field.ID, "{row}", row.ID)

	// A link to comment on the list, and the visitor who only holds it.
	link := anna.post("/api/objects/"+listID+"/links", `{"mode":"comment"}`)
	if link.Code != http.StatusCreated {
		t.Fatalf("a link: %d %s", link.Code, link.Body.String())
	}
	path := pathOf(t, decode[apiLink](t, link).URL)
	if page := s.anonymous(http.MethodGet, path, nil, nil); page.Code != http.StatusOK || strings.Contains(page.Body.String(), "Secretrow") {
		t.Errorf("the page of the link shows no row: %d %s", page.Code, page.Body.String())
	}
	if got := anna.post("/api/objects/"+listID+"/links", `{"mode":"read"}`); got.Code == http.StatusCreated {
		t.Errorf("a list is not shared to read without an account: %d", got.Code)
	}
	// dora takes the role of the link: she reads and comments, and changes nothing.
	dora := newClientWith(t, s, listCaller("1004", "dora", "session"))
	dora.get("/api/state")
	dora.get("/link/" + strings.TrimPrefix(path, "/s/"))

	for _, pattern := range patterns {
		c, known := cases[pattern]
		if !known {
			t.Errorf("the door %q has no case of its rights", pattern)
			continue
		}
		method, target, _ := strings.Cut(pattern, " ")
		target = fill.Replace(target)
		check := func(who string, client *client, want ...int) {
			t.Helper()
			got := client.do(method, target, "application/json", c.body)
			if !slices.Contains(want, got.Code) {
				t.Errorf("%s, %s: %d %s, want %v", who, pattern, got.Code, got.Body.String(), want)
			}
			if got.Code >= 300 && strings.Contains(got.Body.String(), "Secretrow") {
				t.Errorf("%s, %s: the refusal shows a row: %s", who, pattern, got.Body.String())
			}
		}
		check("a stranger", carl, http.StatusNotFound)
		check("an agent of a stranger", newClientWith(t, s, listCaller("1003", "carl", "oauth")), http.StatusNotFound)
		visitor := s.anonymous(method, target, []byte(c.body), nil)
		if visitor.Code < 400 || strings.Contains(visitor.Body.String(), "Secretrow") {
			t.Errorf("a visitor of the link, %s: %d %s", pattern, visitor.Code, visitor.Body.String())
		}
		if c.reads {
			check("a reader", bob, http.StatusOK)
			check("one who took the link", dora, http.StatusOK)
			check("an agent of the owner", newClientWith(t, s, listCaller("1007", "anna", "oauth")), http.StatusOK)
			continue
		}
		check("a reader", bob, http.StatusForbidden)
		check("one who took the link", dora, http.StatusForbidden)
		check("an agent of the owner", newClientWith(t, s, listCaller("1007", "anna", "oauth")), http.StatusForbidden)
		check("an app password of the owner", newClientWith(t, s, listCaller("1007", "anna", "apikey")), http.StatusForbidden)
		foreign := newClientWith(t, s, gateHeaders)
		foreign.crossSite = true
		check("another site", foreign, http.StatusForbidden)
	}

	// A list is made as any object of a module: only where the person may create.
	make := `{"kind":"list","title":"Another","parent":"` + made.ID + `"}`
	for who, c := range map[string]struct {
		client *client
		want   int
	}{
		"a stranger":            {carl, http.StatusNotFound},
		"a reader":              {bob, http.StatusForbidden},
		"one who took the link": {dora, http.StatusNotFound},
	} {
		if got := c.client.post("/api/objects", make); got.Code != c.want {
			t.Errorf("%s makes a list: %d %s, want %d", who, got.Code, got.Body.String(), c.want)
		}
	}
	if got := s.anonymous(http.MethodPost, "/api/objects", []byte(make), nil); got.Code < 400 {
		t.Errorf("a visitor makes a list: %d", got.Code)
	}
	// The zip of the web leaves the list out and names it.
	zipped := anna.get("/api/objects/" + made.ID + "/export")
	archive, err := zip.NewReader(bytes.NewReader(zipped.Body.Bytes()), int64(zipped.Body.Len()))
	if zipped.Code != http.StatusOK || err != nil {
		t.Fatalf("the zip of the web: %d %v", zipped.Code, err)
	}
	var named bool
	for _, f := range archive.File {
		content, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(content)
		if err != nil || strings.Contains(string(text), "Secretrow") || strings.HasSuffix(f.Name, ".underdoc-list.json") {
			t.Errorf("the zip carries the list: %s %v", f.Name, err)
		}
		named = named || f.Name == LeftOutNote && strings.Contains(string(text), "Orders")
	}
	if !named {
		t.Errorf("the zip does not name the list it leaves out")
	}

	// Nothing of all that changed anything.
	var after listAnswer
	if err := json.Unmarshal(anna.get(list).Body.Bytes(), &after); err != nil || after.Total != 1 || after.Rows[0].Version != 1 ||
		len(after.Fields) != 1 || after.Fields[0].Name != "Item" {
		t.Errorf("the list after it all: %+v %v", after, err)
	}

	// With the module off, its doors are not there, for the owner too.
	off := newSite(t, Options{DB: database, Vault: testVault(t)}, sample)
	owner := newClientWith(t, off, gateHeaders)
	if got := owner.post("/api/objects", make); got.Code != http.StatusBadRequest {
		t.Errorf("module off, a list is made: %d %s", got.Code, got.Body.String())
	}
	for _, pattern := range patterns {
		method, target, _ := strings.Cut(pattern, " ")
		if got := owner.do(method, fill.Replace(target), "application/json", cases[pattern].body); got.Code != http.StatusNotFound {
			t.Errorf("module off, %s: %d %s", pattern, got.Code, got.Body.String())
		}
	}
}
