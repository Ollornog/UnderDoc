// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"net/http"
	"testing"
)

// TestFavoritesThroughTheAPI (T-219): a person and a program with their key set and read the favorites of the account,
// the state of the workspace names them, another account sees none, and a change from elsewhere stays refused.
func TestFavoritesThroughTheAPI(t *testing.T) {
	s := withFiles(t)
	made := s.send(http.MethodPost, "/api/collections", `{"title":"Desk"}`, sameSite)
	if made.Code != http.StatusCreated {
		t.Fatalf("collection = %d %s", made.Code, made.Body)
	}
	desk := decode[apiNode](t, made).ID
	target := "/api/favorites/" + desk
	key := signedInAs("apikey", nil)

	if got := s.program(http.MethodPut, target, "", key); got.Code != http.StatusNoContent {
		t.Fatalf("the key marks = %d %s", got.Code, got.Body)
	}
	list := decode[[]apiFavorite](t, s.getWith("/api/favorites", merged(nil)))
	if len(list) != 1 || list[0] != (apiFavorite{ID: desk, Title: "Desk", Kind: "collection", Area: "docs"}) {
		t.Fatalf("the favorites of anna: %+v", list)
	}
	if state := decode[apiState](t, s.get("/api/state")); len(state.Favorites) != 1 || state.Favorites[0].ID != desk {
		t.Errorf("the state names: %+v", state.Favorites)
	}
	if got := s.getWith("/api/favorites", merged(bob)).Body.String(); got != "[]\n" {
		t.Errorf("bob sees %q", got)
	}
	if got := s.send(http.MethodPut, target, "", merged2(bob, sameSite)); got.Code != http.StatusNotFound {
		t.Errorf("bob marks anna's private collection = %d %s", got.Code, got.Body)
	}
	if got := s.send(http.MethodDelete, target, "", merged2(bob, sameSite)); got.Code != http.StatusNoContent {
		t.Errorf("bob takes off = %d", got.Code)
	}
	if list := decode[[]apiFavorite](t, s.getWith("/api/favorites", merged(nil))); len(list) != 1 {
		t.Errorf("bob's removal took anna's: %+v", list)
	}
	foreign := map[string]string{"Origin": "https://evil.example.org"}
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		if got := s.send(method, target, "", foreign); got.Code != http.StatusForbidden {
			t.Errorf("%s from elsewhere = %d", method, got.Code)
		}
	}
	// Kept to reading by its person, the key sets and removes no star, and still reads them (B-70).
	if got := s.send(http.MethodPut, "/api/me/agents", `{"actions":["read"]}`, sameSite); got.Code >= 300 {
		t.Fatalf("limit = %d %s", got.Code, got.Body)
	}
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		if got := s.program(method, target, "", key); got.Code != http.StatusForbidden {
			t.Errorf("a reading key: %s = %d %s", method, got.Code, got.Body)
		}
	}
	if got := s.program(http.MethodGet, "/api/favorites", "", key); got.Code != http.StatusOK || len(decode[[]apiFavorite](t, got)) != 1 {
		t.Errorf("a reading key reads = %d %s", got.Code, got.Body)
	}
	if got := s.send(http.MethodDelete, target, "", sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("take off = %d %s", got.Code, got.Body)
	}
	if got := s.getWith("/api/favorites", merged(nil)).Body.String(); got != fmt.Sprintln("[]") {
		t.Errorf("after taking off: %q", got)
	}
}
