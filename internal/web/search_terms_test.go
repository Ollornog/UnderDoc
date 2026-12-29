// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/search"
	"github.com/Ollornog/UnderDoc/internal/search/opensearch"
	"github.com/Ollornog/UnderDoc/internal/search/searchtest"
)

// TestSearchTermsOfAnAgent (T-63): an agent that writes a page names spellings and abbreviations, and each search
// service finds the page by them; the front matter shows them, and who may not read the page finds nothing.
func TestSearchTermsOfAnAgent(t *testing.T) {
	engines := map[string]func(t *testing.T) search.Engine{
		"meilisearch": meiliEngine,
		"opensearch": func(t *testing.T) search.Engine {
			return opensearch.New(searchtest.URL(t, searchtest.EnvOpenSearch), "", "", searchtest.Prefix())
		},
	}
	for name, engine := range engines {
		t.Run(name, func(t *testing.T) {
			s := withSearch(t, engine(t))
			s.send(http.MethodGet, "/api/state", "", plain)
			team := s.sharedCollection(`{"title":"Team"}`, sameSite)
			page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Kassensystem","parent":"`+team.ID+`"}`, sameSite)).ID
			addBlocks(t, s.site, page, "# Start\n\nSo startet die Anlage.")
			// A word that shares no part with the page: a search service may find "Registrierkasse" by the title alone.
			s.drain()
			if ids := foundByTerm(t, s.site, "Thekenrechner", sameSite); len(ids) != 0 {
				t.Fatalf("before any term: found %q", ids)
			}
			session := mcpSession(t, s.http, annasAgent)
			got, failed := call(t, session, "set_front_matter", map[string]any{"page": page, "search_terms": []string{"POS", "Thekenrechner", "K-42"}})
			if failed || !strings.Contains(got, "search terms") {
				t.Fatalf("set_front_matter: %s", got)
			}
			s.drain()
			for _, query := range []string{"POS", "Thekenrechner", "K-42", "Thekenrechnr"} {
				if ids := foundByTerm(t, s.site, query, sameSite); !slices.Equal(ids, []string{page}) {
					t.Errorf("%s: found %q", query, ids)
				}
			}
			if ids := foundByTerm(t, s.site, "POS", bob); len(ids) != 1 {
				t.Errorf("bob reads Team and finds it too: %q", ids)
			}
			if got, failed := call(t, session, "read", map[string]any{"pages": []string{"underdoc:" + page}}); failed || !strings.Contains(got, "search_terms:") || !strings.Contains(got, "Thekenrechner") {
				t.Errorf("the front matter: %s", got)
			}
			// Other fields, set as a whole, keep the terms; both at once take both.
			if got, failed := call(t, session, "set_front_matter", map[string]any{"page": page, "fields": map[string]any{"status": "open"}}); failed {
				t.Fatalf("fields: %s", got)
			}
			s.drain()
			if ids := foundByTerm(t, s.site, "Thekenrechner", sameSite); !slices.Equal(ids, []string{page}) {
				t.Errorf("after the fields: found %q", ids)
			}
			if got, failed := call(t, session, "set_front_matter", map[string]any{"page": page, "fields": map[string]any{"status": "done"}, "search_terms": []string{"Bondrucker"}}); failed {
				t.Fatalf("both: %s", got)
			}
			s.drain()
			f, err := s.db.PageFields(inMain(), page, accountOf(t, s.site))
			if err != nil || f.Status != "done" || !slices.Equal(f.SearchTerms, []string{"Bondrucker"}) {
				t.Errorf("both at once: %+v %v", f, err)
			}
			if ids := foundByTerm(t, s.site, "Thekenrechner", sameSite); len(ids) != 0 {
				t.Errorf("the old term: found %q", ids)
			}
			if ids := foundByTerm(t, s.site, "Bondrucker", sameSite); !slices.Equal(ids, []string{page}) {
				t.Errorf("the new term: found %q", ids)
			}
		})
	}
}

// TestSearchTermsWithoutASearchService (T-63): the title search finds a page by its terms too.
func TestSearchTermsWithoutASearchService(t *testing.T) {
	s, database := dbSite(t, Options{})
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Kassensystem","parent":"`+team.ID+`"}`, sameSite)).ID
	if _, err := database.SetSearchTerms(inMain(), page, accountOf(t, s), []string{"POS"}); err != nil {
		t.Fatal(err)
	}
	if ids := foundByTerm(t, s, "pos", sameSite); !slices.Equal(ids, []string{page}) {
		t.Errorf("found %q", ids)
	}
}

