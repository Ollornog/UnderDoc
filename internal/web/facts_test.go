// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// TestTheFactsOfACollectionAreNoOpening: the details panel reads a collection or folder without an entry in the log of
// access, gets no content, sees only what the reader may see, and no page can be read that way (B-55).
func TestTheFactsOfACollectionAreNoOpening(t *testing.T) {
	s := withDatabase(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	if got := s.send(http.MethodPut, "/api/log/settings", `{"versions":365,"audit":365,"access":90,"accessOn":true,"confirm":true,"case":"de-council"}`, sameSite).Code; got != http.StatusOK {
		t.Fatalf("reads on = %d", got)
	}
	team := decode[apiNode](t, s.send(http.MethodPost, "/api/collections", `{"title":"Quiet"}`, sameSite))
	folder := decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"Drawer","parent":"`+team.ID+`"}`, sameSite))
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`, sameSite))
	opens := func(object string) int {
		n := 0
		for _, e := range decode[[]apiEntry](t, s.get("/api/log")) {
			if e.Action == "open" && e.Object == object {
				n++
			}
		}
		return n
	}

	for _, object := range []apiNode{team, folder} {
		got := s.get("/api/objects/" + object.ID + "/facts")
		if got.Code != http.StatusOK {
			t.Fatalf("facts of %s = %d %s", object.Title, got.Code, got.Body.String())
		}
		facts := decode[apiFacts](t, got)
		if facts.Created == "" || facts.Changed == "" || !slices.ContainsFunc(facts.SeenBy, func(who string) bool { return strings.Contains(who, "(owner)") }) {
			t.Errorf("the facts of %s: %+v", object.Title, facts)
		}
		for _, content := range []string{object.Title, "Plan", `"blocks"`, `"html"`} {
			if strings.Contains(got.Body.String(), content) {
				t.Errorf("the facts of %s carry %q: %s", object.Title, content, got.Body.String())
			}
		}
		if n := opens(object.ID); n != 0 {
			t.Errorf("looking at the details of %s logged %d openings", object.Title, n)
		}
		// Someone it is not shared with learns nothing, not even that it is there.
		if code := s.send(http.MethodGet, "/api/objects/"+object.ID+"/facts", "", plain).Code; code != http.StatusNotFound {
			t.Errorf("another reader asks for the facts of %s: %d", object.Title, code)
		}
	}
	// A page has no facts here, so reading about one stays where it is logged.
	if code := s.get("/api/objects/" + page.ID + "/facts").Code; code != http.StatusNotFound {
		t.Errorf("the facts of a page = %d", code)
	}
	s.get("/api/doc/" + page.ID)
	if n := opens(page.ID); n != 1 {
		t.Errorf("opening a page logged %d openings", n)
	}
}
