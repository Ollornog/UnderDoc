// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// TestAccessAndChangesAreLogged: opening and changing a page, a role, a link opened by someone without an account and a
// wrong password of a link land in the log; bob reads what he did, the owner what happened to her page (ADR-29).
func TestAccessAndChangesAreLogged(t *testing.T) {
	s := withDatabase(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	// Reads are logged only with the access class on (T-44).
	if got := s.send(http.MethodPut, "/api/log/settings", `{"versions":365,"audit":365,"access":90,"accessOn":true,"confirm":true,"case":"de-council"}`, sameSite).Code; got != http.StatusOK {
		t.Fatalf("reads on = %d", got)
	}
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`, sameSite))
	s.send(http.MethodPost, "/api/pages/"+page.ID+"/blocks", `{"md":"one"}`, sameSite)
	s.send(http.MethodPost, "/api/pages/"+page.ID+"/blocks", `{"md":"two"}`, sameSite)
	for range 3 {
		s.send(http.MethodGet, "/api/doc/"+page.ID, "", plain)
	}
	s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"person","who":"1002","role":"manage"}`, sameSite)
	if got := s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"tenant","role":"read"}`, plain).Code; got != http.StatusNoContent {
		t.Fatalf("bob, who manages Team, grants = %d", got)
	}
	s.send(http.MethodPut, "/api/objects/"+page.ID+"/grants", `{"kind":"person","who":"1002","role":"comment"}`, sameSite)
	if got := s.send(http.MethodPost, "/api/pages/"+page.ID+"/comments", `{"body":"Looks good"}`, plain).Code; got != http.StatusCreated {
		t.Fatalf("bob comments = %d", got)
	}
	link := decode[apiLink](t, s.send(http.MethodPost, "/api/objects/"+page.ID+"/links", `{"mode":"read","password":"correct horse battery"}`, sameSite))
	path := pathOf(t, link.URL)
	s.anonymous(http.MethodPost, path+"/password", []byte("password=wrong"), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	// Something private is not logged.
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	secret := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Secret","parent":"`+notes.ID+`"}`, sameSite))
	s.get("/api/doc/" + secret.ID)

	entries := decode[[]apiEntry](t, s.get("/api/log"))
	count := map[string]int{}
	for _, e := range entries {
		if e.Object == page.ID {
			count[e.Action]++
		}
		if e.Object == secret.ID {
			t.Errorf("a private page is logged: %+v", e)
		}
	}
	// Anna and bob changed it (each once an hour), anna granted, made a link, and a visitor typed a wrong password; that
	// bob opened it the administrator does not read, only the auditor (T-186), within a release (T-201).
	if count["change"] != 2 || count["open"] != 0 || count["grant"] != 1 || count["link made"] != 1 || count["link wrong password"] != 1 {
		t.Errorf("the log of the page: %v\n%+v", count, entries)
	}
	audited := decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log", "", auditorOf))
	// Only within a release a second person decided, not under the pseudonym of bob (T-201).
	if slices.ContainsFunc(audited, func(e apiEntry) bool { return e.Action == "open" && e.Object == page.ID }) {
		t.Errorf("without a release the auditor reads that bob opened the page: %+v", audited)
	}
	if !slices.ContainsFunc(entries, func(e apiEntry) bool { return e.Action == "change" && e.Actor == "1002" && e.Object == page.ID }) {
		t.Errorf("bob's comment is a change of the page: %+v", entries)
	}
	if slices.ContainsFunc(entries, func(e apiEntry) bool { return e.Action == "change" && e.Object == team.ID && e.Actor == "1002" }) {
		t.Errorf("a role is logged as what it is, not as a change: %+v", entries)
	}
	if i := slices.IndexFunc(entries, func(e apiEntry) bool { return e.Action == "link wrong password" }); i < 0 || entries[i].Actor != "" {
		t.Errorf("the visitor has no account: %+v", entries)
	}
	if i := slices.IndexFunc(entries, func(e apiEntry) bool { return e.Action == "grant" }); i < 0 || !strings.Contains(entries[i].Detail, "1002 comment") {
		t.Errorf("the grant says what: %+v", entries)
	}
	// Bob manages Team now, so he reads what happened there, not the setting of the log, and his own read, which the
	// administrator does not; carl, who manages nothing, reads what he did alone.
	bobs := decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log", "", plain))
	if len(bobs) != len(entries) || !slices.ContainsFunc(bobs, func(e apiEntry) bool { return e.Action == "open" && e.Actor == "1002" }) {
		t.Errorf("bob reads what happened to what he manages: %d of %d", len(bobs), len(entries))
	}
	s.send(http.MethodGet, "/api/doc/"+page.ID, "", carlOf)
	carls := decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log", "", carlOf))
	if len(carls) != 1 || carls[0].Actor != "1003" || carls[0].ObjectTitle != "Plan" {
		t.Errorf("carl reads what he did: %+v", carls)
	}
}

