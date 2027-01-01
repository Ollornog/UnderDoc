// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// Asking whom a text mentions changes nothing and is no entry of the log (B-68): logged, it stood as the change of that
// hour and kept the real one out.
func TestAskingWhomATextMentionsIsNoChange(t *testing.T) {
	s := withDatabase(t)
	asBob := merged(bob)
	asBob["Sec-Fetch-Site"] = "same-origin"
	s.send(http.MethodGet, "/api/state", "", bob)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	plan := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`, sameSite))
	// Bob reads the log of what he did himself.
	byBob := func() []string {
		t.Helper()
		out := []string{}
		for _, e := range decode[[]apiEntry](t, s.getWith("/api/log?object="+plan.ID, asBob)) {
			if e.Actor == "1002" && e.Action == db.LogChange {
				out = append(out, e.Detail)
			}
		}
		return out
	}
	if got := s.send(http.MethodPost, "/api/objects/"+plan.ID+"/mentions", `{"text":"@anna"}`, asBob).Code; got != http.StatusOK {
		t.Fatalf("bob asks whom a text mentions = %d", got)
	}
	if got := byBob(); len(got) != 0 {
		t.Errorf("the question stands in the log: %v", got)
	}
	// His real change of the same hour does.
	if got := s.send(http.MethodPost, "/api/pages/"+plan.ID+"/blocks", `{"md":"Two in the rack."}`, asBob).Code; got != http.StatusCreated {
		t.Fatalf("bob writes = %d", got)
	}
	if got := byBob(); len(got) != 1 || !strings.Contains(got[0], "blocks") {
		t.Errorf("the change is logged: %v", got)
	}
}

// An agent that writes through MCP hears how many of the names it newly wrote were notified, and no more; a dry run,
// which tells nobody, says nothing of it (T-217).
func TestMCPWritesCountWhomTheyName(t *testing.T) {
	s, _ := adminSite(t)
	s.send(http.MethodGet, "/api/state", "", bob)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	session := mcpSession(t, s.http, annasAgent)
	answer := func(tool string, args map[string]any) string {
		t.Helper()
		got, failed := call(t, session, tool, args)
		if failed {
			t.Fatalf("%s: %s", tool, got)
		}
		return got
	}
	made := answer("create_page", map[string]any{"title": "Plan", "parent": "underdoc:" + team.ID, "markdown": "@bob and @nobody"})
	if !strings.Contains(made, "Mentions: 1 of 2 notified.") {
		t.Errorf("create_page:\n%s", made)
	}
	id := regexp.MustCompile(`underdoc:([0-9a-z]+)`).FindStringSubmatch(made)[1]
	_, v := readVersion(t, s, annasAgent, id)
	change := map[string]any{"page": id, "base": v, "old": "@nobody", "new": "@nobody and @none", "dry_run": true}
	if got := answer("replace", change); strings.Contains(got, "Mentions:") {
		t.Errorf("a dry run:\n%s", got)
	}
	delete(change, "dry_run")
	if got := answer("replace", change); !strings.Contains(got, "Mentions: 0 of 1 notified.") {
		t.Errorf("replace:\n%s", got)
	}
	_, v = readVersion(t, s, annasAgent, id)
	if got := answer("write", map[string]any{"page": id, "base": v, "markdown": "Nothing here."}); strings.Contains(got, "Mentions:") {
		t.Errorf("a write that names nobody:\n%s", got)
	}
	_, v = readVersion(t, s, annasAgent, id)
	if got := answer("write", map[string]any{"page": id, "base": v, "markdown": "Ask @bob."}); !strings.Contains(got, "Mentions: 1 of 1 notified.") {
		t.Errorf("write:\n%s", got)
	}
}

// Mentions through the API (T-217): who may comment asks for names and for whom a text mentions, who only reads or does
// not read asks neither, another site and an agent get no picker; a comment answers whom it mentions.
func TestMentionsThroughTheAPI(t *testing.T) {
	s := withDatabase(t)
	asBob := merged(bob)
	asBob["Sec-Fetch-Site"] = "same-origin"
	dora := map[string]string{"Remote-Auth": "session", "Remote-Kind": "user", "Remote-User": "dora", "Remote-Id": "1009", "Remote-Name": "Dora", "Remote-Groups": "", "Sec-Fetch-Site": "same-origin"}
	for _, who := range []map[string]string{bob, carlOf, dora} {
		s.send(http.MethodGet, "/api/state", "", who)
	}
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	plan := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`, sameSite))
	people := decode[struct {
		People []apiPerson `json:"people"`
	}](t, s.get("/api/people")).People
	id := func(login string) string {
		i := slices.IndexFunc(people, func(p apiPerson) bool { return p.Login == login })
		if i < 0 {
			t.Fatalf("no account %s in %+v", login, people)
		}
		return people[i].ID
	}
	grant := func(kind, who, role string) {
		t.Helper()
		body := `{"kind":"` + kind + `","who":"` + who + `","role":"` + role + `"}`
		if got := s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", body, sameSite).Code; got != http.StatusNoContent {
			t.Fatalf("grant %s %s = %d", who, role, got)
		}
	}
	grant("tenant", "", "")
	grant("person", id("bob"), "comment")
	grant("person", id("carl"), "read")

	picker := "/api/objects/" + plan.ID + "/mentionable?q="
	mentions := "/api/objects/" + plan.ID + "/mentions"
	offered := decode[[]apiMentionable](t, s.getWith(picker, asBob))
	logins := []string{}
	for _, p := range offered {
		logins = append(logins, p.Login)
	}
	if !slices.Equal(logins, []string{"anna", "carl"}) || offered[0].Insert != "@anna" {
		t.Errorf("those who read, without bob: %+v", offered)
	}
	got := decode[apiMentioned](t, s.send(http.MethodPost, mentions, `{"text":"@anna @dora @bob"}`, asBob))
	if !slices.Equal(got.Mentioned, []apiMentionable{{Login: "anna", Name: "Anna Berg", Insert: "@anna"}}) ||
		len(got.CannotRead) != 1 || got.CannotRead[0].Login != "dora" {
		t.Errorf("who is told and who cannot read: %+v", got)
	}
	for name, c := range map[string]struct {
		who  map[string]string
		want int
	}{"who only reads": {carlOf, http.StatusForbidden}, "who does not read": {dora, http.StatusNotFound}} {
		if code := s.getWith(picker, c.who).Code; code != c.want {
			t.Errorf("%s asks for names = %d, want %d", name, code, c.want)
		}
		if code := s.send(http.MethodPost, mentions, `{"text":"@anna"}`, c.who).Code; code != c.want {
			t.Errorf("%s asks whom a text mentions = %d, want %d", name, code, c.want)
		}
	}
	elsewhere := merged(bob)
	elsewhere["Sec-Fetch-Site"] = "cross-site"
	if code := s.send(http.MethodPost, mentions, `{"text":"@anna"}`, elsewhere).Code; code != http.StatusForbidden {
		t.Errorf("from another site = %d", code)
	}
	agent := merged(bob)
	agent["Remote-Auth"], agent["Sec-Fetch-Site"] = "apikey", "same-origin"
	if code := s.getWith(picker, agent).Code; code != http.StatusForbidden {
		t.Errorf("an agent asks for names = %d", code)
	}
	// Nor does it ask whom a text mentions, which would say who may read.
	if code := s.send(http.MethodPost, mentions, `{"text":"@anna @dora"}`, agent).Code; code != http.StatusForbidden {
		t.Errorf("an agent asks whom a text mentions = %d", code)
	}

	comments := "/api/pages/" + plan.ID + "/comments"
	made := s.send(http.MethodPost, comments, `{"body":"@anna and @dora"}`, asBob)
	c := decode[apiComment](t, made)
	if made.Code != http.StatusCreated || len(c.Mentioned) != 1 || c.Mentioned[0].Login != "anna" || len(c.CannotRead) != 1 || c.CannotRead[0].Login != "dora" {
		t.Errorf("a comment answers whom it mentions: %d %+v", made.Code, c)
	}
	one := "/api/comments/" + strconv.FormatInt(c.ID, 10)
	if e := decode[apiComment](t, s.send(http.MethodPatch, one, `{"body":"@carl"}`, asBob)); len(e.Mentioned) != 1 || e.Mentioned[0].Login != "carl" || len(e.CannotRead) != 0 {
		t.Errorf("so does a changed one: %+v", e)
	}
	resolved := s.send(http.MethodPatch, one, `{"resolved":true}`, asBob)
	if resolved.Code != http.StatusOK || strings.Contains(resolved.Body.String(), `"mentioned"`) || strings.Contains(resolved.Body.String(), `"cannotRead"`) {
		t.Errorf("resolving mentions nobody: %d %s", resolved.Code, resolved.Body.String())
	}

	// An agent's write is stored once and answers counts alone: no name, and nothing of who may read.
	before := len(decode[apiComments](t, s.getWith(comments, asBob)).Comments)
	named := func(what, body string) {
		t.Helper()
		for _, word := range []string{`"mentioned"`, `"cannotRead"`, `"more"`, "Anna Berg", "Dora"} {
			if strings.Contains(body, word) {
				t.Errorf("%s tells an agent %s: %s", what, word, body)
			}
		}
	}
	made = s.send(http.MethodPost, comments, `{"body":"@anna, @dora and @nobody"}`, agent)
	if c = decode[apiComment](t, made); made.Code != http.StatusCreated || c.Notified == nil || *c.Notified != (apiNotified{Told: 1, Of: 3}) {
		t.Errorf("an agent's comment: %d %s", made.Code, made.Body.String())
	}
	named("the comment", strings.Replace(made.Body.String(), `"@anna, @dora and @nobody"`, "", 1))
	if got := len(decode[apiComments](t, s.getWith(comments, asBob)).Comments); got != before+1 {
		t.Errorf("stored %d comments", got-before)
	}
	changed := s.send(http.MethodPatch, "/api/comments/"+strconv.FormatInt(c.ID, 10), `{"body":"@carl and @dora"}`, agent)
	if e := decode[apiComment](t, changed); changed.Code != http.StatusOK || e.Notified == nil || *e.Notified != (apiNotified{Told: 1, Of: 1}) {
		t.Errorf("an agent's changed comment: %d %s", changed.Code, changed.Body.String())
	}
	// Anna's agent writes in the page: bob may only comment.
	annas := merged(map[string]string{"Remote-Auth": "apikey", "Sec-Fetch-Site": "same-origin"})
	block := s.send(http.MethodPost, "/api/pages/"+plan.ID+"/blocks", `{"md":"@anna and @dora"}`, annas)
	b := decode[apiBlock](t, block)
	if block.Code != http.StatusCreated || b.Notified == nil || *b.Notified != (apiNotified{Told: 1, Of: 2}) {
		t.Fatalf("an agent's block: %d %s", block.Code, block.Body.String())
	}
	for _, word := range []string{`"mentioned"`, `"cannotRead"`, "Dora"} {
		if strings.Contains(block.Body.String(), word) {
			t.Errorf("a block tells an agent %s: %s", word, block.Body.String())
		}
	}
	edited := s.send(http.MethodPut, "/api/pages/"+plan.ID+"/blocks/"+b.ID, `{"md":"@anna, @dora and @carl"}`, annas)
	if e := decode[apiBlock](t, edited); edited.Code != http.StatusOK || e.Notified == nil || *e.Notified != (apiNotified{Told: 1, Of: 1}) {
		t.Errorf("an agent's changed block: %d %s", edited.Code, edited.Body.String())
	}
	// A person's write answers no counts, and hears of more names than are told.
	if got := s.send(http.MethodPost, "/api/pages/"+plan.ID+"/blocks", `{"md":"@bob"}`, sameSite); got.Code != http.StatusCreated || strings.Contains(got.Body.String(), `"notified"`) {
		t.Errorf("a person's block: %d %s", got.Code, got.Body.String())
	}
	many := ""
	for i := range 51 {
		many += "@n" + strconv.Itoa(i) + " "
	}
	if got := decode[apiMentioned](t, s.send(http.MethodPost, mentions, `{"text":"`+many+`"}`, asBob)); !got.More {
		t.Errorf("51 names: %+v", got)
	}
	if got := decode[apiComment](t, s.send(http.MethodPost, comments, `{"body":"`+many+`"}`, asBob)); !got.More {
		t.Errorf("51 names in a comment: %+v", got)
	}
}