// foundByTerm are the objects the search over the API names.
func foundByTerm(t *testing.T, s *site, query string, headers map[string]string) []string {
	t.Helper()
	out := []string{}
	for _, h := range decode[apiSearchResult](t, s.getWith("/api/search?q="+query, merged(headers))).Hits {
		out = append(out, h.ID)
	}
	return out
}

// accountOf is the account of the requests without headers.
func accountOf(t *testing.T, s *site) string {
	t.Helper()
	return decode[struct{ User struct{ ID string } }](t, s.get("/api/state")).User.ID
}

// TestSearchTermsOfAReviewedPage (T-63, T-35): no door of an agent changes the terms of a page in a reviewed place: it
// refuses, or the change waits as a proposal.
func TestSearchTermsOfAReviewedPage(t *testing.T) {
	s, database := dbSite(t, Options{})
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Restore","parent":"`+team.ID+`"}`, sameSite)).ID
	me := accountOf(t, s)
	if _, err := database.SetSearchTerms(inMain(), page, me, []string{"keep"}); err != nil {
		t.Fatal(err)
	}
	if got := s.send(http.MethodPut, "/api/objects/"+team.ID+"/reviewed", `{"reviewed":true}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("switching the mode = %d %s", got.Code, got.Body)
	}
	unchanged := func(door string) {
		t.Helper()
		f, err := database.PageFields(inMain(), page, me)
		if err != nil || !slices.Equal(f.SearchTerms, []string{"keep"}) || f.Status != "" {
			t.Errorf("%s: the page was changed: %+v %v", door, f, err)
		}
	}
	session := mcpSession(t, s.http, annasAgent)
	if got, failed := call(t, session, "set_front_matter", map[string]any{"page": page, "search_terms": []string{"agent"}}); failed || !strings.Contains(got, "Proposed, not saved: search terms") {
		t.Errorf("the terms alone wait as a proposal (T-124): %v %s", failed, got)
	}
	unchanged("set_front_matter with search_terms")
	for door, args := range map[string]map[string]any{
		"set_front_matter with the terms among the fields": {"page": page, "fields": map[string]any{"search_terms": []string{"agent"}}},
		"set_front_matter with fields and terms":           {"page": page, "fields": map[string]any{"status": "done"}, "search_terms": []string{"agent"}},
	} {
		if got, failed := call(t, session, "set_front_matter", args); failed || !strings.Contains(got, "Proposed, not saved: fields") {
			t.Errorf("%s: it waits as a proposal: %v %s", door, failed, got)
		}
		unchanged(door)
	}
	read, _ := call(t, session, "read", map[string]any{"pages": []string{"underdoc:" + page}})
	_, version, _ := strings.Cut(read, "version: ")
	version, _, _ = strings.Cut(version, " ")
	base, err := strconv.Atoi(version)
	if err != nil {
		t.Fatalf("read: %s", read)
	}
	call(t, session, "write", map[string]any{"page": "underdoc:" + page, "base": base, "markdown": "---\nsearch_terms: [agent]\n---\n\nNew text."})
	unchanged("write with a front matter")
	// The browser API as an agent: the fields wait, and an import is closed to agents.
	over := merged2(annasAgent, sameSite)
	if got := s.send(http.MethodPut, "/api/pages/"+page+"/fields", `{"search_terms":["agent"]}`, over); got.Code != http.StatusAccepted {
		t.Errorf("PUT fields by an agent = %d %s", got.Code, got.Body)
	}
	unchanged("PUT /api/pages/{id}/fields")
	if got := s.send(http.MethodPost, "/api/objects/"+team.ID+"/import-zip", "", over); got.Code != http.StatusForbidden {
		t.Errorf("import-zip by an agent = %d %s", got.Code, got.Body)
	}
	unchanged("import-zip")
	// What waits carries the terms, so the person sees them and gets them only by accepting.
	var waiting []apiProposal
	for _, p := range decode[[]apiProposal](t, s.get("/api/objects/"+page+"/proposals")) {
		if p.Op == "fields" {
			waiting = append(waiting, p)
		}
	}
	if len(waiting) != 1 || !strings.Contains(waiting[0].Value, `"agent"`) {
		t.Fatalf("waiting = %+v", waiting)
	}
	got := s.send(http.MethodPost, fmt.Sprintf("/api/proposals/%d/accept", waiting[0].ID), fmt.Sprintf(`{"version":%d}`, waiting[0].Version), sameSite)
	if f, err := database.PageFields(inMain(), page, me); got.Code >= 300 || err != nil || !slices.Equal(f.SearchTerms, []string{"agent"}) {
		t.Errorf("accepted by a person = %d %s, the page has %+v %v", got.Code, got.Body, f, err)
	}
}
