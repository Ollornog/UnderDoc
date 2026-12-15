// SPDX-License-Identifier: MIT

package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/module"
)

// person is a signed-in person of the gate with the given groups.
func person(login, id, groups string) map[string]string {
	return map[string]string{"Remote-Auth": "session", "Remote-Kind": "user", "Remote-User": login, "Remote-Id": id,
		"Remote-Name": login, "Remote-Email": login + "@example.com", "Remote-Groups": groups, "Sec-Fetch-Site": "same-origin"}
}

func (s *searchSite) seenBy(who map[string]string, q string, opened bool) int {
	s.t.Helper()
	body := string(must(json.Marshal(map[string]any{"q": q, "opened": opened})))
	return s.send(http.MethodPost, "/api/search/seen", body, who).Code
}

func (s *searchSite) learnedFind(q string, who map[string]string) (apiSearchResult, string) {
	s.t.Helper()
	recorder := s.getWith("/api/search?q="+url.QueryEscape(q), who)
	return decode[apiSearchResult](s.t, recorder), recorder.Body.String()
}

func (s *searchSite) related(q string, who map[string]string) ([]string, int) {
	s.t.Helper()
	recorder := s.getWith("/api/search/related?q="+url.QueryEscape(q), who)
	if recorder.Code != http.StatusOK {
		return nil, recorder.Code
	}
	return decode[struct {
		Related []string `json:"related"`
	}](s.t, recorder).Related, recorder.Code
}

// learnedKinds returns what search learned, as kind:a>b.
func (s *searchSite) learnedKinds() []string {
	s.t.Helper()
	list, err := s.db.LearnedList(inMain(), 100)
	if err != nil {
		s.t.Fatal(err)
	}
	var out []string
	for _, l := range list {
		out = append(out, l.Kind+":"+l.A+">"+l.B)
	}
	return out
}

