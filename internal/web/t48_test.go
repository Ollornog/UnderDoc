// SPDX-License-Identifier: MIT

package web

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
)

// T-48 through the API: whoever puts a person or a group into a group gives the old versions of what the group reads
// along only when they say so ("history": true); by default the new readers see the versions written from then on.
func TestJoiningAGroupGivesTheHistoryOnlyWhenAsked(t *testing.T) {
	s := withDatabase(t)
	s.getWith("/api/state", plain) // bob has an account
	own := decode[apiNode](t, s.send(http.MethodPost, "/api/collections", `{"title":"Own"}`, sameSite))
	for i, c := range []struct {
		path, body string
		want       int
	}{
		{"members/1002", `{"member":true}`, 0},
		{"members/1002", `{"member":true,"history":false}`, 0},
		{"members/1002", `{"member":true,"history":true}`, 2},
		{"groups/<inner>", `{"member":true}`, 0},
		{"groups/<inner>", `{"member":true,"history":true}`, 2},
	} {
		n := strconv.Itoa(i)
		p := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Offer","parent":"`+own.ID+`"}`, sameSite))
		s.send(http.MethodPost, "/api/pages/"+p.ID+"/blocks", `{"md":"Our lowest price is 7000."}`, sameSite)
		if got := s.send(http.MethodPut, "/api/pages/"+p.ID+"/blocks/b1", `{"md":"Price on request."}`, sameSite).Code; got != http.StatusOK {
			t.Fatalf("edit = %d", got)
		}
		group := decode[apiGroup](t, s.send(http.MethodPost, "/api/groups", `{"name":"Readers `+n+`"}`, sameSite))
		inner := decode[apiGroup](t, s.send(http.MethodPost, "/api/groups", `{"name":"Inner `+n+`"}`, sameSite))
		if got := s.send(http.MethodPut, "/api/groups/"+inner.ID+"/members/1002", `{"member":true}`, sameSite).Code; got != http.StatusNoContent {
			t.Fatalf("bob into inner = %d", got)
		}
		// Given to the group with the history: nobody joined yet, nothing is held back.
		if got := s.send(http.MethodPut, "/api/objects/"+p.ID+"/grants", `{"kind":"group","who":"`+group.ID+`","role":"edit","history":true}`, sameSite).Code; got != http.StatusNoContent {
			t.Fatalf("grant = %d", got)
		}
		path := "/api/groups/" + group.ID + "/" + c.path
		if c.path == "groups/<inner>" {
			path = "/api/groups/" + group.ID + "/groups/" + inner.ID
		}
		if got := s.send(http.MethodPut, path, c.body, sameSite).Code; got != http.StatusNoContent {
			t.Fatalf("%s %s = %d", path, c.body, got)
		}
		var out []apiVersion
		if err := json.Unmarshal(s.getWith("/api/pages/"+p.ID+"/versions", plain).Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if len(out) != c.want {
			t.Errorf("after %s %s bob reads %d old versions, want %d", c.path, c.body, len(out), c.want)
		}
	}
}
