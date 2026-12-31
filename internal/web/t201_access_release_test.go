// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// annaAudits is anna, the administrator, with the role of the auditor in the gate too.
var annaAudits = merged2(gateHeaders, map[string]string{"Remote-Groups": "ops,underdoc-admin,underdoc-audit", "Sec-Fetch-Site": "same-origin"})

// TestTheReadsOfOthersShowOnlyWithinARelease: through the API the auditor reads who read what only within a release a
// second person decided, by name; without one not at all, by no filter, on no page and in no self-disclosure, and an
// administrator who is the auditor too ties no pseudonym to a person by the versions of the same page, as there is
// none (T-201, the case of the finding). The other classes stay as they were.
func TestTheReadsOfOthersShowOnlyWithinARelease(t *testing.T) {
	s := withDatabase(t)
	for _, h := range []map[string]string{plain, auditorOf, annaAudits} {
		s.send(http.MethodGet, "/api/state", "", h)
	}
	if me := decode[apiState](t, s.send(http.MethodGet, "/api/state", "", annaAudits)).User; !me.Admin || !me.Auditor {
		t.Fatalf("anna is administrator and auditor: %+v", me)
	}
	if got := s.send(http.MethodPut, "/api/log/settings", `{"versions":365,"audit":365,"access":90,"accessOn":true,"confirm":true,"case":"de-council"}`, sameSite).Code; got != http.StatusOK {
		t.Fatalf("reads on = %d", got)
	}
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`, sameSite))
	s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"person","who":"1002","role":"manage"}`, sameSite)
	// Bob opens the page and changes it: the opening is the class access, the change the class versions, by name.
	if got := s.send(http.MethodGet, "/api/doc/"+page.ID, "", plain).Code; got != http.StatusOK {
		t.Fatalf("bob opens = %d", got)
	}
	if got := s.send(http.MethodPost, "/api/pages/"+page.ID+"/blocks", `{"md":"bob was here"}`, plain).Code; got >= 300 {
		t.Fatalf("bob changes = %d", got)
	}
	opened := func(e apiEntry) bool {
		return e.Action == "open" && e.Object == page.ID && e.Actor != "1007" && e.Actor != "1044"
	}
	paths := []string{"/api/log?limit=500", "/api/log?object=" + page.ID, "/api/log?actor=1002&reason=a+complaint", "/api/log?actor=bob&reason=a+complaint"}
	read := func(who map[string]string, path string) []apiEntry {
		t.Helper()
		res := s.send(http.MethodGet, path, "", who)
		if res.Code != http.StatusOK {
			t.Fatalf("%s = %d %s", path, res.Code, res.Body.String())
		}
		return decode[[]apiEntry](t, res)
	}
	for name, who := range map[string]map[string]string{"vera, the auditor": auditorOf, "anna, administrator and auditor": annaAudits} {
		for _, path := range paths {
			got := read(who, path)
			if slices.ContainsFunc(got, opened) {
				t.Errorf("without a release %s reads that bob opened the page with %s: %+v", name, path, got)
			}
		}
		// Page by page, one entry each: every page holds an entry, none an opening of bob.
		whole := read(who, "/api/log?limit=500")
		for k := 1; k < len(whole); k++ {
			got := read(who, "/api/log?limit=1&before="+strconv.FormatInt(whole[k-1].ID, 10))
			if len(got) != 1 || got[0].ID != whole[k].ID {
				t.Errorf("%s, the page before %d: %+v, want entry %d", name, whole[k-1].ID, got, whole[k].ID)
			}
		}
		// Neither in the self-disclosure.
		mine := decode[apiDisclosure](t, s.send(http.MethodGet, "/api/log/mine?format=json", "", who))
		if slices.ContainsFunc(mine.Entries, func(e apiDisclosed) bool { return e.Class == "access" && e.By != "you" }) {
			t.Errorf("the self-disclosure of %s holds a read of another: %+v", name, mine.Entries)
		}
		if csv := s.send(http.MethodGet, "/api/log/mine?format=csv", "", who).Body.String(); strings.Contains(csv, ",access,open,someone else,") {
			t.Errorf("the self-disclosure of %s as CSV holds a read of another: %s", name, csv)
		}
	}
	// The case of the finding: anna reads the change of bob by name and no entry under a pseudonym, by no filter.
	all := read(annaAudits, "/api/log?object="+page.ID)
	if !slices.ContainsFunc(all, func(e apiEntry) bool { return e.Action == "change" && e.Actor == "1002" && e.Pseudonym == "" }) {
		t.Errorf("anna reads the change of bob: %+v", all)
	}
	for _, path := range paths {
		for _, e := range read(annaAudits, path) {
			if e.Pseudonym != "" || strings.HasPrefix(e.Actor, "p-") {
				t.Errorf("anna, administrator and auditor, reads a pseudonym with %s: %+v", path, e)
			}
		}
	}
	// Vera reads the change under the pseudonym of bob, as before.
	pseudonym := ""
	for _, e := range read(auditorOf, "/api/log?object="+page.ID) {
		if e.Action == "change" && e.Object == page.ID && strings.HasPrefix(e.Pseudonym, "p-") {
			pseudonym = e.Pseudonym
		}
	}
	if pseudonym == "" {
		t.Fatal("vera reads the change of bob under no pseudonym")
	}
	if got := read(auditorOf, "/api/log?actor="+pseudonym+"&reason=a+complaint"); slices.ContainsFunc(got, opened) {
		t.Errorf("vera by the pseudonym of bob meets his reads: %+v", got)
	}

	// Anna asks for the page, vera releases: anna reads that bob opened it, by name; vera reads nothing of it.
	now := time.Now().UTC()
	body := `{"reason":"a complaint, case 7","since":"` + now.Add(-time.Hour).Format(time.RFC3339) + `","until":"` + now.Add(time.Hour).Format(time.RFC3339) +
		`","object":"` + page.ID + `"}`
	asked := s.send(http.MethodPost, "/api/log/releases", body, annaAudits)
	if asked.Code != http.StatusCreated {
		t.Fatalf("anna asks = %d %s", asked.Code, asked.Body.String())
	}
	id := strconv.FormatInt(decode[map[string]int64](t, asked)["id"], 10)
	if slices.ContainsFunc(read(annaAudits, "/api/log?limit=500"), opened) {
		t.Error("asked, not released, anna reads that bob opened the page")
	}
	if got := s.send(http.MethodPost, "/api/log/releases/"+id+"/release", "", auditorOf).Code; got != http.StatusNoContent {
		t.Fatalf("vera releases = %d", got)
	}
	for _, path := range paths[:3] {
		got := read(annaAudits, path)
		if !slices.ContainsFunc(got, func(e apiEntry) bool { return opened(e) && e.Actor == "1002" && e.Pseudonym == "" && !e.Masked }) {
			t.Errorf("released, anna reads with %s that bob opened the page: %+v", path, got)
		}
	}
	if slices.ContainsFunc(read(auditorOf, "/api/log?limit=500"), opened) {
		t.Error("vera reads by the release of anna")
	}
	if got := s.send(http.MethodPost, "/api/log/releases/"+id+"/withdraw", "", annaAudits).Code; got != http.StatusNoContent {
		t.Fatalf("anna withdraws = %d", got)
	}
	if slices.ContainsFunc(read(annaAudits, "/api/log?limit=500"), opened) {
		t.Error("withdrawn, anna reads that bob opened the page")
	}
}
