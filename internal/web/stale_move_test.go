// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// A reordering from a stale view (B-15): the browser saw Plan in P, someone moved it into Q, and the browser reorders it
// in P. With from (where it was seen) the API answers 409 and nothing moves, through MCP the agent reads why; without
// from, as API clients before B-15 send it, the request names only where it goes and it moves, as before.
func TestAReorderFromAStaleViewThroughTheAPIAndMCP(t *testing.T) {
	s, database := adminSite(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	p := decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"P","parent":"`+team.ID+`"}`, sameSite))
	q := decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"Q","parent":"`+team.ID+`"}`, sameSite))
	plan := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+p.ID+`"}`, sameSite))
	other := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Other","parent":"`+p.ID+`"}`, sameSite))
	move := func(body string) int {
		return s.send(http.MethodPost, "/api/objects/"+plan.ID+"/move", body, sameSite).Code
	}
	if got := move(`{"parent":"` + q.ID + `","from":"` + p.ID + `"}`); got != http.StatusOK {
		t.Fatalf("a move from where it lies = %d", got)
	}
	stale := s.send(http.MethodPost, "/api/objects/"+plan.ID+"/move", `{"parent":"`+p.ID+`","after":"`+other.ID+`","from":"`+p.ID+`"}`, sameSite)
	if stale.Code != http.StatusConflict {
		t.Errorf("a reordering from a stale view = %d", stale.Code)
	}
	// The browser tells it by its code (review of B-15 by the team server).
	if answer := decode[map[string]string](t, stale); answer["code"] != "moved_elsewhere" || answer["error"] == "" {
		t.Errorf("the answer to a reordering from a stale view: %v", answer)
	}
	anna, err := database.AccountByRemoteID(inMain(), gateHeaders["Remote-Id"])
	if err != nil {
		t.Fatal(err)
	}
	parentOf := func() string {
		o, err := database.Object(inMain(), plan.ID, anna.ID)
		if err != nil {
			t.Fatal(err)
		}
		return o.Parent
	}
	if got := parentOf(); got != q.ID {
		t.Fatalf("Plan lies %s after the stale reordering, not in Q", got)
	}
	// MCP: the agent names where it saw it.
	session := mcpSession(t, s.http, annasAgent)
	got, failed := call(t, session, "move", map[string]any{"object": plan.ID, "to": p.ID, "after": other.ID, "from": p.ID})
	if !failed || !strings.Contains(got, "moved it to another place meanwhile") {
		t.Errorf("an agent's move from a stale view: %s", got)
	}
	if got, failed := call(t, session, "move", map[string]any{"object": plan.ID, "to": p.ID, "from": "underdoc:" + q.ID + "#b1"}); !failed || !strings.Contains(got, "from:") {
		t.Errorf("from naming a block: %s", got)
	}
	if got := parentOf(); got != q.ID {
		t.Fatalf("Plan lies %s after the agent's stale move, not in Q", got)
	}
	if got, failed := call(t, session, "move", map[string]any{"object": plan.ID, "to": p.ID, "from": "underdoc:" + q.ID}); failed {
		t.Errorf("an agent's move from where it lies: %s", got)
	}
	// Without from: it moves, wherever it lay.
	if got := move(`{"parent":"` + q.ID + `"}`); got != http.StatusOK {
		t.Errorf("a move without from = %d", got)
	}
	if got := parentOf(); got != q.ID {
		t.Errorf("without from Plan lies %s, not in Q", got)
	}
}

// N15 and N17 of the team server's look at B-15: a reader of the page who reads nothing of P is refused whatever from
// names, through the API and MCP, so the answer does not tell where the page lies; MCP takes from "top" for the top of
// the workspace.
func TestFromTellsAReaderNothing(t *testing.T) {
	s, database := adminSite(t)
	// A space of anna's that nobody else reads.
	team := decode[apiNode](t, s.send(http.MethodPost, "/api/collections", `{"title":"Team"}`, sameSite))
	p := decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"P","parent":"`+team.ID+`"}`, sameSite))
	q := decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"Q","parent":"`+team.ID+`"}`, sameSite))
	plan := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+p.ID+`"}`, sameSite))
	bobs := merged2(bobOnly, sameSite)
	s.send(http.MethodGet, "/api/state", "", bobs)
	b, err := database.AccountByRemoteID(inMain(), bob["Remote-Id"])
	if err != nil {
		t.Fatal(err)
	}
	anna, err := database.AccountByRemoteID(inMain(), gateHeaders["Remote-Id"])
	if err != nil {
		t.Fatal(err)
	}
	if err := database.SetGrant(inMain(), plan.ID, db.Actor{ID: anna.ID, Admin: true}, db.ToPerson, b.ID, db.RoleRead); err != nil {
		t.Fatal(err)
	}
	for _, seen := range []string{p.ID, q.ID} {
		r := s.send(http.MethodPost, "/api/objects/"+plan.ID+"/move", `{"parent":"`+p.ID+`","from":"`+seen+`"}`, bobs)
		if r.Code == http.StatusConflict || r.Code == http.StatusOK {
			t.Errorf("bob's move from %s = %d", seen, r.Code)
		}
	}
	session := mcpSession(t, s.http, merged2(bobOnly, map[string]string{"Remote-Auth": "oauth", "Remote-Kind": "user"}))
	for _, seen := range []string{p.ID, q.ID, "top"} {
		if got, failed := call(t, session, "move", map[string]any{"object": plan.ID, "to": p.ID, "from": seen}); !failed || strings.Contains(got, "meanwhile") {
			t.Errorf("bob's agent's move from %s: %s", seen, got)
		}
	}
	// "top" is the top of the workspace: for a page in P it lies elsewhere.
	annas := mcpSession(t, s.http, annasAgent)
	if got, failed := call(t, annas, "move", map[string]any{"object": plan.ID, "to": q.ID, "from": "top"}); !failed || !strings.Contains(got, "moved it to another place meanwhile") {
		t.Errorf("a move from the top: %s", got)
	}
}
