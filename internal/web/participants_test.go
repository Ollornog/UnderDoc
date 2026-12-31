// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// TestCasesOfAPerson: the page of a person shows the cases that name its short name or link it, in a section of its
// own with a sentence that names the short name, the last in the tree first, each with its status and description, in
// the language of the reader (T-200). Attack: bob gets no case he may not read, not as a row and not as a count; the
// participation stays when the settings save the fields without it.
func TestCasesOfAPerson(t *testing.T) {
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
	person := page("Anna Beispiel", team.ID, "")
	cases := page("Cases", team.ID, "")
	page("Pump", cases, `{"status":"done"}`, "ABCD changed the seal.")
	secret := page("Secret", cases, `{"status":"open"}`, "ABCD.")
	page("Door", cases, "", "For [Anna](/o/"+person+").")
	page("Word part", cases, "", "XABCD and ÄABCD.")
	if got := s.send(http.MethodPut, "/api/pages/"+person+"/fields", `{"participants":{"code":"ABCD","cases":"underdoc:`+cases+`","depth":1}}`, sameSite); got.Code != http.StatusOK {
		t.Fatalf("the participation: %d %s", got.Code, got.Body)
	}
	// The settings save the fields without it.
	if got := s.send(http.MethodPut, "/api/pages/"+person+"/fields", `{"status":"active","search_terms":[]}`, sameSite); got.Code != http.StatusOK ||
		!strings.Contains(got.Body.String(), `"participants":{"code":"ABCD"`) {
		t.Fatalf("saved without it: %d %s", got.Code, got.Body)
	}
	s.send(http.MethodGet, "/api/state", "", plain)
	bob := decode[apiState](t, s.getWith("/api/state", merged(plain))).User.ID
	if got := s.send(http.MethodPut, "/api/objects/"+secret+"/grants", `{"kind":"person","who":"`+bob+`","actions":{"read":"deny"}}`, sameSite); got.Code/100 != 2 {
		t.Fatalf("deny bob: %d %s", got.Code, got.Body)
	}
	section := func(headers map[string]string) (string, string, []string) {
		t.Helper()
		var name, intro string
		var titles []string
		for _, a := range decode[apiDocument](t, s.getWith("/api/doc/"+person, merged(headers))).Auto {
			if a.Key != autoParticipants {
				continue
			}
			name, intro = a.Name, a.Intro
			for _, it := range a.Items {
				titles = append(titles, it.Title+" | "+it.Note)
			}
		}
		return name, intro, titles
	}
	name, intro, annas := section(nil)
	if name != "Cases with participation" || intro != "Case pages that name the short name ABCD or link this page." ||
		!slices.Equal(annas, []string{"Door | ", "Secret | open", "Pump | done"}) {
		t.Errorf("anna's section %q %q: %q", name, intro, annas)
	}
	if _, _, bobs := section(plain); !slices.Equal(bobs, []string{"Door | ", "Pump | done"}) {
		t.Errorf("bob's section: %q", bobs)
	}
	if name, intro, _ := section(map[string]string{"Accept-Language": "de-DE"}); name != "Vorgänge mit Beteiligung" ||
		intro != "Vorgangsseiten, die das Kürzel ABCD nennen oder diese Seite verlinken." {
		t.Errorf("in German: %q %q", name, intro)
	}
	// A page without a case shows no section.
	if _, _, none := section(nil); len(none) == 0 {
		t.Fatal("no cases")
	}
	other := page("Erik Gast", team.ID, `{"participants":{"code":"EFGH","cases":"underdoc:`+cases+`","depth":1}}`)
	for _, a := range decode[apiDocument](t, s.getWith("/api/doc/"+other, merged(nil))).Auto {
		if a.Key == autoParticipants {
			t.Errorf("a person without cases: %+v", a)
		}
	}
}
