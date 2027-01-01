// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// TestRecentsThroughTheAPI (T-220): the person views, reads, switches off and clears; another account sees nothing, a
// key of the person is refused at every door, and a change from elsewhere too.
func TestRecentsThroughTheAPI(t *testing.T) {
	s := withFiles(t)
	// Without a word of the operator a person switches the list on first (T-225).
	if state := decode[apiState](t, s.get("/api/state")); state.Recents != "optin" {
		t.Errorf("the state says %q", state.Recents)
	}
	s.db.SetRecents(db.RecentsOn)
	made := s.send(http.MethodPost, "/api/collections", `{"title":"Desk"}`, sameSite)
	if made.Code != http.StatusCreated {
		t.Fatalf("collection = %d %s", made.Code, made.Body)
	}
	desk := decode[apiNode](t, made).ID
	view := `{"id":"` + desk + `"}`
	list := func(headers map[string]string) apiRecents {
		return decode[apiRecents](t, s.getWith("/api/recent", merged(headers)))
	}
	if got := s.send(http.MethodPost, "/api/recent", view, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("view = %d %s", got.Code, got.Body)
	}
	if got := list(nil); got.Off || len(got.Entries) != 1 || got.Entries[0] != (apiFavorite{ID: desk, Title: "Desk", Kind: "collection", Area: "docs"}) {
		t.Fatalf("anna's list: %+v", got)
	}
	if got := list(bob); len(got.Entries) != 0 {
		t.Errorf("bob sees %+v", got)
	}
	if got := s.send(http.MethodPost, "/api/recent", view, merged2(bob, sameSite)); got.Code != http.StatusNotFound {
		t.Errorf("bob views anna's private collection = %d", got.Code)
	}
	key := signedInAs("apikey", nil)
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
		body := map[string]string{http.MethodPost: view, http.MethodPut: `{"off":true}`}[method]
		if got := s.program(method, "/api/recent", body, key); got.Code != http.StatusForbidden {
			t.Errorf("a key: %s = %d %s", method, got.Code, got.Body)
		}
	}
	foreign := map[string]string{"Origin": "https://evil.example.org"}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		if got := s.send(method, "/api/recent", view, foreign); got.Code != http.StatusForbidden {
			t.Errorf("%s from elsewhere = %d", method, got.Code)
		}
	}
	if got := list(nil); got.Off || len(got.Entries) != 1 {
		t.Fatalf("after the refusals: %+v", got)
	}
	if got := s.send(http.MethodDelete, "/api/recent", "", sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("clear = %d", got.Code)
	}
	if got := list(nil); len(got.Entries) != 0 {
		t.Errorf("cleared: %+v", got)
	}
	s.send(http.MethodPost, "/api/recent", view, sameSite)
	if got := s.send(http.MethodPut, "/api/recent", `{"off":true}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("off = %d %s", got.Code, got.Body)
	}
	if got := s.send(http.MethodPost, "/api/recent", view, sameSite); got.Code != http.StatusNoContent {
		t.Errorf("a view while off = %d", got.Code)
	}
	if got := list(nil); !got.Off || len(got.Entries) != 0 {
		t.Errorf("off: %+v", got)
	}
	s.send(http.MethodPut, "/api/recent", `{"off":false}`, sameSite)
	if got := list(nil); got.Off || len(got.Entries) != 0 {
		t.Errorf("on again starts empty: %+v", got)
	}
	// The instance keeps none: nothing is written, and switching on is refused.
	s.db.SetRecents(db.RecentsOff)
	if got := s.send(http.MethodPost, "/api/recent", view, sameSite); got.Code != http.StatusNoContent {
		t.Errorf("a view where none is kept = %d", got.Code)
	}
	if got := s.send(http.MethodPut, "/api/recent", `{"off":false}`, sameSite); got.Code != http.StatusForbidden {
		t.Errorf("switching on where none is kept = %d %s", got.Code, got.Body)
	}
	if got := list(nil); !got.Off || len(got.Entries) != 0 {
		t.Errorf("none kept: %+v", got)
	}
}