// TestSearchLearningIsNoOracle: three insiders search "falcon", find nothing to open and search "Falke", whose page only
// their group reads, and open it. The synonym is learned and finds the page for an insider, with the hint; for an
// outsider the same search finds nothing and its answer names neither the synonym nor the page. A related search shows
// only to whom it finds something. Agents and whoever hid the module are not learned from; an administrator sees, confirms,
// discards and forgets what was learned; with the module off nothing of it answers (T-25).
func TestSearchLearningIsNoOracle(t *testing.T) {
	s := withSearch(t, meiliEngine(t))
	on := []string{module.Documents, module.Files, module.SearchLearning}
	if err := s.db.SetTenantModules(inMain(), on); err != nil {
		t.Fatal(err)
	}
	team := s.sharedCollection(`{"title":"Filiale"}`, sameSite)
	open := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Kassenbuch","parent":"`+team.ID+`"}`, sameSite))
	addBlocks(t, s.site, open.ID, "Die Kasse der Filiale zählt jeden Abend.")
	insiders := []map[string]string{person("carl", "1003", "editors"), person("dora", "1004", "editors"), person("emil", "1005", "editors")}
	outsider := person("bob", "1002", "")
	for _, who := range append(slices.Clone(insiders), outsider) {
		s.send(http.MethodGet, "/api/state", "", who)
	}
	secret := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Projekt Falke","parent":"`+team.ID+`"}`, sameSite))
	addBlocks(t, s.site, secret.ID, "Falke startet im Frühjahr.")
	s.send(http.MethodPut, "/api/objects/"+secret.ID+"/inherit", `{"inherit":false}`, sameSite)
	s.send(http.MethodPut, "/api/objects/"+secret.ID+"/grants", `{"kind":"tenant","role":""}`, sameSite)
	editors := ""
	for _, g := range decode[struct {
		Groups []apiGroup `json:"groups"`
	}](t, s.get("/api/people")).Groups {
		if g.Name == "editors" {
			editors = g.ID
		}
	}
	if got := s.send(http.MethodPut, "/api/objects/"+secret.ID+"/grants", `{"kind":"group","who":"`+editors+`","role":"read"}`, sameSite).Code; got != http.StatusNoContent {
		t.Fatalf("grant to editors = %d", got)
	}
	s.drain()
	if got, _ := s.learnedFind("Falke", outsider); len(got.Hits) != 0 {
		t.Fatalf("the outsider does not read the page: %+v", got.Hits)
	}

	for _, who := range insiders {
		for _, step := range []struct {
			q      string
			opened bool
		}{{"falcon", false}, {"Falke", true}, {"Kasse", false}, {"Filiale", true}} {
			if code := s.seenBy(who, step.q, step.opened); code != http.StatusNoContent {
				t.Fatalf("seen %q = %d", step.q, code)
			}
		}
	}
	// Three agents doing the same as people would teach nothing: agents (service accounts are agents too) are never learned
	// from, and answered the same.
	for _, id := range []string{"1003", "1004", "1005"} {
		agent := map[string]string{"Remote-Auth": "apikey", "Remote-Kind": "user", "Remote-User": "agent" + id, "Remote-Id": id,
			"Remote-Name": "agent", "Remote-Email": "agent" + id + "@example.com", "Remote-Groups": "editors", "Sec-Fetch-Site": "same-origin"}
		for _, step := range []struct {
			q      string
			opened bool
		}{{"zander", false}, {"Falke", true}} {
			if code := s.seenBy(agent, step.q, step.opened); code != http.StatusNoContent {
				t.Errorf("an agent is answered as anyone: %d", code)
			}
		}
	}
	if got := s.learnedKinds(); slices.ContainsFunc(got, func(k string) bool { return strings.Contains(k, "zander") }) {
		t.Errorf("agents are not learned from: %v", got)
	}

	// The insider: the synonym finds the page, and says so.
	carl := insiders[0]
	got, _ := s.learnedFind("falcon", carl)
	if len(got.Hits) != 1 || got.Hits[0].ID != secret.ID || len(got.Also) != 1 || got.Also[0].Q != "falke" || got.Also[0].Checked {
		t.Fatalf("the learned synonym finds the page for an insider, learned, not checked: %+v %+v", got.Hits, got.Also)
	}
	if recorder := s.getWith("/api/search?exact=1&q=falcon", carl); strings.Contains(strings.ToLower(recorder.Body.String()), "falke") {
		t.Errorf("exact words use no synonym: %s", recorder.Body.String())
	}
	// The outsider: nothing, and nothing that names it.
	got, raw := s.learnedFind("falcon", outsider)
	if len(got.Hits) != 0 || len(got.Also) != 0 || strings.Contains(strings.ToLower(raw), "falke") {
		t.Errorf("the outsider learns nothing of the page or the synonym: %s", raw)
	}
	// The insiders searched falcon, Falke, Kasse and Filiale in one session: all four are related.
	if related, _ := s.related("falcon", outsider); slices.Contains(related, "falke") || !slices.Contains(related, "kasse") {
		t.Errorf("a related search that finds nothing for the outsider is not offered, the others are: %v", related)
	}
	if related, _ := s.related("falcon", carl); !slices.Contains(related, "falke") {
		t.Errorf("the insider is offered it: %v", related)
	}
	if related, _ := s.related("kasse", outsider); slices.Contains(related, "falke") || !slices.Contains(related, "filiale") {
		t.Errorf("from any of them: %v", related)
	}

	// Who hid the module is not learned from, and offered nothing.
	if code := s.send(http.MethodPost, "/account/modules", url.Values{"hide": {module.SearchLearning}}.Encode(),
		mergedForm(outsider)).Code; code != http.StatusOK {
		t.Fatalf("hide = %d", code)
	}
	// The outsider and two insiders search alike: had the outsider counted, three people would have taught it.
	for _, who := range []map[string]string{outsider, insiders[1], insiders[2]} {
		s.seenBy(who, "barsch", false)
		s.seenBy(who, "Kassenbuch", true)
	}
	if got := s.learnedKinds(); slices.ContainsFunc(got, func(k string) bool { return strings.Contains(k, "barsch") }) {
		t.Errorf("whoever hid search learning is not learned from: %v", got)
	}
	if related, _ := s.related("kasse", outsider); len(related) != 0 {
		t.Errorf("nor offered anything: %v", related)
	}

	// The administrator sees what was learned, never who; outsiders do not see the page at all.
	page := s.getWith("/admin/search", gateHeaders)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "falcon → falke") || !strings.Contains(page.Body.String(), "learned, not checked") {
		t.Fatalf("the administrator sees the synonym: %d %s", page.Code, page.Body.String())
	}
	shown := withoutAssetVersions(page.Body.String())
	for _, login := range []string{"carl", "dora", "emil", "1003"} {
		if strings.Contains(shown, login) {
			t.Errorf("the page names nobody: %s", login)
		}
	}
	if code := s.getWith("/admin/search", carl).Code; code != http.StatusNotFound {
		t.Errorf("only administrators see it: %d", code)
	}
	admin := mergedForm(gateHeaders)
	if code := s.send(http.MethodPost, "/admin/search", url.Values{"action": {"confirm"}, "kind": {"synonym"}, "a": {"falcon"}, "b": {"falke"}}.Encode(), admin).Code; code != http.StatusOK {
		t.Fatalf("confirm = %d", code)
	}
	if got, _ := s.learnedFind("falcon", carl); len(got.Also) != 1 || !got.Also[0].Checked {
		t.Errorf("a confirmed synonym is checked: %+v", got.Also)
	}
	if code := s.send(http.MethodPost, "/admin/search", url.Values{"action": {"discard"}, "kind": {"synonym"}, "a": {"falcon"}, "b": {"falke"}}.Encode(), admin).Code; code != http.StatusOK {
		t.Fatalf("discard = %d", code)
	}
	if got, _ := s.learnedFind("falcon", carl); len(got.Hits) != 0 || len(got.Also) != 0 {
		t.Errorf("a discarded synonym is out of effect: %+v %+v", got.Hits, got.Also)
	}
	if code := s.send(http.MethodPost, "/admin/search", url.Values{"action": {"discard"}, "kind": {"synonym"}, "a": {"falcon"}, "b": {"falke"}}.Encode(), mergedForm(carl)).Code; code != http.StatusNotFound {
		t.Errorf("only administrators change it: %d", code)
	}

	// Off: nothing answers, nothing is applied.
	if err := s.db.SetTenantModules(inMain(), []string{module.Documents, module.Files}); err != nil {
		t.Fatal(err)
	}
	if code := s.seenBy(carl, "kasse", false); code != http.StatusNotFound {
		t.Errorf("off, the address is gone: %d", code)
	}
	if _, code := s.related("kasse", carl); code != http.StatusNotFound {
		t.Errorf("off, no related searches: %d", code)
	}
	if code := s.getWith("/admin/search", gateHeaders).Code; code != http.StatusNotFound {
		t.Errorf("off, no page: %d", code)
	}
	if err := s.db.SetTenantModules(inMain(), on); err != nil {
		t.Fatal(err)
	}
	if code := s.send(http.MethodPost, "/admin/search", url.Values{"action": {"forget"}}.Encode(), admin).Code; code != http.StatusOK {
		t.Fatalf("forget = %d", code)
	}
	if related, _ := s.related("falcon", carl); len(related) != 0 {
		t.Errorf("forgotten is forgotten: %v", related)
	}
}

