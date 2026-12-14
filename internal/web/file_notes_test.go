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
