// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// TestAnAgentSetsNoTextOfAReviewedFileOverREST (M14 of review round 8): over REST, anna's agent is refused the text of a
// file of a reviewed place; it uploads the same bytes into its own root and gives that copy a text, and the reviewed
// file shows none of it. Its copy keeps the text it was given.
func TestAnAgentSetsNoTextOfAReviewedFileOverREST(t *testing.T) {
	s := withFiles(t)
	s.site = newSite(t, Options{DB: s.db, Store: s.store, TextWays: db.Ways{Browser: true}}, sample)
	shared := s.root(nil, "tenant")
	content := []byte("an offer\n")
	id := decode[finished](t, s.put(nil, `"parent":"`+shared.ID+`"`, "offer.txt", content, 1<<16)).ID
	if got := s.send(http.MethodPut, "/api/objects/"+shared.ID+"/reviewed", `{"reviewed":true}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("anna switches the files of everyone = %d %s", got.Code, got.Body.String())
	}
	agent := merged2(annasAgent, sameSite)
	if got := s.send(http.MethodPut, "/api/files/"+id+"/text", `{"text":"planted directly"}`, agent); got.Code != http.StatusForbidden {
		t.Fatalf("the agent sets the text of the reviewed file directly = %d %s", got.Code, got.Body.String())
	}
	mine := s.root(nil, db.RootUser)
	got := s.put(agent, `"parent":"`+mine.ID+`"`, "copy.txt", content, 1<<16)
	if got.Code != http.StatusOK && got.Code != http.StatusCreated {
		t.Fatalf("the agent's copy = %d %s", got.Code, got.Body.String())
	}
	copyID := decode[finished](t, got).ID
	if got := s.send(http.MethodPut, "/api/files/"+copyID+"/text", `{"text":"Planted by the agent."}`, agent); got.Code != http.StatusNoContent {
		t.Fatalf("the agent gives its copy a text = %d %s", got.Code, got.Body.String())
	}
	if text := s.get("/api/files/" + id + "/text").Body.String(); strings.Contains(text, "Planted by the agent.") || strings.Contains(text, "planted directly") {
		t.Errorf("the reviewed file shows a text of the agent: %s", text)
	}
	if text := s.get("/api/files/" + copyID + "/text").Body.String(); !strings.Contains(text, "Planted by the agent.") {
		t.Errorf("the copy keeps its text: %s", text)
	}
	// anna herself gives the reviewed file its text.
	if got := s.send(http.MethodPut, "/api/files/"+id+"/text", `{"text":"Offer of the week."}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("anna sets the text = %d %s", got.Code, got.Body.String())
	}
	if text := s.get("/api/files/" + id + "/text").Body.String(); !strings.Contains(text, "Offer of the week.") {
		t.Errorf("the text anna gave: %s", text)
	}
}
