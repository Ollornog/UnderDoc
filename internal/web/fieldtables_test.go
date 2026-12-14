// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// TestIdeaAndProjectTables: a start page of the kind overview lists the pages with fields below its folder, one table
// per folder with the columns that hold a value, every text escaped; MCP counts and shows them. Attack: a page bob may
// not read is in no table, and a folder he may not read gives its table no name.
func TestIdeaAndProjectTables(t *testing.T) {
	s, _ := adminSite(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	folder := func(title string) string {
		return decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"`+title+`","parent":"`+team.ID+`"}`, sameSite)).ID
	}
	page := func(title, parent, kind, fields string) string {
		n := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"`+title+`","parent":"`+parent+`","kind":"`+kind+`"}`, sameSite))
		addBlocks(t, s, n.ID, "Text.")
		if fields != "" {
			if got := s.send(http.MethodPut, "/api/pages/"+n.ID+"/fields", fields, sameSite); got.Code != http.StatusOK {
				t.Fatalf("fields of %s: %d %s", title, got.Code, got.Body)
			}
		}
		return n.ID
	}
	start := page("Start", team.ID, "overview", "")
	ideas, projects := folder("Ideen"), folder("Projekte")
	page("<b>Queue</b>", ideas, "", `{"category":"tools","by":"AB","plus":5,"status":"open"}`)
	secret := page("Secret idea", ideas, "", `{"status":"secret"}`)
	tower := page("Tower", projects, "", `{"category":"build","status":"running"}`)
	s.send(http.MethodPut, "/api/objects/"+tower+"/description", `{"description":"A tower of 50 m"}`, sameSite)
	page("Network", team.ID, "", `{"netplan":"underdoc:zzzzzzzzzz"}`)

	sections := func(headers map[string]string) []apiAuto {
		var out []apiAuto
		for _, a := range decode[apiDocument](t, s.getWith("/api/doc/"+start, merged(headers))).Auto {
			if a.Key == autoFields {
				out = append(out, a)
			}
		}
		return out
	}
	got := sections(nil)
	if len(got) != 2 || got[0].Name != "Ideen" || got[1].Name != "Projekte" {
		t.Fatalf("anna's tables: %+v", got)
	}
	idea, project := got[0].HTML, got[1].HTML
	for _, want := range []string{"<th>Page</th><th>Category</th><th>By</th><th>Plus</th><th>Status</th></tr>", "&lt;b&gt;Queue&lt;/b&gt;</a></td><td>tools</td><td>AB</td><td>5</td><td>open</td>",
		"Secret idea"} {
		if !strings.Contains(idea, want) {
			t.Errorf("the table of the ideas lacks %q:\n%s", want, idea)
		}
	}
	if !strings.Contains(project, "<th>Page</th><th>Category</th><th>Description</th><th>Status</th></tr>") || !strings.Contains(project, "<td>A tower of 50 m</td>") ||
		strings.Contains(project, "Network") {
		t.Errorf("the table of the projects:\n%s", project)
	}

	// Bob may not read the secret idea, nor the folder of the projects.
	s.send(http.MethodGet, "/api/state", "", plain)
	who := decode[apiState](t, s.getWith("/api/state", merged(plain))).User.ID
	for _, target := range []string{secret, projects} {
		if got := s.send(http.MethodPut, "/api/objects/"+target+"/grants", `{"kind":"person","who":"`+who+`","actions":{"read":"deny"}}`, sameSite); got.Code/100 != 2 {
			t.Fatalf("deny bob: %d %s", got.Code, got.Body)
		}
	}
	bobs := sections(plain)
	if len(bobs) != 1 || strings.Contains(bobs[0].HTML, "Secret") || !strings.Contains(bobs[0].HTML, "Queue") {
		t.Errorf("bob's tables: %+v", bobs)
	}

	// Many ideas: MCP shows 20 rows and the total.
	many := folder("Viele")
	for i := range 21 {
		page(fmt.Sprintf("Idee %02d", i), many, "", `{"status":"open"}`)
	}

	// Through MCP: counted, and with automatic the rows.
	session := mcpSession(t, s.http, annasAgent)
	read, _ := call(t, session, "read", map[string]any{"pages": []string{start}})
	if !strings.Contains(read, "Ideen (2), Projekte (1), Viele (21)") {
		t.Errorf("read counts the tables:\n%s", read)
	}
	read, _ = call(t, session, "read", map[string]any{"pages": []string{start}, "automatic": true})
	if !strings.Contains(read, "### Ideen (automatic)\n| Page | Category | By | Plus | Status |") || !strings.Contains(read, "| tools | AB | 5 | open |") ||
		!strings.Contains(read, "| Idee 19 underdoc:") || strings.Contains(read, "| Idee 20 ") || !strings.Contains(read, "21 pages in all.") {
		t.Errorf("read with the tables:\n%s", read)
	}
}
