// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strings"
	"testing"
)

// TestFileNotesAPI: the notes and the summary of a file over the API (T-59). A person's summary carries no AI mark, an
// agent's does, whatever the request says. A value that looks like a password is refused for everyone, named by where
// it stands: a person may answer that it is none, an agent has to name the values. Attack: another person, a request
// from another site, an agent that answers like a person.
func TestFileNotesAPI(t *testing.T) {
	s := withFiles(t)
	mine := s.root(nil, "user")
	id := decode[finished](t, s.put(nil, `"parent":"`+mine.ID+`"`, "offer.txt", []byte("an offer\n"), 1<<16)).ID
	url := "/api/files/" + id + "/notes"
	if got := decode[apiFileNotes](t, s.send(http.MethodGet, url, "", nil)); got.Notes != "" || got.Summary != "" || !got.CanEdit {
		t.Fatalf("a file without notes: %+v", got)
	}
	got := s.send(http.MethodPut, url, `{"summary":"An offer.","notes":"Ask Bob."}`, sameSite)
	if notes := decode[apiFileNotes](t, got); got.Code != http.StatusOK || notes.Summary != "An offer." || notes.Notes != "Ask Bob." || notes.SummaryAI || notes.By == "" {
		t.Fatalf("a person writes = %d %+v", got.Code, notes)
	}
	agent := merged2(annasAgent, sameSite)
	if notes := decode[apiFileNotes](t, s.send(http.MethodPut, url, `{"summary":"An offer, by AI.","summary_ai":false}`, agent)); !notes.SummaryAI || notes.Notes != "Ask Bob." {
		t.Errorf("an agent writes: %+v", notes)
	}
	// A password: refused, named by field and line, never by value.
	got = s.send(http.MethodPut, url, `{"notes":"Ask Bob.\nRouter password: hunter2x"}`, sameSite)
	if got.Code != http.StatusUnprocessableEntity || strings.Contains(got.Body.String(), "hunter2x") || !strings.Contains(got.Body.String(), "notes, line 2") {
		t.Errorf("a password of a person = %d %s", got.Code, got.Body.String())
	}
	if got := s.send(http.MethodPut, url, `{"notes":"Router password: hunter2x","plain_confirmed":true}`, agent); got.Code != http.StatusUnprocessableEntity {
		t.Errorf("an agent answers like a person = %d %s", got.Code, got.Body.String())
	}
	if got := s.send(http.MethodPut, url, `{"notes":"Router password: hunter2x","plain":["hunter2x"]}`, agent); got.Code != http.StatusOK {
		t.Errorf("an agent names the value = %d %s", got.Code, got.Body.String())
	}
	if got := s.send(http.MethodPut, url, `{"summary":"Wifi password: s3cretwifi","plain_confirmed":true}`, sameSite); got.Code != http.StatusOK {
		t.Errorf("a person answers that it is none = %d %s", got.Code, got.Body.String())
	}
	// Others: not there for bob, nothing from another site.
	for name, c := range map[string]struct {
		method, body string
		headers      map[string]string
		want         int
	}{
		"bob reads":         {http.MethodGet, "", plain, http.StatusNotFound},
		"bob writes":        {http.MethodPut, `{"notes":"Bob's."}`, plain, http.StatusNotFound},
		"bob's agent":       {http.MethodPut, `{"notes":"Bob's."}`, bobsAgent, http.StatusNotFound},
		"from another site": {http.MethodPut, `{"notes":"x"}`, map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		"too long":          {http.MethodPut, `{"notes":"` + strings.Repeat("x", 50001) + `"}`, sameSite, http.StatusBadRequest},
	} {
		if got := s.send(c.method, url, c.body, c.headers); got.Code != c.want {
			t.Errorf("%s = %d %s", name, got.Code, got.Body.String())
		}
	}
	if notes := decode[apiFileNotes](t, s.send(http.MethodGet, url, "", nil)); notes.Notes != "Router password: hunter2x" || notes.Summary != "Wifi password: s3cretwifi" {
		t.Errorf("after the refusals: %+v", notes)
	}
}

// TestMCPFileNotes: an agent reads the notes of a file and sets them; its summary carries the AI mark. A password is
// refused as in a page; bob's agent finds nothing.
func TestMCPFileNotes(t *testing.T) {
	s := withFiles(t)
	mine := s.root(nil, "user")
	id := decode[finished](t, s.put(nil, `"parent":"`+mine.ID+`"`, "offer.txt", []byte("an offer\n"), 1<<16)).ID
	session := mcpSession(t, s.http, annasAgent)
	if got, failed := call(t, session, "file_notes", map[string]any{"file": "underdoc:" + id}); failed || !strings.Contains(got, "Summary: none.") {
		t.Errorf("no notes yet: %s", got)
	}
	if got, failed := call(t, session, "set_file_notes", map[string]any{"file": "underdoc:" + id, "summary": "An offer for the roof."}); failed ||
		!strings.Contains(got, "marked as written by AI") {
		t.Errorf("set a summary: %s", got)
	}
	if got, failed := call(t, session, "file_notes", map[string]any{"file": id}); failed || !strings.Contains(got, "Summary (written by AI):\nAn offer for the roof.") {
		t.Errorf("the summary: %s", got)
	}
	if got, failed := call(t, session, "set_file_notes", map[string]any{"file": id, "notes": "PIN: 4711-2"}); !failed || !strings.Contains(got, "notes, line 1") ||
		strings.Contains(got, "4711") {
		t.Errorf("a password: %s", got)
	}
	if got, failed := call(t, session, "set_file_notes", map[string]any{"file": id, "notes": "PIN: 4711-2", "plain": "4711-2"}); failed {
		t.Errorf("named as none: %s", got)
	}
	if got, failed := call(t, session, "set_file_notes", map[string]any{"file": id}); !failed {
		t.Errorf("nothing to set: %s", got)
	}
	bobs := mcpSession(t, s.http, bobsAgent)
	if got, failed := call(t, bobs, "file_notes", map[string]any{"file": id}); !failed || got != errNotFound {
		t.Errorf("bob's agent reads: %s", got)
	}
	if got, failed := call(t, bobs, "set_file_notes", map[string]any{"file": id, "notes": "x"}); !failed || got != errNotFound {
		t.Errorf("bob's agent writes: %s", got)
	}
	if notes := decode[apiFileNotes](t, s.send(http.MethodGet, "/api/files/"+id+"/notes", "", nil)); notes.Notes != "PIN: 4711-2" || !notes.SummaryAI {
		t.Errorf("the notes in the browser: %+v", notes)
	}
}

// TestAgentNotesAfterNarrowReadsAreMarked: an agent that read something fewer may read than may read a file, and then
// writes the notes of that file, is marked there (T-88): in the API, for the agent too, until a person checks the notes
// in the browser. Writing after reading what the same readers read marks nothing.
func TestAgentNotesAfterNarrowReadsAreMarked(t *testing.T) {
	s := withFiles(t)
	s.getWith("/api/state", plain)
	all := s.root(nil, "tenant")
	shared := decode[finished](t, s.put(nil, `"parent":"`+all.ID+`"`, "offer.txt", []byte("an offer\n"), 1<<16)).ID
	notes := decode[apiState](t, s.get("/api/state")).Collections[0].ID
	private := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Pay","parent":"`+notes+`"}`, sameSite)).ID
	addBlocks(t, s.site, private, "Anna 5000.")
	url := "/api/files/" + shared + "/notes"
	agent := mcpSession(t, s.http, annasAgent)
	if got, failed := call(t, agent, "set_file_notes", map[string]any{"file": shared, "notes": "Before."}); failed {
		t.Fatalf("set: %s", got)
	}
	if got := decode[apiFileNotes](t, s.send(http.MethodGet, url, "", nil)); got.NotesWider || got.SummaryWider || got.State != "" {
		t.Fatalf("nothing read before: %+v", got)
	}
	if got, failed := call(t, agent, "read", map[string]any{"pages": []string{"underdoc:" + private}}); failed || !strings.Contains(got, "Anna 5000") {
		t.Fatalf("read her notes: %s", got)
	}
	if got, failed := call(t, agent, "set_file_notes", map[string]any{"file": shared, "summary": "Anna earns 5000."}); failed {
		t.Fatalf("set: %s", got)
	}
	got := decode[apiFileNotes](t, s.send(http.MethodGet, url, "", nil))
	if !got.SummaryWider || got.NotesWider || got.State == "" {
		t.Fatalf("after reading narrower content: %+v", got)
	}
	if text, _ := call(t, agent, "file_notes", map[string]any{"file": shared}); !strings.Contains(text, "Summary (written by AI, after reading what fewer may read)") {
		t.Errorf("the agent sees no mark:\n%s", text)
	}
	// The notes written then are marked as well, on their own field.
	if text, failed := call(t, agent, "set_file_notes", map[string]any{"file": shared, "notes": "Ask about the pay."}); failed {
		t.Fatalf("set: %s", text)
	}
	got = decode[apiFileNotes](t, s.send(http.MethodGet, url, "", nil))
	if !got.SummaryWider || !got.NotesWider {
		t.Fatalf("both marks: %+v", got)
	}
	if text, _ := call(t, agent, "file_notes", map[string]any{"file": shared}); !strings.Contains(text, "Notes (after reading what fewer may read):") {
		t.Errorf("the agent sees no mark of the notes:\n%s", text)
	}
	check := `{"state":"` + got.State + `"}`
	for name, c := range map[string]struct {
		headers map[string]string
		body    string
		want    int
	}{
		"an agent":          {merged2(annasAgent, sameSite), check, http.StatusForbidden},
		"from another site": {map[string]string{"Sec-Fetch-Site": "cross-site"}, check, http.StatusForbidden},
		"no state":          {sameSite, `{}`, http.StatusBadRequest},
		"an old state":      {sameSite, `{"state":"2000-01-01T00:00:00Z"}`, http.StatusConflict},
	} {
		if r := s.send(http.MethodPost, url+"/check", c.body, c.headers); r.Code != c.want {
			t.Errorf("%s = %d %s", name, r.Code, r.Body.String())
		}
	}
	if r := s.send(http.MethodPost, url+"/check", check, sameSite); r.Code != http.StatusNoContent {
		t.Fatalf("anna checks = %d %s", r.Code, r.Body.String())
	}
	if got := decode[apiFileNotes](t, s.send(http.MethodGet, url, "", nil)); got.SummaryWider || got.NotesWider || got.State != "" {
		t.Errorf("after the check: %+v", got)
	}
}
