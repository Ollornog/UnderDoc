// SPDX-License-Identifier: MIT

package web

import (
	"encoding/json"
	"net/http"
	"testing"
)

// T-40 through the API: whoever opens a page up to more readers gives its old versions along only when they say so
// ("history": true); by default the new readers see the versions written from then on.
func TestTheHistoryGoesAlongOnlyWhenGiven(t *testing.T) {
	s := withDatabase(t)
	s.getWith("/api/state", plain) // bob has an account
	own := decode[apiNode](t, s.send(http.MethodPost, "/api/collections", `{"title":"Own"}`, sameSite))
	page := func(title string) string {
		t.Helper()
		p := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"`+title+`","parent":"`+own.ID+`"}`, sameSite))
		s.send(http.MethodPost, "/api/pages/"+p.ID+"/blocks", `{"md":"Our lowest price is 7000."}`, sameSite)
		if got := s.send(http.MethodPut, "/api/pages/"+p.ID+"/blocks/b1", `{"md":"Price on request."}`, sameSite).Code; got != http.StatusOK {
			t.Fatalf("edit = %d", got)
		}
		return p.ID
	}
	versionsOfBob := func(id string) int {
		t.Helper()
		var out []apiVersion
		if err := json.Unmarshal(s.getWith("/api/pages/"+id+"/versions", plain).Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return len(out)
	}
	for _, c := range []struct {
		body string
		want int
	}{
		{`{"kind":"person","who":"1002","role":"edit"}`, 0},
		{`{"kind":"person","who":"1002","role":"edit","history":false}`, 0},
		{`{"kind":"person","who":"1002","role":"edit","history":true}`, 2},
	} {
		id := page("Offer")
		if got := s.send(http.MethodPut, "/api/objects/"+id+"/grants", c.body, sameSite).Code; got != http.StatusNoContent {
			t.Fatalf("grant %s = %d", c.body, got)
		}
		if n := versionsOfBob(id); n != c.want {
			t.Errorf("after %s bob reads %d old versions, want %d", c.body, n, c.want)
		}
	}
	// Moved into a place bob edits, with the history given along or not.
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	for history, want := range map[string]int{"false": 0, "true": 2} {
		id := page("Moved")
		if got := s.send(http.MethodPost, "/api/objects/"+id+"/move", `{"parent":"`+team.ID+`","history":`+history+`}`, sameSite).Code; got != http.StatusOK {
			t.Fatalf("move = %d", got)
		}
		if n := versionsOfBob(id); n != want {
			t.Errorf("moved with history %s, bob reads %d old versions, want %d", history, n, want)
		}
		// The inheritance restored, after bob's entry copied by breaking it was taken back.
		id = page("Inherited")
		for _, step := range [][2]string{
			{"/api/objects/" + id + "/move", `{"parent":"` + team.ID + `","history":true}`},
		} {
			if got := s.send(http.MethodPost, step[0], step[1], sameSite).Code; got != http.StatusOK {
				t.Fatalf("%s = %d", step[0], got)
			}
		}
		for _, step := range [][2]string{
			{"/api/objects/" + id + "/inherit", `{"inherit":false}`},
			{"/api/objects/" + id + "/grants", `{"kind":"tenant","who":"","role":""}`},
			{"/api/objects/" + id + "/inherit", `{"inherit":true,"history":` + history + `}`},
		} {
			if got := s.send(http.MethodPut, step[0], step[1], sameSite).Code; got != http.StatusNoContent {
				t.Fatalf("%s %s = %d", step[0], step[1], got)
			}
		}
		if n := versionsOfBob(id); n != want {
			t.Errorf("inheritance restored with history %s, bob reads %d old versions, want %d", history, n, want)
		}
		// A link to comment, then bob given edit with the history: the link's horizon holds unless it gave it too.
		id = page("Linked")
		if got := s.send(http.MethodPost, "/api/objects/"+id+"/links", `{"mode":"comment","history":`+history+`}`, sameSite).Code; got != http.StatusOK && got != http.StatusCreated {
			t.Fatalf("link = %d", got)
		}
		if got := s.send(http.MethodPut, "/api/objects/"+id+"/grants", `{"kind":"person","who":"1002","role":"edit","history":true}`, sameSite).Code; got != http.StatusNoContent {
			t.Fatalf("grant = %d", got)
		}
		if n := versionsOfBob(id); n != want {
			t.Errorf("linked with history %s, bob reads %d old versions, want %d", history, n, want)
		}
	}
}
