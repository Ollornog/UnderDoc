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
	CanCheck bool         `json:"canCheck"`
	Marked   int          `json:"marked"`
}

type listFieldT struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Type    string       `json:"type"`
	Choices []string     `json:"choices"`
	AI      *apiListMark `json:"ai"`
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
	// An agent reads the list, may change it and may check nothing (T-129).
	agent := newClientWith(t, s, listCaller("1007", "anna", "oauth"))
	var seen listAnswer
	if answer := agent.get(list); answer.Code != http.StatusOK || json.Unmarshal(answer.Body.Bytes(), &seen) != nil || !seen.CanWrite || seen.CanCheck || seen.Total != 1 {
		t.Errorf("an agent reads: %d %s", answer.Code, answer.Body.String())
	}
	if before := read(list); !before.CanCheck || before.Marked != 0 || before.Rows[0].AI != nil {
		t.Errorf("a person's list before an agent changed it: %+v", before)
	}
	// The agent changes the row; the person sees the hint with the values before and takes the change back.
	if got := agent.do(http.MethodPatch, list+"/rows/"+row.ID, "application/json", `{"version":2,"values":{"`+field.ID+`":"Fuse"}}`); got.Code != http.StatusOK {
		t.Fatalf("the agent changes a row: %d %s", got.Code, got.Body.String())
	}
	marked := read(list)
	mark := marked.Rows[0].AI
	if marked.Marked != 1 || mark == nil || mark.Version != 3 || mark.Added || mark.By != "Anna Berg" || mark.Before[field.ID] != "Plug" {
		t.Fatalf("the hint of the agent's change: %+v %+v", marked, mark)
	}
	if got := agent.do(http.MethodPost, list+"/rows/"+row.ID+"/takeback", "application/json", `{"version":3}`); got.Code != http.StatusForbidden {
		t.Errorf("the agent takes back: %d %s", got.Code, got.Body.String())
	}
	// The inbox names the list while its hint is open (T-169).
	listID := strings.TrimPrefix(list, "/api/lists/")
	if inbox := send(http.MethodGet, "/api/inbox", "", http.StatusOK); !strings.Contains(inbox, `"page":"`+listID+`"`) {
		t.Errorf("the inbox with a changed list: %s", inbox)
	}
	send(http.MethodPost, list+"/rows/"+row.ID+"/takeback", `{"version":2}`, http.StatusConflict)
	send(http.MethodPost, list+"/rows/"+row.ID+"/takeback", `{"version":3}`, http.StatusNoContent)
	if back := read(list); back.Marked != 0 || back.Rows[0].AI != nil || back.Rows[0].Values[field.ID] != "Plug" {
		t.Errorf("after taking back: %+v", back)
	}
	if history := send(http.MethodGet, list+"/rows/"+row.ID+"/history", "", http.StatusOK); !strings.Contains(history, `"agent":true`) {
		t.Errorf("the history names the version of the agent: %s", history)
	}
	// A field the agent added is marked, and checked by the person.
	if got := agent.post(list+"/fields", `{"name":"Count","type":"number"}`); got.Code != http.StatusCreated {
		t.Fatalf("the agent adds a field: %d %s", got.Code, got.Body.String())
	}
	added := read(list).Fields[1]
	if added.AI == nil || !added.AI.Added || added.AI.Version != 1 {
		t.Errorf("the field the agent added: %+v", added)
	}
	send(http.MethodPost, list+"/fields/"+added.ID+"/check", `{"version":1}`, http.StatusNoContent)
	if checked := read(list).Fields[1]; checked.AI != nil {
		t.Errorf("a checked field: %+v", checked)
	}
	// The agent deletes it into the trash (T-185).
	if got := agent.do(http.MethodDelete, list+"/fields/"+added.ID, "", ""); got.Code != http.StatusNoContent {
		t.Errorf("the agent deletes a field: %d %s", got.Code, got.Body.String())
	}
	send(http.MethodDelete, list+"/rows/"+row.ID, "", http.StatusNoContent)
	send(http.MethodDelete, list+"/fields/"+field.ID, "", http.StatusNoContent)
	send(http.MethodGet, list+"/rows/"+row.ID+"/history", "", http.StatusNotFound)
	if empty := read(list); empty.Total != 0 || len(empty.Fields) != 0 {
		t.Errorf("after deleting: %+v", empty)
	}
}