// assetVersion is the version of the release in the URL of an asset (/assets/app/theme.js?v=1c2651003392).
var assetVersion = regexp.MustCompile(`(/assets/[^"'?\s]+)\?v=[0-9a-f]+`)

// withoutAssetVersions takes the versions of the assets out of a page: a hash of the release, which may hold the digits
// of an account's ID by chance (B-16), and nothing a person wrote. Everything else of the page stays as it is.
func withoutAssetVersions(page string) string {
	return assetVersion.ReplaceAllString(page, "$1")
}

// TestWithoutAssetVersionsKeepsWhatNamesSomeone: the hash goes, an ID anywhere else in the page stays, also in an
// attribute or in a link that is no asset (B-16).
func TestWithoutAssetVersionsKeepsWhatNamesSomeone(t *testing.T) {
	page := `<link rel="stylesheet" href="/assets/c22/css/c22-underdoc.css?v=1c2651003392"><script src="/assets/app/theme.js?v=1c2651003392"></script>`
	if got := withoutAssetVersions(page); strings.Contains(got, "1003") || !strings.Contains(got, `src="/assets/app/theme.js"`) {
		t.Errorf("the versions of the assets stay: %s", got)
	}
	for _, named := range []string{`<td>1003</td>`, `<a href="/admin/accounts?v=1003">`, `<tr data-account="1003">`, `<a href="/assets/app/theme.js?v=1c26">1003</a>`,
		`<a href="/assets/app/theme.js?v=1c26&amp;for=1003">`} {
		if got := withoutAssetVersions(page + named); !strings.Contains(got, "1003") {
			t.Errorf("an ID outside the version of an asset went: %s", named)
		}
	}
}

// mergedForm sends a form of a person, from this application.
func mergedForm(who map[string]string) map[string]string {
	out := map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Sec-Fetch-Site": "same-origin"}
	for k, v := range who {
		out[k] = v
	}
	return out
}
