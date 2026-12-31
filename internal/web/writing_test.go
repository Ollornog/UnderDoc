// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"testing"
)

// Who writes here (T-187): the rights dialog sets the mode of a place, the head of a page shows it, and the one check
// holds it at every door of the API.

// TestWhoWritesHere: who manages a place sets its mode in the browser, never an agent, a key or an app password; the
// answers name the mode and where it holds from; in people only an agent's key changes nothing, in agents only a person
// reviews and does not edit; No agents under agents only leaves people to write; an unknown mode is refused.
func TestWhoWritesHere(t *testing.T) {
	s := withDatabase(t)
	s.getWith("/api/state", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite).ID
	folder := decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"Guides","parent":"`+team+`"}`, sameSite)).ID
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Restore","parent":"`+folder+`","kind":"how-to"}`, sameSite)).ID
	blocks := addBlocks(t, s, page, "This guide brings files back.")
	set := func(id, mode string, headers map[string]string) int {
		t.Helper()
		got := s.send(http.MethodPut, "/api/objects/"+id+"/writing", `{"mode":"`+mode+`"}`, headers)
		return got.Code
	}
	if code := set(folder, "people", sameSite); code != http.StatusNoContent {
		t.Fatalf("anna sets people only = %d", code)
	}
	for name, headers := range map[string]map[string]string{
		"anna's agent":      merged2(annasAgent, sameSite),
		"anna's key":        {"Remote-Auth": "apikey", "Sec-Fetch-Site": "same-origin"},
		"an app password":   {"Remote-Auth": "app-password", "Sec-Fetch-Site": "same-origin"},
		"from another site": {"Sec-Fetch-Site": "cross-site"},
	} {
		if code := set(folder, "together", headers); code != http.StatusForbidden {
			t.Errorf("%s sets the mode = %d", name, code)
		}
	}
	if code := set(folder, "robots", sameSite); code != http.StatusBadRequest {
		t.Errorf("an unknown mode = %d", code)
	}
	head := decode[apiReview](t, s.get("/api/objects/"+page+"/reviewed"))
	if head.Writing == nil || head.Writing.Mode != "people" || head.Writing.From != folder || head.Writing.FromTitle != "Guides" {
		t.Errorf("the head of the page names the mode and where it holds from: %+v", head.Writing)
	}
	rights := decode[apiRights](t, s.get("/api/objects/"+folder+"/rights"))
	if rights.Writing == nil || rights.Writing.Here != "people" || !rights.Writing.MaySet {
		t.Errorf("the rights dialog offers the mode: %+v", rights.Writing)
	}
	key := map[string]string{"Remote-Auth": "apikey", "Sec-Fetch-Site": "same-origin"}
	if got := s.send(http.MethodPut, "/api/pages/"+page+"/blocks/"+blocks[0], `{"md":"An agent rewrites it."}`, key); got.Code != http.StatusForbidden {
		t.Errorf("a key changes a page of people only = %d %s", got.Code, got.Body.String())
	}
	// Agents only: the person reviews, and edits nothing.
	if code := set(folder, "agents", sameSite); code != http.StatusNoContent {
		t.Fatalf("anna sets agents only = %d", code)
	}
	doc := decode[apiDocument](t, s.get("/api/doc/"+page))
	if doc.CanEdit || !doc.CanReview {
		t.Errorf("in agents only anna reviews and does not edit: canEdit %v canReview %v", doc.CanEdit, doc.CanReview)
	}
	if got := s.send(http.MethodPut, "/api/pages/"+page+"/blocks/"+blocks[0], `{"md":"Anna rewrites it."}`, sameSite); got.Code != http.StatusForbidden {
		t.Errorf("anna changes a page of agents only = %d %s", got.Code, got.Body.String())
	}
	if got := s.send(http.MethodPut, "/api/pages/"+page+"/blocks/"+blocks[0], `{"md":"A key rewrites it."}`, key); got.Code != http.StatusOK {
		t.Errorf("a key changes a page of agents only = %d %s", got.Code, got.Body.String())
	}
	// No agents on the page below agents only: people write it, agents do not read it.
	if code := set(page, "none", sameSite); code != http.StatusNoContent {
		t.Fatalf("no agents on the page = %d", code)
	}
	r := decode[apiRights](t, s.get("/api/objects/"+page+"/rights"))
	denied := false
	for _, g := range r.Own {
		if g.Kind == "agents" && g.Actions["read"] == "deny" {
			denied = true
		}
	}
	if !denied || r.Writing == nil || r.Writing.Here != "people" {
		t.Errorf("no agents below agents only leaves people to write: denied %v %+v", denied, r.Writing)
	}
	if got := s.send(http.MethodPut, "/api/pages/"+page+"/blocks/"+blocks[0], `{"md":"Anna writes again."}`, sameSite); got.Code != http.StatusOK {
		t.Errorf("anna writes the page of no agents = %d %s", got.Code, got.Body.String())
	}
	// Back to as above: the deny goes, and the page takes agents only from its folder again.
	if code := set(page, "", sameSite); code != http.StatusNoContent {
		t.Fatalf("as above = %d", code)
	}
	r = decode[apiRights](t, s.get("/api/objects/"+page+"/rights"))
	for _, g := range r.Own {
		if g.Kind == "agents" && g.Actions["read"] == "deny" {
			t.Error("as above lets agents in again")
		}
	}
	if r.Writing == nil || r.Writing.Here != "" || r.Writing.Mode != "agents" {
		t.Errorf("the page takes the mode from above: %+v", r.Writing)
	}
}