// TestTheTrashOfAListThroughTheAPI: what the list deletes shows in its trash, comes back through its doors, and goes for
// good only up to the reading the emptying names (T-184).
func TestTheTrashOfAListThroughTheAPI(t *testing.T) {
	s, _ := dbSite(t, Options{Modules: listsOn(t)})
	anna := newClientWith(t, s, gateHeaders)
	team := anna.sharedCollection(`{"title":"Team"}`)
	list := "/api/lists/" + decode[apiNode](t, anna.post("/api/objects", `{"kind":"list","title":"Orders","parent":"`+team.ID+`"}`)).ID
	field := decode[listFieldT](t, anna.post(list+"/fields", `{"name":"Item","type":"text"}`))
	row := decode[apiListRow](t, anna.post(list+"/rows", `{"values":{"`+field.ID+`":"Cable"}}`))
	send := func(method, target, body string, want int) string {
		t.Helper()
		got := anna.do(method, target, "application/json", body)
		if got.Code != want {
			t.Errorf("%s %s %s: %d %s, want %d", method, target, body, got.Code, got.Body.String(), want)
		}
		return got.Body.String()
	}
	type trash struct {
		Rows     []apiTrashedRow   `json:"rows"`
		RowCount int               `json:"rowCount"`
		Fields   []apiTrashedField `json:"fields"`
		Days     int               `json:"days"`
		CanEmpty bool              `json:"canEmpty"`
		Now      string            `json:"now"`
	}
	read := func() (out trash) {
		t.Helper()
		if err := json.Unmarshal([]byte(send(http.MethodGet, list+"/trash", "", http.StatusOK)), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	send(http.MethodDelete, list+"/rows/"+row.ID, "", http.StatusNoContent)
	send(http.MethodDelete, list+"/fields/"+field.ID, "", http.StatusNoContent)
	got := read()
	if got.RowCount != 1 || len(got.Rows) != 1 || got.Rows[0].ID != row.ID || got.Rows[0].DeletedBy != "Anna Berg" ||
		len(got.Fields) != 1 || got.Fields[0].Name != "Item" || got.Days != 30 || !got.CanEmpty || got.Now == "" {
		t.Fatalf("the trash: %+v", got)
	}
	if live := send(http.MethodGet, list, "", http.StatusOK); !strings.Contains(live, `"trash":2`) || strings.Contains(live, "Cable") {
		t.Errorf("the list counts its trash and shows none of it: %s", live)
	}
	send(http.MethodPost, list+"/trash/fields/"+field.ID+"/restore", "", http.StatusNoContent)
	send(http.MethodPost, list+"/trash/rows/"+row.ID+"/restore", "", http.StatusNoContent)
	send(http.MethodPost, list+"/trash/rows/"+row.ID+"/restore", "", http.StatusNotFound)
	if live := send(http.MethodGet, list, "", http.StatusOK); !strings.Contains(live, "Cable") || !strings.Contains(live, `"trash":0`) {
		t.Errorf("after restoring: %s", live)
	}
	send(http.MethodDelete, list+"/rows/"+row.ID, "", http.StatusNoContent)
	send(http.MethodPost, list+"/trash/empty", `{}`, http.StatusBadRequest)
	// What was deleted after the reading the emptying names stays.
	send(http.MethodPost, list+"/trash/empty", `{"before":"`+got.Now+`"}`, http.StatusNoContent)
	after := read()
	if after.RowCount != 1 {
		t.Errorf("deleted after the reading, and gone: %+v", after)
	}
	send(http.MethodPost, list+"/trash/empty", `{"before":"`+after.Now+`"}`, http.StatusNoContent)
	if empty := read(); empty.RowCount != 0 {
		t.Errorf("after emptying: %+v", empty)
	}

	// An agent deletes (T-185): the trash and the list say so, a person checks it in the browser, an agent does not.
	agent := newClientWith(t, s, listCaller("1007", "anna", "oauth"))
	byAgent := decode[apiListRow](t, anna.post(list+"/rows", `{"values":{"`+field.ID+`":"Plug"}}`))
	if got := agent.do(http.MethodDelete, list+"/rows/"+byAgent.ID, "application/json", ""); got.Code != http.StatusNoContent {
		t.Fatalf("an agent deletes a row: %d %s", got.Code, got.Body.String())
	}
	if marked := read(); len(marked.Rows) != 1 || !marked.Rows[0].ByAI {
		t.Errorf("the trash tells an agent deleted it: %+v", marked)
	}
	if live := send(http.MethodGet, list, "", http.StatusOK); !strings.Contains(live, `"trashByAI":1`) {
		t.Errorf("the list counts what agents deleted: %s", live)
	}
	if got := agent.do(http.MethodPost, list+"/trash/rows/"+byAgent.ID+"/check", "application/json", ""); got.Code != http.StatusForbidden {
		t.Errorf("an agent checks its deletion: %d %s", got.Code, got.Body.String())
	}
	send(http.MethodPost, list+"/trash/rows/"+byAgent.ID+"/check", "", http.StatusNoContent)
	send(http.MethodPost, list+"/trash/rows/"+byAgent.ID+"/check", "", http.StatusNotFound)
	if checked := read(); len(checked.Rows) != 1 || checked.Rows[0].ByAI {
		t.Errorf("checked, it stays in the trash with no hint: %+v", checked)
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
	// What the agents delete, so the doors after find the row and the field above.
	spareField := decode[listFieldT](t, anna.post(list+"/fields", `{"name":"Spare","type":"text"}`))
	spareRow := decode[apiListRow](t, anna.post(list+"/rows", `{"values":{"`+field.ID+`":"Spare"}}`))

	// agentWrites tells that an agent of whoever may write passes the door, with the hint of AI (T-129); since T-185 it
	// deletes into the trash and moves fields too (the second agent then finds the spare gone); a check, a taking back,
	// a restore and emptying it never makes.
	type door struct {
		body        string
		reads       bool
		agentWrites bool
		// spare is the row or the field the door names instead of the one above.
		spare string
		// get is a GET only a person who may change the list reads: a reader is refused, and there is no other site to ask.
		get bool
	}
	cases := map[string]door{
		"GET /api/lists/{id}":                          {reads: true},
		"GET /api/lists/{id}/rows/{row}/history":       {reads: true},
		"POST /api/lists/{id}/fields":                  {body: `{"name":"New","type":"text"}`, agentWrites: true},
		"PATCH /api/lists/{id}/fields/{field}":         {body: `{"name":"Other"}`, agentWrites: true},
		"DELETE /api/lists/{id}/fields/{field}":        {agentWrites: true, spare: spareField.ID},
		"POST /api/lists/{id}/fields/{field}/move":     {body: `{"after":""}`, agentWrites: true},
		"POST /api/lists/{id}/rows":                    {body: `{"values":{}}`, agentWrites: true},
		"PATCH /api/lists/{id}/rows/{row}":             {body: `{"version":1,"values":{"` + field.ID + `":"x"}}`, agentWrites: true},
		"DELETE /api/lists/{id}/rows/{row}":            {agentWrites: true, spare: spareRow.ID},
		"POST /api/lists/{id}/rows/{row}/check":        {body: `{"version":1}`},
		"POST /api/lists/{id}/rows/{row}/takeback":     {body: `{"version":1}`},
		"POST /api/lists/{id}/fields/{field}/check":    {body: `{"version":1}`},
		"POST /api/lists/{id}/fields/{field}/takeback": {body: `{"version":1}`},

		// The trash of the list (T-184): what is in it does not exist here, so only who may not is asked.
		"GET /api/lists/{id}/trash":                         {get: true},
		"POST /api/lists/{id}/trash/rows/{row}/restore":     {},
		"POST /api/lists/{id}/trash/fields/{field}/restore": {},
		"POST /api/lists/{id}/trash/rows/{row}/check":       {},
		"POST /api/lists/{id}/trash/fields/{field}/check":   {},
		"POST /api/lists/{id}/trash/empty":                  {body: `{"before":"2100-01-01T00:00:00Z"}`},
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
		if c.spare != "" {
			target = strings.NewReplacer("{field}", c.spare, "{row}", c.spare).Replace(target)
		}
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
		if c.agentWrites {
			// The second one finds the row changed by the first, or the name of the new field taken.
			check("an agent of the owner", newClientWith(t, s, listCaller("1007", "anna", "oauth")), http.StatusOK, http.StatusCreated, http.StatusNoContent)
			check("an app password of the owner", newClientWith(t, s, listCaller("1007", "anna", "apikey")), http.StatusOK, http.StatusCreated,
				http.StatusNoContent, http.StatusConflict, http.StatusBadRequest, http.StatusNotFound)
		} else {
			check("an agent of the owner", newClientWith(t, s, listCaller("1007", "anna", "oauth")), http.StatusForbidden)
			check("an app password of the owner", newClientWith(t, s, listCaller("1007", "anna", "apikey")), http.StatusForbidden)
		}
		if c.get {
			continue
		}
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

	// Only the agents of the owner changed anything, each change with its hint (T-129): a field renamed and one added, a
	// row changed and two added.
	var after listAnswer
	if err := json.Unmarshal(anna.get(list).Body.Bytes(), &after); err != nil || after.Total != 3 || after.Marked != 3 ||
		len(after.Fields) != 2 || after.Fields[0].AI == nil || after.Fields[1].AI == nil {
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
