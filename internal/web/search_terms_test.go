// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"slices"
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
