// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strings"
	"testing"
)

// A password typed as text through the API and MCP (T-49): what the editor asks a person about, the server refuses to
// a key, an app password or an agent: 422 in the API, a refusal in MCP, nothing saved, the value never named back. With
// plain naming it as no password, it is saved as typed; a value the stored block already holds is not asked about again;
// a person in the browser, whose editor asks, is not checked here.
func TestAPasswordTypedAsTextThroughTheAPIAndMCP(t *testing.T) {
	s, _ := adminSite(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Router","parent":"`+team.ID+`"}`, sameSite))
	oauth := merged2(annasAgent, sameSite)
	blocks := func() string {
		var all []string
		for _, b := range decode[apiDocument](t, s.get("/api/doc/"+page.ID)).Blocks {
			all = append(all, b.Markdown)
		}
		return strings.Join(all, "\n")
	}
	add := func(headers map[string]string, body string) *http.Response {
		return s.send(http.MethodPost, "/api/pages/"+page.ID+"/blocks", body, headers).Result()
	}
	// The API through a key or OAuth: refused, with where it stands and without the value.
	r := s.send(http.MethodPost, "/api/pages/"+page.ID+"/blocks", `{"md":"Admin login\n\nRouter password: hunter2"}`, oauth)
	if r.Code != http.StatusUnprocessableEntity || strings.Contains(r.Body.String(), "hunter2") || !strings.Contains(r.Body.String(), `"line":3`) {
		t.Fatalf("a new block with a password through OAuth = %d %s", r.Code, r.Body.String())
	}
	if strings.Contains(blocks(), "hunter2") {
		t.Fatal("the refused block was saved")
	}
	// Placeholders and code are no passwords, as in the editor.
	if got := add(oauth, `{"md":"Router password: ***\n\n`+"```\\npassword = hunter2\\n```"+`"}`).StatusCode; got != http.StatusCreated {
		t.Errorf("a placeholder and code = %d", got)
	}
	// Named as no password: saved as typed.
	made := decode[apiBlock](t, s.send(http.MethodPost, "/api/pages/"+page.ID+"/blocks", `{"md":"PIN: 4711","plain":["4711"]}`, oauth))
	if !strings.Contains(blocks(), "PIN: 4711") {
		t.Fatal("the value named as no password was not saved")
	}
	// Edited again, the stored value is not asked about; a new one is.
	if r := s.send(http.MethodPut, "/api/pages/"+page.ID+"/blocks/"+made.ID, `{"md":"PIN: 4711 (the default of the box)"}`, oauth); r.Code != http.StatusOK {
		t.Errorf("an edit around a stored value = %d %s", r.Code, r.Body.String())
	}
	if r := s.send(http.MethodPut, "/api/pages/"+page.ID+"/blocks/"+made.ID, `{"md":"PIN: 4711\nToken: sk_live_abcdef"}`, oauth); r.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(r.Body.String(), `"block":"`+made.ID+`"`) {
		t.Errorf("an edit with a new value = %d %s", r.Code, r.Body.String())
	}
	// A person in the browser: the editor asked already.
	if got := add(sameSite, `{"md":"Router password: hunter2"}`).StatusCode; got != http.StatusCreated {
		t.Errorf("a block of a person in the browser = %d", got)
	}

	// MCP: write, replace and create_page.
	session := mcpSession(t, s.http, annasAgent)
	raw, v := readVersion(t, s, annasAgent, page.ID)
	body := raw[strings.Index(raw, "---\n"):]
	for name, args := range map[string]map[string]any{
		"write":       {"page": page.ID, "base": v, "markdown": body + "\n<!-- block -->\nWLAN-Passwort = Sommer2026\n"},
		"replace":     {"page": page.ID, "base": v, "old": "PIN: 4711 (the default of the box)", "new": "PIN: 4711 (the default of the box)\nKennwort: Tür#42a"},
		"create_page": {"parent": team.ID, "title": "Access", "markdown": "API key: sk_live_abcdef"},
	} {
		got, failed := call(t, session, name, args)
		if !failed || !strings.Contains(got, "looks like a password typed as text") || strings.Contains(got, "Sommer2026") ||
			strings.Contains(got, "Tür#42a") || strings.Contains(got, "sk_live") {
			t.Errorf("%s with a password: %s", name, got)
		}
	}
	if got := blocks(); strings.Contains(got, "Sommer2026") || strings.Contains(got, "Tür#42a") {
		t.Errorf("a refused write was saved: %s", got)
	}
	// The page already holds hunter2 (written in the browser): writing it again is no new value.
	if got, failed := call(t, session, "write", map[string]any{"page": page.ID, "base": v, "markdown": body + "\n<!-- block -->\nNotes.\n"}); failed {
		t.Errorf("a write around stored values: %s", got)
	}
	_, v = readVersion(t, s, annasAgent, page.ID)
	if got, failed := call(t, session, "replace", map[string]any{"page": page.ID, "base": v, "old": "PIN: 4711 (the default of the box)", "new": "PIN: 4711 (the default of the box)\nKennwort: Tür#42a",
		"plain": []string{"Tür#42a"}}); failed {
		t.Errorf("replace with plain: %s", got)
	}
}
