// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/connector"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/module"
)

// newsSite is an instance with the module News on that may fetch feeds from news.example.com alone.
func newsSite(t *testing.T) (*site, *db.DB) {
	t.Helper()
	policy, err := module.ParsePolicy("documents,files,news")
	if err != nil {
		t.Fatal(err)
	}
	targets, err := connector.ParseFeedTargets("news.example.com")
	if err != nil {
		t.Fatal(err)
	}
	return dbSite(t, Options{Modules: policy, FeedTargets: targets})
}

// TestFeedsThroughTheAPI: a person subscribes to a feed the instance may fetch, sees its entries once the server fetched
// it and marks them read; an address the hoster does not allow, or that is no plain web link, is refused before anything
// is kept (T-120, ADR-40).
func TestFeedsThroughTheAPI(t *testing.T) {
	s, database := newsSite(t)
	anna := newClientWith(t, s, gateHeaders)
	anna.get("/api/state")
	for body, want := range map[string]int{
		`{"url":"https://elsewhere.example.org/feed"}`:                                       http.StatusBadRequest,
		`{"url":"https://news.example.com:8443/feed"}`:                                       http.StatusBadRequest,
		`{"url":"javascript:alert(1)"}`:                                                      http.StatusBadRequest,
		`{"url":"https://user:pw@news.example.com/feed"}`:                                    http.StatusBadRequest,
		`{"url":"https://news.example.com/feed","title":"` + strings.Repeat("x", 201) + `"}`: http.StatusBadRequest,
	} {
		if got := anna.post("/api/feeds", body); got.Code != want {
			t.Errorf("%.60s: %d %s", body, got.Code, got.Body.String())
		}
	}
	if subs := decode[[]db.FeedSubscription](t, anna.get("/api/feeds")); len(subs) != 0 {
		t.Fatalf("a refused address was kept: %+v", subs)
	}
	made := anna.post("/api/feeds", `{"url":"https://news.example.com/feed","title":"Mine"}`)
	if made.Code != http.StatusCreated {
		t.Fatalf("%d %s", made.Code, made.Body.String())
	}
	sub := decode[db.FeedSubscription](t, made)
	due, err := database.DueFeeds(inMain(), time.Now(), 10)
	if err != nil || len(due) != 1 {
		t.Fatalf("%+v, %v", due, err)
	}
	if err := database.FeedFetched(inMain(), due[0], []db.FeedItem{{ID: "1", Title: "One", Link: "https://news.example.com/1"}, {ID: "2", Title: "Two"}},
		time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if subs := decode[[]db.FeedSubscription](t, anna.get("/api/feeds")); len(subs) != 1 || subs[0].Unread != 2 || subs[0].Title != "Mine" {
		t.Fatalf("%+v", subs)
	}
	entries := decode[[]db.FeedEntry](t, anna.get("/api/feeds/"+sub.ID+"/entries"))
	if len(entries) != 2 {
		t.Fatalf("%+v", entries)
	}
	if got := anna.post("/api/feeds/"+sub.ID+"/read", `{"entries":["1"]}`); got.Code != http.StatusNoContent {
		t.Fatalf("%d %s", got.Code, got.Body.String())
	}
	if subs := decode[[]db.FeedSubscription](t, anna.get("/api/feeds")); subs[0].Unread != 1 {
		t.Fatalf("%+v", subs)
	}
	if got := anna.post("/api/feeds/"+sub.ID+"/read", `{"entries":["1"],"read":false}`); got.Code != http.StatusNoContent {
		t.Fatal(got.Body.String())
	}
	if subs := decode[[]db.FeedSubscription](t, anna.get("/api/feeds")); subs[0].Unread != 2 {
		t.Fatalf("unread again: %+v", subs)
	}
	if got := anna.post("/api/feeds/"+sub.ID+"/read", `{"all":true}`); got.Code != http.StatusNoContent {
		t.Fatal(got.Body.String())
	}
	if subs := decode[[]db.FeedSubscription](t, anna.get("/api/feeds")); subs[0].Unread != 0 {
		t.Fatalf("all read: %+v", subs)
	}
	if got := anna.do(http.MethodDelete, "/api/feeds/"+sub.ID, "", ""); got.Code != http.StatusNoContent {
		t.Fatalf("%d %s", got.Code, got.Body.String())
	}
	if subs := decode[[]db.FeedSubscription](t, anna.get("/api/feeds")); len(subs) != 0 {
		t.Fatalf("%+v", subs)
	}
}

// TestTheRightsOfFeeds: a subscription is the person's alone: another person, their agent and a visitor without an
// account get none of its doors; an agent of the person reads but subscribes to nothing; with the module off, or on an
// instance without feed targets, nothing is subscribed.
func TestTheRightsOfFeeds(t *testing.T) {
	s, _ := newsSite(t)
	anna := newClientWith(t, s, gateHeaders)
	anna.get("/api/state")
	bob := newClientWith(t, s, listCaller("1002", "bob", "session"))
	bob.get("/api/state")
	sub := decode[db.FeedSubscription](t, anna.post("/api/feeds", `{"url":"https://news.example.com/secret-feed"}`))

	type door struct {
		target, body string
		subscribe    bool
	}
	cases := map[string]door{
		"GET /api/feeds":                {target: "/api/feeds"},
		"POST /api/feeds":               {target: "/api/feeds", body: `{"url":"https://news.example.com/other"}`, subscribe: true},
		"DELETE /api/feeds/{feed}":      {target: "/api/feeds/" + sub.ID},
		"GET /api/feeds/{feed}/entries": {target: "/api/feeds/" + sub.ID + "/entries"},
		"POST /api/feeds/{feed}/read":   {target: "/api/feeds/" + sub.ID + "/read", body: `{"all":true}`},
	}
	var patterns []string
	for _, d := range (&handler{}).newsDoors() {
		patterns = append(patterns, d.pattern)
	}
	if len(patterns) != len(cases) {
		t.Errorf("%d doors, %d cases", len(patterns), len(cases))
	}
	offPolicy, _ := module.ParsePolicy("documents,files,news:off")
	off, _ := dbSite(t, Options{Modules: offPolicy})
	offAnna := newClientWith(t, off, gateHeaders)
	for _, pattern := range patterns {
		c, known := cases[pattern]
		if !known {
			t.Errorf("the door %q has no case of its rights", pattern)
			continue
		}
		method, _, _ := strings.Cut(pattern, " ")
		check := func(who string, client *client, want ...int) {
			t.Helper()
			got := client.do(method, c.target, "application/json", c.body)
			if !slices.Contains(want, got.Code) {
				t.Errorf("%s, %s: %d %s, want %v", who, pattern, got.Code, got.Body.String(), want)
			}
			if strings.Contains(got.Body.String(), "secret-feed") {
				t.Errorf("%s, %s: shows anna's feed: %s", who, pattern, got.Body.String())
			}
		}
		check("with the module off", offAnna, http.StatusNotFound)
		if visitor := s.anonymous(method, c.target, []byte(c.body), nil); visitor.Code < 400 || strings.Contains(visitor.Body.String(), "secret-feed") {
			t.Errorf("a visitor without an account, %s: %d %s", pattern, visitor.Code, visitor.Body.String())
		}
		if c.subscribe {
			check("an agent of anna", newClientWith(t, s, listCaller("1007", "anna", "oauth")), http.StatusForbidden)
			continue
		}
		if pattern == "GET /api/feeds" {
			check("bob", bob, http.StatusOK)
			continue
		}
		check("bob", bob, http.StatusNotFound)
		check("an agent of bob", newClientWith(t, s, listCaller("1002", "bob", "oauth")), http.StatusNotFound)
	}
	if subs := decode[[]db.FeedSubscription](t, anna.get("/api/feeds")); len(subs) != 1 || subs[0].ID != sub.ID {
		t.Fatalf("anna's feed after the refusals: %+v", subs)
	}
	// An agent of anna reads her feeds.
	if got := newClientWith(t, s, listCaller("1007", "anna", "oauth")).get("/api/feeds"); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "secret-feed") {
		t.Errorf("anna's agent: %d %s", got.Code, got.Body.String())
	}
	// Without feed targets the instance fetches nothing, so nobody subscribes.
	policy, _ := module.ParsePolicy("documents,files,news")
	none, _ := dbSite(t, Options{Modules: policy})
	if got := newClientWith(t, none, gateHeaders).post("/api/feeds", `{"url":"https://news.example.com/feed"}`); got.Code != http.StatusBadRequest {
		t.Errorf("without targets: %d %s", got.Code, got.Body.String())
	}
}

// TestTheAddressOfAFeedEntryOpensTheWorkspace: an address of the News module, as a reload finds it, is no 404, also with
// slashes in the entry ID (T-146); any other unknown address stays one.
func TestTheAddressOfAFeedEntryOpensTheWorkspace(t *testing.T) {
	s, _ := newsSite(t)
	anna := newClientWith(t, s, gateHeaders)
	anna.get("/api/state")
	for target, want := range map[string]int{
		"/o/news%3Aabc%2Fhttps%3A%2F%2Fnews.example.com%2Fa%2F%2F1": http.StatusOK,
		"/o/news%3Asubscribe": http.StatusOK,
		"/o/other%3Aabc":      http.StatusNotFound,
	} {
		if got := anna.get(target); got.Code != want {
			t.Errorf("%s: %d, want %d", target, got.Code, want)
		}
	}
}
