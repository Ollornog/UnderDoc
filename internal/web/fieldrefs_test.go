// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// TestCasesOnTheirCustomer: a page that a reference field of other pages names shows them in a section of its own per
// field, the last in the tree first, with their status and description; a data block of pages has a column for each
// reference field and lists every case (T-195, ADR-48). Attack: bob gets no case he may not read, not in the section,
// not in the table, not as a count; the column of a case he reads shows no title of a customer he may not read, only the
// name the case wrote; a field no page holds is an empty column, no note.
func TestCasesOnTheirCustomer(t *testing.T) {
	s, _ := adminSite(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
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
	alpha := page("Alpha pool", team.ID, "")
	hidden := page("Hidden client", team.ID, "")
	customer := func(to, name string) string {
		return `{"status":"open","refs":[{"key":"customer","to":"` + to + `","name":"` + name + `"}]}`
	}
	page("Pump: the seal", team.ID, customer(alpha, "alpha-pool"))
	secret := page("Secret case", team.ID, customer(alpha, "alpha-pool"))
	roof := page("Roof", team.ID, `{"status":"done","refs":[{"key":"customer","to":"`+alpha+`"},{"key":"customer","to":"`+hidden+`","name":"hidden-client"}]}`)
	list := page("All cases", team.ID, "",
		"```data\nsource: pages\nfilter: customer\ncolumns: title, customer, status\nsort: -place\n```",
		"```data\nsource: pages\nfilter: region\ncolumns: title, region\n```")
	s.send(http.MethodGet, "/api/state", "", plain)
	bob := decode[apiState](t, s.getWith("/api/state", merged(plain))).User.ID
	for _, target := range []string{secret, hidden} {
		if got := s.send(http.MethodPut, "/api/objects/"+target+"/grants", `{"kind":"person","who":"`+bob+`","actions":{"read":"deny"}}`, sameSite); got.Code/100 != 2 {
			t.Fatalf("deny bob: %d %s", got.Code, got.Body)
		}
	}

	section := func(headers map[string]string) (string, []string) {
		t.Helper()
		var titles []string
		name := ""
		for _, a := range decode[apiDocument](t, s.getWith("/api/doc/"+alpha, merged(headers))).Auto {
			if a.Key != autoNamed {
				continue
			}
			if a.Field != "customer" || name != "" {
				t.Errorf("a section: %+v", a)
			}
			name = a.Name
			for _, it := range a.Items {
				titles = append(titles, it.Title+" | "+it.Note)
			}
		}
		return name, titles
	}
	name, annas := section(nil)
	if name != "Pages that name this as customer" || !slices.Equal(annas, []string{"Roof | done", "Secret case | open", "Pump: the seal | open"}) {
		t.Errorf("anna's section %q: %q", name, annas)
	}
	if _, bobs := section(plain); !slices.Equal(bobs, []string{"Roof | done", "Pump: the seal | open"}) {
		t.Errorf("bob's section: %q", bobs)
	}
	if name, _ := section(map[string]string{"Accept-Language": "de-DE"}); name != "Seiten, die diese als customer nennen" {
		t.Errorf("in German: %q", name)
	}

	tables := func(headers map[string]string) []string {
		var out []string
		for _, b := range decode[apiDocument](t, s.getWith("/api/doc/"+list, merged(headers))).Blocks[1:] {
			out = append(out, b.HTML)
		}
		return out
	}
	annasTables := tables(nil)
	all := annasTables[0]
	at := func(s string) int { return strings.Index(all, s) }
	if !strings.Contains(all, "<th>title</th><th>customer</th><th>status</th>") || !strings.Contains(all, "3 rows.") ||
		!strings.Contains(all, `href="/o/`+roof+`">Roof</a></td><td>Alpha pool, Hidden client</td><td>done</td>`) ||
		!(at(">Roof<") < at(">Secret case<") && at(">Secret case<") < at(">Pump: the seal<")) || strings.Contains(all, ">Alpha pool</a>") {
		t.Errorf("anna's cases:\n%s", all)
	}
	bobsTables := tables(plain)
	if b := bobsTables[0]; strings.Contains(b, "Secret") || strings.Contains(b, "Hidden client") || !strings.Contains(b, "2 rows.") ||
		!strings.Contains(b, `>Roof</a></td><td>Alpha pool, hidden-client</td>`) {
		t.Errorf("bob's cases:\n%s", b)
	}
	// region: no page holds it, an empty table, no note of a column that is not there.
	if strings.Contains(annasTables[1], "no column") || !strings.Contains(annasTables[1], "<th>region</th>") {
		t.Errorf("a field nobody holds:\n%s", annasTables[1])
	}
}
