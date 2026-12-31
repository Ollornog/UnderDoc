// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"slices"
	"testing"
)

// TestReviewCopyingAnExcerptIsNoChange: every POST under /api/pages/ that went through was a change in the log (logged),
// of the class versions, by name for administrators; copying a stretch of a block (excerpt) and asking what a new text
// would take away (lost) change nothing. So a reader who copied from a page stood in the log by name and object, also
// while reads are not logged at all, and outside any release (review of T-201); as the change of that hour it kept a
// real one out of the log. Neither is an entry now, each on a page of its own, since the log keeps one change an hour.
func TestReviewCopyingAnExcerptIsNoChange(t *testing.T) {
	s := withDatabase(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	if got := s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"person","who":"1002","role":"edit"}`, sameSite).Code; got != http.StatusNoContent {
		t.Fatalf("bob may edit = %d", got)
	}
	for _, c := range []struct{ what, body string }{{"excerpt", `{"start":0,"end":5}`}, {"lost", `{"delete":true}`}} {
		page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan `+c.what+`","parent":"`+team.ID+`"}`, sameSite))
		if got := s.send(http.MethodPost, "/api/pages/"+page.ID+"/blocks", `{"md":"Hello world"}`, sameSite).Code; got >= 300 {
			t.Fatalf("anna writes = %d", got)
		}
		if got := s.send(http.MethodPost, "/api/pages/"+page.ID+"/blocks/b1/"+c.what, c.body, plain); got.Code != http.StatusOK {
			t.Fatalf("bob: %s = %d %s", c.what, got.Code, got.Body.String())
		}
		entries := decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log?limit=500", "", sameSite))
		if slices.ContainsFunc(entries, func(e apiEntry) bool { return e.Actor == "1002" && e.Object == page.ID }) {
			t.Errorf("the administrator reads %s of bob on the page as a change: %+v", c.what, entries)
		}
	}
}
