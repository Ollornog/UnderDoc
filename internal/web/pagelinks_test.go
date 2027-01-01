// SPDX-License-Identifier: MIT

package web

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// The details of a page of the database name what it links to (T-204): pages by their titles, also those of the folder
// source, and addresses elsewhere. Bob reads the page but not Anna's private one it links to: he learns neither its
// title nor, by a full address of this server, anything under the addresses elsewhere.
func TestThePageDocumentNamesWhatThePageLinksTo(t *testing.T) {
	s := withDatabase(t)
	s.getWith("/api/state", merged(bob))
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	mine := decode[apiNode](t, s.send(http.MethodPost, "/api/collections", `{"title":"Mine"}`, sameSite))
	newPage := func(parent, title string) string {
		return decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"`+title+`","parent":"`+parent+`"}`, sameSite)).ID
	}
	shared, private := newPage(team.ID, "Shared page"), newPage(mine.ID, "Salaries")
	page := newPage(team.ID, "Overview")
	text := "See [this](/o/" + shared + "), underdoc:" + private + " and <https://example.com/o/" + private + ">.\n" +
		"The [manual](https://vendor.example.net/manual) and again https://vendor.example.net/manual.\n" +
		"The folder pages: [plan](/o/plan), [[start]] and [start](https://example.com/o/start).\n" +
		"`https://code.example.net` and ![picture](https://pictures.example.net/a.png)"
	body, _ := json.Marshal(map[string]string{"md": text})
	if got := s.send(http.MethodPost, "/api/pages/"+page+"/blocks", string(body), sameSite); got.Code >= 300 {
		t.Fatalf("the block: %d %s", got.Code, got.Body.String())
	}
	of := func(headers map[string]string) apiDocument {
		return decode[apiDocument](t, s.getWith("/api/doc/"+page, merged(headers)))
	}
	external := []string{"https://vendor.example.net/manual"}
	anna, bobs := of(nil), of(bob)
	if want := []string{"Salaries", "Shared page", "Network plan", "Start page"}; !slices.Equal(anna.Links, want) {
		t.Errorf("Anna's links: %q", anna.Links)
	}
	if want := []string{"Shared page", "Network plan", "Start page"}; !slices.Equal(bobs.Links, want) {
		t.Errorf("Bob's links: %q", bobs.Links)
	}
	for who, doc := range map[string]apiDocument{"Anna": anna, "Bob": bobs} {
		if !slices.Equal(doc.External, external) {
			t.Errorf("%s's addresses elsewhere: %q", who, doc.External)
		}
	}
	if got := s.getWith("/api/doc/"+page, merged(bob)).Body.String(); strings.Contains(got, "Salaries") {
		t.Errorf("Bob learns the title of Anna's page: %s", got)
	}
}