// TestReadsAreLoggedOnlyWhenSwitchedOn: by default nobody's read is logged; an administrator switches reads on only with
// the confirmation that a works agreement or the information of the people is in place, and the log names who confirmed;
// an agent's change shows the person and the agent, an agent's read is never logged (T-44).
func TestReadsAreLoggedOnlyWhenSwitchedOn(t *testing.T) {
	s, _ := adminSite(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`, sameSite))
	addBlocks(t, s, page.ID, "One.")
	agent := annasAgent
	agentRead := func() {
		t.Helper()
		if code := s.send(http.MethodGet, "/api/doc/"+page.ID, "", agent).Code; code != http.StatusOK {
			t.Fatalf("anna's agent reads = %d", code)
		}
		readVersion(t, s, agent, page.ID)
	}
	reads := func() int {
		t.Helper()
		n := 0
		for _, e := range decode[[]apiEntry](t, s.get("/api/log")) {
			if e.Action == "open" {
				n++
				if e.Agent || e.Class != "access" {
					t.Errorf("a read is the access class of a person: %+v", e)
				}
			}
		}
		return n
	}
	s.get("/api/doc/" + page.ID)
	agentRead()
	if n := reads(); n != 0 {
		t.Errorf("reads off by default: %d logged", n)
	}
	got := decode[apiLogSettings](t, s.get("/api/log/settings"))
	if got.AccessOn || len(got.Classes) != 5 || got.Classes[3].Name != "ai" || got.Classes[4].Name != "feeds" || got.Classes[2].Name != "access" || got.Classes[2].Days != 90 || got.Classes[0].Days != 365 {
		t.Errorf("the settings say what is kept: %+v", got)
	}
	const on = `{"versions":365,"audit":365,"access":30,"accessOn":true}`
	if code := s.send(http.MethodPut, "/api/log/settings", on, sameSite).Code; code != http.StatusBadRequest {
		t.Errorf("reads on without a confirmation = %d", code)
	}
	if code := s.send(http.MethodPut, "/api/log/settings", strings.Replace(on, "}", `,"confirm":true,"case":"de-council"}`, 1), plain).Code; code != http.StatusForbidden {
		t.Errorf("bob switches reads on = %d", code)
	}
	if code := s.send(http.MethodPut, "/api/log/settings", strings.Replace(on, "}", `,"confirm":true,"case":"de-council"}`, 1), merged2(sameSite, agent)).Code; code < 400 {
		t.Errorf("anna's agent switches reads on = %d", code)
	}
	if code := s.send(http.MethodPut, "/api/log/settings", `{"versions":365,"audit":365,"access":400,"accessOn":true,"confirm":true,"case":"de-council"}`, sameSite).Code; code != http.StatusBadRequest {
		t.Errorf("reads kept 400 days = %d", code)
	}
	got = decode[apiLogSettings](t, s.send(http.MethodPut, "/api/log/settings", strings.Replace(on, "}", `,"confirm":true,"case":"de-council"}`, 1), sameSite))
	if !got.AccessOn || got.Classes[2].Days != 30 || !strings.HasPrefix(got.AccessConfirmed, "1007 ") {
		t.Errorf("reads on, confirmed by anna: %+v", got)
	}
	s.get("/api/doc/" + page.ID)
	agentRead()
	if n := reads(); n != 1 {
		t.Errorf("anna's read is logged, her agent's not: %d", n)
	}
	entries := decode[[]apiEntry](t, s.get("/api/log"))
	if !slices.ContainsFunc(entries, func(e apiEntry) bool {
		return e.Action == "log kept" && strings.Contains(e.Detail, "reads off to versions 365, audit 365, access 30, ai 365, feeds 365 days, reads on (confirmed by 1007 ")
	}) {
		t.Errorf("switching reads on is logged with who confirmed: %+v", entries)
	}
	// While reads stay on, a change of the days needs no new confirmation and keeps the one given.
	confirmed := got.AccessConfirmed
	again := s.send(http.MethodPut, "/api/log/settings", `{"versions":365,"audit":365,"access":60,"accessOn":true}`, sameSite)
	if again.Code != http.StatusOK {
		t.Fatalf("reads stay on, the days change, without a new confirmation = %d", again.Code)
	}
	if got = decode[apiLogSettings](t, again); !got.AccessOn || got.Classes[2].Days != 60 || got.AccessConfirmed != confirmed {
		t.Errorf("the confirmation stays while reads stay on: %+v, want confirmed %q", got, confirmed)
	}
	raw, v := readVersion(t, s, agent, page.ID)
	edited := strings.Replace(raw[strings.Index(raw, "---\n"):], "One.", "One, by an agent.", 1)
	if got, failed := call(t, mcpSession(t, s.http, agent), "write", map[string]any{"page": page.ID, "base": v, "markdown": edited}); failed {
		t.Fatalf("anna's agent writes: %s", got)
	}
	entries = decode[[]apiEntry](t, s.get("/api/log"))
	if !slices.ContainsFunc(entries, func(e apiEntry) bool {
		return e.Action == "change" && e.Agent && e.Actor == "1007" && e.Class == "audit" && e.Object == page.ID
	}) {
		t.Errorf("the change of an agent names anna and the agent, as audit: %+v", entries)
	}
}

// Reads go on only in one of the four cases (T-136), Germany or Austria, with or without a works council: the settings
// name each with what is confirmed for it; a confirmation without a case, or with one not known, switches nothing on,
// and the log names the case confirmed. No case with a works council confirms only that the people were informed.
func TestReadsGoOnInOneOfTheFourCases(t *testing.T) {
	s, _ := adminSite(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	got := decode[apiLogSettings](t, s.get("/api/log/settings"))
	var keys []string
	for _, c := range got.Cases {
		keys = append(keys, c.Key)
		if c.Where == "" || c.Confirm == "" {
			t.Errorf("a case without its text: %+v", c)
		}
		if strings.HasSuffix(c.Key, "-council") && !strings.Contains(c.Confirm, "works agreement") {
			t.Errorf("with a works council more than information is confirmed: %+v", c)
		}
	}
	if strings.Join(keys, " ") != "de-council de-none at-council at-none" {
		t.Errorf("the cases: %q", keys)
	}
	if at := got.Cases[3].Confirm; !strings.Contains(at, "§ 10 AVRAG") || !strings.Contains(at, "consented") {
		t.Errorf("Austria without a works council asks each person: %q", at)
	}
	for _, body := range []string{`"confirm":true`, `"confirm":true,"case":"fr-none"`, `"confirm":false,"case":"de-none"`} {
		if code := s.send(http.MethodPut, "/api/log/settings", `{"versions":365,"audit":365,"access":30,"accessOn":true,`+body+`}`, sameSite).Code; code != http.StatusBadRequest {
			t.Errorf("reads on with %s = %d", body, code)
		}
	}
	if decode[apiLogSettings](t, s.get("/api/log/settings")).AccessOn {
		t.Fatal("reads went on without a case")
	}
	on := decode[apiLogSettings](t, s.send(http.MethodPut, "/api/log/settings", `{"versions":365,"audit":365,"access":30,"accessOn":true,"confirm":true,"case":"at-none"}`, sameSite))
	if !on.AccessOn || !strings.HasSuffix(on.AccessConfirmed, ", Austria, without a works council") {
		t.Errorf("reads on in the case of Austria without a works council: %+v", on)
	}
	if !slices.ContainsFunc(decode[[]apiEntry](t, s.get("/api/log")), func(e apiEntry) bool {
		return e.Action == "log kept" && strings.Contains(e.Detail, ", Austria, without a works council)")
	}) {
		t.Error("the log does not name the case confirmed")
	}
}
