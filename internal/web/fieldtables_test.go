// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// TestIdeaAndProjectTables: an overview shows the tables of the pages below its folder (lists: here) or below the folder
// it names, only where lists turns them on (B-19): one table per folder with the columns that hold a value, every text
// escaped, plus as how many back the page, each once, and who, in the order of lists_sort; MCP counts and shows them.
// Attack: a page bob may not read is in no table, and a folder he may not read gives its table no name.
func TestIdeaAndProjectTables(t *testing.T) {
	s, _ := adminSite(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	folder := func(title, parent string) string {
		return decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"`+title+`","parent":"`+parent+`"}`, sameSite)).ID
	}
	setFields := func(id, fields string) {
		t.Helper()
		if got := s.send(http.MethodPut, "/api/pages/"+id+"/fields", fields, sameSite); got.Code != http.StatusOK {
			t.Fatalf("fields of %s: %d %s", id, got.Code, got.Body)
		}
	}
	page := func(title, parent, kind, fields string) string {
		t.Helper()
		n := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"`+title+`","parent":"`+parent+`","kind":"`+kind+`"}`, sameSite))
		addBlocks(t, s, n.ID, "Text.")
		if fields != "" {
			setFields(n.ID, fields)
		}
		return n.ID
	}
	ideas, projects := folder("Ideen", team.ID), folder("Projekte", team.ID)
	start := page("Start", team.ID, "overview", "")
	overview := page("Ideas", ideas, "overview", `{"lists":"here","lists_sort":"status=open, -plus, title"}`)
	page("<b>Queue</b>", ideas, "", `{"category":"tools","by":"AB","plus":["AB","ab","CD"],"status":"open"}`)
	page("Popular", ideas, "", `{"plus":["AB","CD","EF"],"status":"open"}`)
	secret := page("Secret idea", ideas, "", `{"status":"secret"}`)
	page("Plain idea", ideas, "", "")
	tower := page("Tower", projects, "", `{"category":"build","status":"running"}`)
	s.send(http.MethodPut, "/api/objects/"+tower+"/description", `{"description":"A tower of 50 m"}`, sameSite)
	page("Network", team.ID, "", `{"netplan":"underdoc:zzzzzzzzzz"}`)

	sections := func(of string, headers map[string]string) []apiAuto {
		var out []apiAuto
		for _, a := range decode[apiDocument](t, s.getWith("/api/doc/"+of, merged(headers))).Auto {
			if a.Key == autoFields {
				out = append(out, a)
			}
		}
		return out
	}
	// Without lists an overview lists nothing, however many pages with fields lie below it.
	if got := sections(start, nil); len(got) != 0 {
		t.Errorf("a start page without lists: %+v", got)
	}
	got := sections(overview, nil)
	if len(got) != 1 || got[0].Name != "Ideen" {
		t.Fatalf("anna's tables: %+v", got)
	}
	idea := got[0].HTML
	for _, want := range []string{"<th>Page</th><th>Category</th><th>By</th><th>Plus</th><th>Status</th></tr>",
		"&lt;b&gt;Queue&lt;/b&gt;</a></td><td>tools</td><td>AB</td><td>2 (AB, CD)</td><td>open</td>", "Secret idea", "Plain idea"} {
		if !strings.Contains(idea, want) {
			t.Errorf("the table of the ideas lacks %q:\n%s", want, idea)
		}
	}
	// Open first, then by how many back them, then by title; the overview itself is no row.
	at := func(s string) int { return strings.Index(idea, ">"+s+"</a>") }
	if !(at("Popular") >= 0 && at("Popular") < at("&lt;b&gt;Queue&lt;/b&gt;") && at("&lt;b&gt;Queue&lt;/b&gt;") < at("Plain idea") && at("Plain idea") < at("Secret idea")) ||
		strings.Contains(idea, ">Ideas</a>") || strings.Contains(idea, "Network") {
		t.Errorf("the order of the ideas:\n%s", idea)
	}
	// The start page names the folder of the projects.
	setFields(start, `{"lists":"/o/`+projects+`"}`)
	got = sections(start, nil)
	if len(got) != 1 || got[0].Name != "Projekte" || !strings.Contains(got[0].HTML, "<th>Page</th><th>Category</th><th>Description</th><th>Status</th></tr>") ||
		!strings.Contains(got[0].HTML, "<td>A tower of 50 m</td>") || strings.Contains(got[0].HTML, "Queue") {
		t.Errorf("the table of the projects: %+v", got)
	}
	if got := s.send(http.MethodPut, "/api/pages/"+start+"/fields", `{"lists":"Wiki/projekte"}`, sameSite); got.Code != http.StatusBadRequest {
		t.Errorf("lists by a path: %d %s", got.Code, got.Body)
	}

	// Bob may not read the secret idea, nor the folder of the projects.
	s.send(http.MethodGet, "/api/state", "", plain)
	who := decode[apiState](t, s.getWith("/api/state", merged(plain))).User.ID
	for _, target := range []string{secret, projects} {
		if got := s.send(http.MethodPut, "/api/objects/"+target+"/grants", `{"kind":"person","who":"`+who+`","actions":{"read":"deny"}}`, sameSite); got.Code/100 != 2 {
			t.Fatalf("deny bob: %d %s", got.Code, got.Body)
		}
	}
	bobs := sections(overview, plain)
	if len(bobs) != 1 || strings.Contains(bobs[0].HTML, "Secret") || !strings.Contains(bobs[0].HTML, "Queue") || strings.Count(bobs[0].HTML, "<tr><td>") != 3 {
		t.Errorf("bob's tables: %+v", bobs)
	}
	if bobs := sections(start, plain); len(bobs) != 0 {
		t.Errorf("bob's tables of a folder he may not read: %+v", bobs)
	}

	// Many ideas: MCP shows 20 rows and the total.
	many := folder("Viele", ideas)
	for i := range 21 {
		page(fmt.Sprintf("Idee %02d", i), many, "", `{"status":"open"}`)
	}

	// Through MCP: counted, and with automatic the rows.
	session := mcpSession(t, s.http, annasAgent)
	read, _ := call(t, session, "read", map[string]any{"pages": []string{overview}})
	if !strings.Contains(read, "Ideen (4), Viele (21)") {
		t.Errorf("read counts the tables:\n%s", read)
	}
	read, _ = call(t, session, "read", map[string]any{"pages": []string{overview}, "automatic": true})
	if !strings.Contains(read, "### Ideen (automatic)\n| Page | Category | By | Plus | Status |") || !strings.Contains(read, "| tools | AB | 2 (AB, CD) | open |") ||
		!strings.Contains(read, "| Idee 19 underdoc:") || strings.Contains(read, "| Idee 20 ") || !strings.Contains(read, "21 pages in all.") {
		t.Errorf("read with the tables:\n%s", read)
	}
}
