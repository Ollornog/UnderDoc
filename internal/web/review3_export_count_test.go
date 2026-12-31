// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"testing"
)

// TestReviewTheExportOfAnotherCountsNoReads: the entry log export of a self-disclosure said how many entries went out,
// and the export holds the person's own reads (the class access). The entry is of the class audit: an administrator
// read it by name, the auditor under a pseudonym, and the count of two exports, less what they read of the person in
// the other classes, was how many pages the person opened in between, outside any release (review of T-201). Now the
// entry of another says the format only; whoever exported reads their own whole.
func TestReviewTheExportOfAnotherCountsNoReads(t *testing.T) {
	s := withDatabase(t)
	for _, h := range []map[string]string{plain, auditorOf} {
		s.send(http.MethodGet, "/api/state", "", h)
	}
	if got := s.send(http.MethodPut, "/api/log/settings", `{"versions":365,"audit":365,"access":90,"accessOn":true,"confirm":true,"case":"de-council"}`, sameSite).Code; got != http.StatusOK {
		t.Fatalf("reads on = %d", got)
	}
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	var pages []string
	for _, title := range []string{"One", "Two", "Three"} {
		pages = append(pages, decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"`+title+`","parent":"`+team.ID+`"}`, sameSite)).ID)
	}
	export := func() {
		t.Helper()
		if got := s.send(http.MethodGet, "/api/log/mine", "", plain).Code; got != http.StatusOK {
			t.Fatalf("bob exports = %d", got)
		}
	}
	export()
	// Bob opens three pages: three reads, nothing else of his that anyone reads.
	for _, id := range pages {
		if got := s.send(http.MethodGet, "/api/doc/"+id, "", plain).Code; got != http.StatusOK {
			t.Fatalf("bob opens = %d", got)
		}
	}
	export()
	// The entry as written names no count: bob, who reads his own whole, reads the format.
	for name, who := range map[string]map[string]string{"the administrator": sameSite, "the auditor": auditorOf, "bob": plain} {
		var details []string
		for _, e := range decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log?limit=500", "", who)) {
			if e.Action == "log export" {
				details = append(details, e.Detail)
			}
		}
		if len(details) != 2 {
			t.Fatalf("%s reads %d exports of bob: %q", name, len(details), details)
		}
		if details[0] != "json" || details[1] != "json" {
			t.Errorf("%s tells the reads of bob between two exports: %q", name, details)
		}
	}
}
