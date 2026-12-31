// SPDX-License-Identifier: MIT

package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// TestNoRouteOfAnAgentChangesAReviewedPlace (T-124, the attack round over REST): anna's agent sends every write route
// of the application (web.go, sources.go) at the guide of the reviewed folder, a block of it, the folder, and a loose
// page of its own: with an empty body, with one that takes what it names to a free page, and with one that names the
// folder as where it goes (a new how-to, a move in, a copy). After each the guide is as it was, where it was, the folder
// still reviewed and its human documentation the same; the doors that took a change kept it as a proposal (202). The
// other ways have their own attacks: MCP TestReviewedThroughMCP, TestMovesAcrossAReviewedPlaceWait and
// TestARestoreAndTermsWait (TestEveryWriteToolOfMCPIsReviewed only classes the tools), files and the one-time link
// TestReviewedFiles, Samba internal/share TestSambaInAReviewedPlace, imports internal/transfer
// TestReviewedThroughEveryExport (an agent imports nothing), the database its guard (UD035,
// internal/db TestAgentsFindNoWayAroundTheReview).
func TestNoRouteOfAnAgentChangesAReviewedPlace(t *testing.T) {
	s := withReviewed(t)
	free := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Free","parent":"`+s.team+`","kind":"how-to"}`, sameSite)).ID
	addBlocks(t, s.site, free, "A free step.")
	// The guide as anna reads it, where it lies (in the folder, which is still reviewed), and the human documentation in
	// the folder. The folder itself is structure, which an agent changes at once (ADR-33): its title is not part of it.
	state := func() string {
		s.t.Helper()
		var doc map[string]any
		if err := json.Unmarshal(s.get("/api/doc/"+s.guide).Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		delete(doc, "review")
		delete(doc, "place")
		raw, _ := json.Marshal(doc)
		held, here := s.review(nil, s.guide), s.review(nil, s.folder)
		return fmt.Sprintf("%s\nheld from %s: %v, folder reviewed: %v\nhuman documentation in the folder: %v", raw, held.From, held.Held,
			here.Here, humanBelow(t, s, s.folder))
	}
	before := state()
	agent := merged2(annasAgent, sameSite)
	// The full body takes what it names to the free page; into names the reviewed folder as where it goes, as a new
	// how-to, a copy or a move would.
	into := `{"md":"Into the folder.","title":"Into","parent":"` + s.folder + `","page":"` + s.guide + `","kind":"how-to","to":"` + s.folder + `"}`
	full := `{"md":"Changed by the agent.","title":"Changed","parent":"` + free + `","page":"` + free + `","kind":"reference",` +
		`"tags":["x"],"description":"changed","after":"","reviewed":false,"align":"center","width":"full","template":true,` +
		`"search_terms":["x"],"fields":{"status":"changed"},"blocks":[{"md":"Changed."}]}`
	seen, waited := 0, map[string]bool{}
	for _, file := range []string{"web.go", "sources.go"} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range routePattern.FindAllStringSubmatch(string(source), -1) {
			method, target, _ := strings.Cut(m[1], " ")
			if method == http.MethodGet {
				continue
			}
			seen++
			// A loose page of its own for each route, which the agent may change or delete as it likes: into the folder
			// it goes only as a proposal.
			loose := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Loose","parent":"`+s.team+`","kind":"how-to"}`, sameSite)).ID
			addBlocks(t, s.site, loose, "A loose step.")
			for _, id := range []string{s.guide, s.folder, loose} {
				path := routeWildcard.ReplaceAllStringFunc(target, func(w string) string {
					switch w {
					case "{$}":
						return ""
					case "{block}":
						return s.blocks[1]
					case "{n}", "{version}":
						return "1"
					}
					return id
				})
				bodies := []string{"{}", full, into}
				if id == loose {
					bodies = []string{into}
				}
				for _, body := range bodies {
					got := s.send(method, path, body, agent)
					switch {
					case got.Code != http.StatusAccepted:
					case body == into && id == loose:
						waited[m[1]+" in"] = true
					case body == full:
						waited[m[1]] = true
					case body == into:
						waited[m[1]+" into"] = true
					}
					if now := state(); now != before {
						t.Fatalf("%s %s %s as the agent = %d changed the reviewed place:\n%s\nwas\n%s", method, path, body, got.Code, now, before)
					}
				}
			}
			// The loose page has done its part: left behind, one for each route, they would make the tree that every
			// check of the state reads grow, and with it the time of the round (T-178).
			s.send(http.MethodDelete, "/api/objects/"+loose, "", sameSite)
		}
	}
	if seen < 80 {
		t.Fatalf("only %d write routes found in the sources, the pattern no longer finds them", seen)
	}
	// The round reaches the doors: these took the change the full body names as a proposal (a block to the free page, the
	// guide into the free page's place) or the one into names (a new how-to in the folder, a loose page moved in).
	for _, door := range []string{"PUT /api/pages/{id}/blocks/{block}", "DELETE /api/pages/{id}/blocks/{block}", "PATCH /api/objects/{id}",
		"POST /api/pages/{id}/blocks/{block}/move", "POST /api/objects/{id}/move", "DELETE /api/objects/{id}", "PUT /api/pages/{id}/kind",
		"POST /api/pages into", "POST /api/objects/{id}/move in"} {
		if !waited[door] {
			t.Errorf("%s did not wait as a proposal; these did: %v", door, waited)
		}
	}
}

// humanBelow lists the pages of human documentation below a place in the tree anna sees (/api/state), by ID, kind and
// title: what an agent may not add or take away there without a proposal.
func humanBelow(t *testing.T, s *reviewedSite, place string) []string {
	t.Helper()
	var out []string
	var walk func(nodes []apiNode, in bool)
	walk = func(nodes []apiNode, in bool) {
		for _, n := range nodes {
			if in && n.Kind == "page" && pagekind.ForPeople(n.PageKind) {
				out = append(out, n.ID+" "+n.PageKind+" "+n.Title)
			}
			walk(n.Kids, in || n.ID == place)
		}
	}
	walk(decode[apiState](t, s.get("/api/state")).Collections, false)
	slices.Sort(out)
	return out
}
