// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// auditorOf is vera with the role of the auditor in the gate (T-44).
var auditorOf = map[string]string{"Remote-Auth": "session", "Remote-Kind": "user", "Remote-User": "vera", "Remote-Id": "1044", "Remote-Name": "Vera",
	"Remote-Groups": "underdoc-audit", "Sec-Fetch-Site": "same-origin"}

// An auditor reads the whole log and is told so; their sign-in with the role shows in the audit. An agent reads
// what its person did, never the whole log, be its person an auditor or an administrator (T-44, ADR-36).
func TestAnAuditorReadsTheLogAndNoAgentDoes(t *testing.T) {
	s := withDatabase(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	if me := decode[apiState](t, s.send(http.MethodGet, "/api/state", "", auditorOf)).User; !me.Auditor || me.Admin {
		t.Errorf("vera is an auditor and no administrator: %+v", me)
	}
	if me := decode[apiState](t, s.get("/api/state")).User; me.Auditor {
		t.Errorf("an administrator is no auditor for being one: %+v", me)
	}
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"person","who":"1002","role":"read"}`, sameSite)
	// An entry of anna on nothing anyone manages.
	if got := s.send(http.MethodPut, "/api/log/settings", `{"versions":365,"audit":365,"access":90}`, sameSite).Code; got != http.StatusOK {
		t.Fatalf("anna keeps the log = %d", got)
	}

	entries := decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log", "", auditorOf))
	// Under the pseudonym of anna (T-133).
	if !slices.ContainsFunc(entries, func(e apiEntry) bool {
		return e.Action == "log kept" && strings.HasPrefix(e.Actor, "p-") && e.Pseudonym == e.Actor
	}) {
		t.Errorf("the auditor reads what anna did: %+v", entries)
	}
	if !slices.ContainsFunc(entries, func(e apiEntry) bool {
		return e.Action == "audit role" && e.Actor == "1044" && e.Detail == "given by the gate"
	}) {
		t.Errorf("the role of vera is in the audit: %+v", entries)
	}
	if got := s.send(http.MethodGet, "/api/log?actor=1007", "", auditorOf).Code; got != http.StatusBadRequest {
		t.Errorf("the auditor reads the log of anna without a reason: %d", got)
	}
	// The auditor reads, and changes nothing of the log.
	if got := s.send(http.MethodPut, "/api/log/settings", `{"versions":365,"audit":365,"access":90}`, auditorOf).Code; got == http.StatusOK || got == http.StatusNoContent {
		t.Errorf("the auditor changes the settings of the log: %d", got)
	}
	for name, headers := range map[string]map[string]string{
		"an agent of vera": merged2(auditorOf, map[string]string{"Remote-Auth": "apikey"}),
		"an agent of anna": merged2(gateHeaders, map[string]string{"Remote-Auth": "apikey", "Sec-Fetch-Site": "same-origin"}),
	} {
		if me := decode[apiState](t, s.send(http.MethodGet, "/api/state", "", headers)).User; me.Auditor {
			t.Errorf("%s is an auditor: %+v", name, me)
		}
		got := decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log", "", headers))
		person := headers["Remote-Id"]
		for _, e := range got {
			// Anna owns Team, and her agent reads what happened to it; vera manages nothing.
			if e.Actor != person && (person != "1007" || e.Object != team.ID) {
				t.Errorf("%s reads an entry of another: %+v", name, e)
			}
		}
	}
	// Bob, a person who reads Team, reads only what he did.
	for _, e := range decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log", "", plain)) {
		if e.Actor != "1002" {
			t.Errorf("bob reads an entry of another: %+v", e)
		}
	}
}
