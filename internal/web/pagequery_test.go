// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strings"
	"testing"
)

// TestPagesAsASourceOfADataBlock: a data block whose source is pages lists the pages of every space its reader reads,
// one whose source is a folder the pages below it, with their fields as columns, filtered and ordered as every data
// block, each title a link to its page; the MCP tool query_pages gives the same rows with their addresses (T-196,
// ADR-47). "Who does what": owner, progress and next step of what is not done. Attack: bob gets no row of a page he may
// not read, not in a folder he reads and not as a count; a folder he may not read is not found as a source, in the
// same words as one that is not there; his agent gets nothing where Agents may not read; a shared link shows no list.
func TestPagesAsASourceOfADataBlock(t *testing.T) {
	s, _ := adminSite(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	other := s.sharedCollection(`{"title":"Other"}`, sameSite)
	folder := func(title, parent string) string {
		return decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"`+title+`","parent":"`+parent+`"}`, sameSite)).ID
	}
	page := func(title, parent, fields string, bodies ...string) string {
		t.Helper()
		n := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"`+title+`","parent":"`+parent+`"}`, sameSite))
		addBlocks(t, s, n.ID, append([]string{"Text."}, bodies...)...)
		if fields != "" {
			if got := s.send(http.MethodPut, "/api/pages/"+n.ID+"/fields", fields, sameSite); got.Code != http.StatusOK {
				t.Fatalf("fields of %s: %d %s", title, got.Code, got.Body)
			}
		}
		return n.ID
	}
	work, closed := folder("Work", team.ID), folder("Closed", team.ID)
	rebuild := page("<b>Rebuild</b>", work, `{"owner":"AB","progress":"half","next_step":"Order the parts: #3","status":"open"}`)
	page("Backup", work, `{"owner":"CD","progress":"done","status":"done"}`)
	secret := page("Secret plan", work, `{"owner":"AB","progress":"a third","next_step":"Tell nobody","status":"open"}`)
	page("Closed work", closed, `{"owner":"EF","status":"open"}`)
	page("Elsewhere", other.ID, `{"owner":"GH","next_step":"Call"}`)
	who := page("Who does what", team.ID, "",
		"```data\nsource: pages\ntitle: Who does what\ncolumns: title, owner, progress, next_step\nfilter: owner & status!=done\nsort: owner, title\n```",
		"```data\nsource: underdoc:"+work+"\ncolumns: title, status\nsort: -title\n```",
		"```data\nsource: underdoc:"+closed+"\ncolumns: title\n```")

	blocks := func(headers map[string]string) []string {
		var out []string
		for _, b := range decode[apiDocument](t, s.getWith("/api/doc/"+who, merged(headers))).Blocks[1:] {
			out = append(out, b.HTML)
		}
		return out
	}
	annas := blocks(nil)
	all := annas[0]
	for _, want := range []string{"<th>title</th><th>owner</th><th>progress</th><th>next_step</th>",
		`<a class="font-medium underline underline-offset-4" href="/o/` + rebuild + `">&lt;b&gt;Rebuild&lt;/b&gt;</a></td><td>AB</td><td>half</td><td>Order the parts: #3</td>`,
		">Secret plan</a>", ">Closed work</a>", ">Elsewhere</a>", "4 rows."} {
		if !strings.Contains(all, want) {
			t.Errorf("who does what lacks %q:\n%s", want, all)
		}
	}
	// Ordered by owner, then by title; what is done is not in it, nor a page without an owner.
	at := func(s string) int { return strings.Index(all, s) }
	if !(at("Rebuild") < at("Secret plan") && at("Secret plan") < at("Closed work") && at("Closed work") < at("Elsewhere")) || strings.Contains(all, "Backup") ||
		strings.Contains(all, ">Who does what</a>") {
		t.Errorf("the order of who does what:\n%s", all)
	}
	if !strings.Contains(annas[1], "Secret plan") || strings.Index(annas[1], "Secret plan") > strings.Index(annas[1], "Backup") || !strings.Contains(annas[1], "3 rows.") {
		t.Errorf("the pages of the folder, by title falling:\n%s", annas[1])
	}

	// Bob may not read the secret plan, nor the closed folder.
	s.send(http.MethodGet, "/api/state", "", plain)
	bob := decode[apiState](t, s.getWith("/api/state", merged(plain))).User.ID
	for _, target := range []string{secret, closed} {
		if got := s.send(http.MethodPut, "/api/objects/"+target+"/grants", `{"kind":"person","who":"`+bob+`","actions":{"read":"deny"}}`, sameSite); got.Code/100 != 2 {
			t.Fatalf("deny bob: %d %s", got.Code, got.Body)
		}
	}
	bobs := blocks(plain)
	if strings.Contains(bobs[0], "Secret") || strings.Contains(bobs[0], "Tell nobody") || strings.Contains(bobs[0], "Closed work") || !strings.Contains(bobs[0], "2 rows.") ||
		!strings.Contains(bobs[0], "Elsewhere") {
		t.Errorf("bob's who does what:\n%s", bobs[0])
	}
	if strings.Contains(bobs[1], "Secret") || !strings.Contains(bobs[1], "2 rows.") {
		t.Errorf("bob's folder:\n%s", bobs[1])
	}
	if strings.Contains(bobs[2], "Closed work") || !strings.Contains(bobs[2], errSource.Error()) {
		t.Errorf("bob and a folder he may not read:\n%s", bobs[2])
	}

	// query_pages: the same rows with their addresses, 20 at a time with the total.
	session := mcpSession(t, s.http, annasAgent)
	got, _ := call(t, session, "query_pages", map[string]any{"source": "pages", "filter": "owner & status!=done", "sort": "owner, title"})
	if !strings.Contains(got, "| title | owner | progress | next_step | status |") || !strings.Contains(got, "| <b>Rebuild</b> (underdoc:"+rebuild+") | AB | half | Order the parts: #3 | open |") ||
		!strings.Contains(got, "Pages 1 to 4 of 4.") || strings.Contains(got, "Backup") {
		t.Errorf("query_pages:\n%s", got)
	}
	got, _ = call(t, session, "query_pages", map[string]any{"source": "underdoc:" + work, "columns": "title", "offset": 1})
	if !strings.Contains(got, "Pages 2 to 3 of 3.") || strings.Contains(got, "Rebuild") || !strings.Contains(got, "| Backup (underdoc:") {
		t.Errorf("query_pages from an offset:\n%s", got)
	}
	for name, in := range map[string]map[string]any{
		"a file or nothing": {"source": "underdoc:zzzzzzzzzz"}, "a path": {"source": "Team/Work"}, "two lines": {"source": "pages", "filter": "a\nb"},
	} {
		if got, _ := call(t, session, "query_pages", in); strings.Contains(got, "| title |") {
			t.Errorf("query_pages with %s:\n%s", name, got)
		}
	}
	bobsTool, _ := call(t, mcpSession(t, s.http, bobsAgent), "query_pages", map[string]any{"source": "pages", "columns": "title, next_step"})
	if strings.Contains(bobsTool, "Secret") || strings.Contains(bobsTool, "Tell nobody") || strings.Contains(bobsTool, "Closed work") || !strings.Contains(bobsTool, "of 4.") {
		t.Errorf("bob's agent:\n%s", bobsTool)
	}
	if got, _ := call(t, mcpSession(t, s.http, bobsAgent), "query_pages", map[string]any{"source": "underdoc:" + closed}); strings.Contains(got, "Closed work") ||
		!strings.Contains(got, errSource.Error()) {
		t.Errorf("bob's agent and a folder he may not read:\n%s", got)
	}
	// A link shows no list of pages: it would show anna's pages to whoever has it.
	made := s.send(http.MethodPost, "/api/objects/"+who+"/links", `{"mode":"read"}`, sameSite)
	if made.Code != http.StatusCreated {
		t.Fatalf("make a link: %d %s", made.Code, made.Body)
	}
	shared := s.anonymous(http.MethodGet, pathOf(t, decode[apiLink](t, made).URL), nil, nil).Body.String()
	if strings.Contains(shared, "Rebuild") || strings.Contains(shared, "Secret") || strings.Contains(shared, "Elsewhere") || !strings.Contains(shared, pageQueryText.Shared) {
		t.Errorf("the page by its link:\n%s", shared)
	}
	// Where Agents may not read, bob's agent gets nothing of Team; bob himself still does.
	if got := s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"agents","actions":{"read":"deny"}}`, sameSite).Code; got != http.StatusNoContent {
		t.Fatalf("deny agents: %d", got)
	}
	bobsTool, _ = call(t, mcpSession(t, s.http, bobsAgent), "query_pages", map[string]any{"source": "pages", "columns": "title"})
	if strings.Contains(bobsTool, "Rebuild") || strings.Contains(bobsTool, "Backup") || !strings.Contains(bobsTool, "Elsewhere") || !strings.Contains(bobsTool, "of 1.") {
		t.Errorf("bob's agent where Agents may not read:\n%s", bobsTool)
	}
	if bobs := blocks(plain); !strings.Contains(bobs[0], "Rebuild") {
		t.Errorf("bob himself after the deny on Agents:\n%s", bobs[0])
	}
}
