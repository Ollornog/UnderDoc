// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// Reviewed places (T-35): a person switches the mode in the browser; the changes of agents to human documentation wait
// as proposals, through every door, and a person accepts or drops them.

type reviewedSite struct {
	*site
	team, folder, guide string
	blocks              []string
}

func withReviewed(t *testing.T) *reviewedSite {
	t.Helper()
	return reviewedOn(t, withDatabase(t))
}

// reviewedOn sets the team, the reviewed folder Guides and its how-to Restore up on a site with a database.
func reviewedOn(t *testing.T, on *site) *reviewedSite {
	t.Helper()
	s := &reviewedSite{site: on}
	s.getWith("/api/state", plain)
	s.team = s.sharedCollection(`{"title":"Team"}`, sameSite).ID
	s.folder = decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"Guides","parent":"`+s.team+`"}`, sameSite)).ID
	s.guide = decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Restore","parent":"`+s.folder+`","kind":"how-to"}`, sameSite)).ID
	s.blocks = addBlocks(t, s.site, s.guide, "This guide brings files back.", "1. Open the backup.")
	if got := s.send(http.MethodPut, "/api/objects/"+s.folder+"/reviewed", `{"reviewed":true}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("anna switches the folder = %d %s", got.Code, got.Body.String())
	}
	return s
}

func (s *reviewedSite) review(headers map[string]string, id string) apiReview {
	s.t.Helper()
	return decode[apiReview](s.t, s.getWith("/api/objects/"+id+"/reviewed", merged(headers)))
}

// TestReviewedSwitch: only who manages the place switches it, in the browser; an agent, a key, an app password, bob
// and another site never.
func TestReviewedSwitch(t *testing.T) {
	s := withReviewed(t)
	if r := s.review(nil, s.guide); !r.Held || r.Here || r.From != s.folder || r.FromTitle != "Guides" {
		t.Errorf("the page holds the mode of its folder: %+v", r)
	}
	if r := s.review(nil, s.folder); !r.Here || !r.MaySet {
		t.Errorf("anna may switch the folder: %+v", r)
	}
	for name, c := range map[string]struct {
		headers map[string]string
		want    int
	}{
		"anna's agent":      {merged2(annasAgent, sameSite), http.StatusForbidden},
		"anna's key":        {map[string]string{"Remote-Auth": "apikey", "Sec-Fetch-Site": "same-origin"}, http.StatusForbidden},
		"an app password":   {map[string]string{"Remote-Auth": "app-password", "Sec-Fetch-Site": "same-origin"}, http.StatusForbidden},
		"bob":               {plain, http.StatusNotFound},
		"from another site": {map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
	} {
		got := s.send(http.MethodPut, "/api/objects/"+s.folder+"/reviewed", `{"reviewed":false}`, c.headers)
		if got.Code != c.want && !(name == "bob" && got.Code == http.StatusForbidden) {
			t.Errorf("%s switches = %d %s", name, got.Code, got.Body.String())
		}
	}
	if got := s.send(http.MethodPut, "/api/objects/"+s.guide+"/reviewed", `{"reviewed":true}`, sameSite); got.Code != http.StatusUnprocessableEntity && got.Code != http.StatusConflict && got.Code != http.StatusBadRequest {
		t.Errorf("a page is switched = %d %s", got.Code, got.Body.String())
	}
	if r := s.review(nil, s.folder); !r.Here {
		t.Error("the folder stays reviewed")
	}
}

// TestReviewedThroughTheAPI: an agent's key changing a block through the API gets 202 and a proposal; the page stays,
// anna sees the proposal on the page and accepts it; an agent accepts nothing.
func TestReviewedThroughTheAPI(t *testing.T) {
	s := withReviewed(t)
	key := map[string]string{"Remote-Auth": "apikey", "Sec-Fetch-Site": "same-origin"}
	got := s.send(http.MethodPut, "/api/pages/"+s.guide+"/blocks/"+s.blocks[1], `{"md":"1. Open the backup of last night."}`, key)
	if got.Code != http.StatusAccepted || !strings.Contains(got.Body.String(), `"proposed"`) {
		t.Fatalf("a key's edit waits = %d %s", got.Code, got.Body.String())
	}
	var answer struct {
		Proposed []int64 `json:"proposed"`
	}
	_ = json.Unmarshal(got.Body.Bytes(), &answer)
	doc := decode[apiDocument](t, s.get("/api/doc/"+s.guide))
	if doc.Review == nil || len(doc.Review.Proposals) != 1 || doc.Review.Proposals[0].Now != "1. Open the backup." ||
		doc.Review.Proposals[0].Body != "1. Open the backup of last night." || !doc.Review.Held {
		t.Fatalf("the page carries its proposal: %+v", doc.Review)
	}
	for _, b := range doc.Blocks {
		if strings.Contains(b.Markdown, "last night") {
			t.Errorf("a block of the page holds the proposal: %+v", b)
		}
	}
	p := doc.Review.Proposals[0]
	accept := "/api/proposals/" + strconv.FormatInt(p.ID, 10) + "/accept"
	body := `{"version":` + strconv.FormatInt(p.Version, 10) + `}`
	for name, headers := range map[string]map[string]string{
		"anna's agent":      merged2(annasAgent, sameSite),
		"anna's key":        key,
		"from another site": {"Sec-Fetch-Site": "cross-site"},
	} {
		if got := s.send(http.MethodPost, accept, body, headers); got.Code != http.StatusForbidden {
			t.Errorf("%s accepts = %d %s", name, got.Code, got.Body.String())
		}
	}
	if got := s.send(http.MethodPost, accept, `{"version":`+strconv.FormatInt(p.Version+5, 10)+`}`, sameSite); got.Code != http.StatusConflict {
		t.Errorf("a version not seen = %d %s", got.Code, got.Body.String())
	}
	if got := s.send(http.MethodPost, accept, body, sameSite); got.Code != http.StatusOK {
		t.Fatalf("anna accepts = %d %s", got.Code, got.Body.String())
	}
	doc = decode[apiDocument](t, s.get("/api/doc/"+s.guide))
	if doc.Review != nil && len(doc.Review.Proposals) != 0 {
		t.Errorf("nothing waits after accepting: %+v", doc.Review.Proposals)
	}
	if len(doc.Blocks) != 2 || doc.Blocks[1].Markdown != "1. Open the backup of last night." {
		t.Errorf("the accepted text stands on the page: %+v", doc.Blocks)
	}
	// Dropping: a key's deletion waits, anna drops it, the block stays.
	got = s.send(http.MethodDelete, "/api/pages/"+s.guide+"/blocks/"+s.blocks[0], "", key)
	if got.Code != http.StatusAccepted {
		t.Fatalf("a key's deletion waits = %d %s", got.Code, got.Body.String())
	}
	_ = json.Unmarshal(got.Body.Bytes(), &answer)
	if got := s.send(http.MethodPost, "/api/proposals/"+strconv.FormatInt(answer.Proposed[0], 10)+"/drop", "", key); got.Code != http.StatusForbidden {
		t.Errorf("a key drops = %d", got.Code)
	}
	if got := s.send(http.MethodPost, "/api/proposals/"+strconv.FormatInt(answer.Proposed[0], 10)+"/drop", "", sameSite); got.Code != http.StatusNoContent {
		t.Errorf("anna drops = %d %s", got.Code, got.Body.String())
	}
	if doc := decode[apiDocument](t, s.get("/api/doc/"+s.guide)); len(doc.Blocks) != 2 {
		t.Errorf("a dropped deletion leaves the block: %+v", doc.Blocks)
	}
	// Bob reads the team but may not change the guide: he sees no proposal and accepts none.
	if got := s.send(http.MethodPut, "/api/objects/"+s.team+"/grants", `{"kind":"tenant","role":"read"}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("grant = %d %s", got.Code, got.Body.String())
	}
	s.send(http.MethodPut, "/api/pages/"+s.guide+"/blocks/"+s.blocks[1], `{"md":"Again."}`, key)
	if r := s.review(plain, s.guide); len(r.Proposals) != 0 {
		t.Errorf("a reader sees proposals: %+v", r.Proposals)
	}
	if list := s.getWith("/api/objects/"+s.guide+"/proposals", merged(plain)); strings.Contains(list.Body.String(), "Again.") {
		t.Errorf("a reader lists proposals: %s", list.Body.String())
	}
}

// TestReviewedThroughMCP: every write tool of an agent answers that its change waits, and nothing reaches the page or
// the tree; the agent side stays free.
func TestReviewedThroughMCP(t *testing.T) {
	s := withReviewed(t)
	agent := mcpSession(t, s.http, annasAgent)
	read, _ := call(t, agent, "read", map[string]any{"pages": []string{"underdoc:" + s.guide}})
	base := versionIn(t, read)
	for name, c := range map[string]struct {
		tool string
		args map[string]any
	}{
		"write":            {"write", map[string]any{"page": "underdoc:" + s.guide, "base": base, "markdown": "Replaced by an agent."}},
		"replace":          {"replace", map[string]any{"page": "underdoc:" + s.guide, "base": base, "old": "Open the backup.", "new": "Open the backup by an agent."}},
		"set_front_matter": {"set_front_matter", map[string]any{"page": "underdoc:" + s.guide, "title": "Agent title", "kind": "reference"}},
		"create_page":      {"create_page", map[string]any{"parent": "underdoc:" + s.folder, "title": "Agent guide", "kind": "how-to", "markdown": "Steps."}},
		"move":             {"move", map[string]any{"object": "underdoc:" + s.guide, "to": "underdoc:" + s.team}},
		"trash":            {"trash", map[string]any{"object": "underdoc:" + s.guide}},
	} {
		got, failed := call(t, agent, c.tool, c.args)
		if failed || !strings.Contains(got, "Proposed, not saved") {
			t.Errorf("%s waits as a proposal (failed %v):\n%s", name, failed, got)
		}
	}
	doc := decode[apiDocument](t, s.get("/api/doc/"+s.guide))
	if doc.Title != "Restore" || doc.PageKind != "how-to" || len(doc.Blocks) != 2 || doc.Blocks[0].Markdown != "This guide brings files back." {
		t.Errorf("the page is as it was: %q %q %+v", doc.Title, doc.PageKind, doc.Blocks)
	}
	if doc.Review == nil || len(doc.Review.Proposals) < 5 {
		t.Errorf("the page carries the proposals: %+v", doc.Review)
	}
	folder := decode[apiDocument](t, s.get("/api/doc/"+s.folder))
	if folder.Review == nil || len(folder.Review.Proposals) != 1 || folder.Review.Proposals[0].Page == nil || folder.Review.Proposals[0].Page.Title != "Agent guide" {
		t.Errorf("the folder carries the new page: %+v", folder.Review)
	}
	if strings.Contains(s.get("/api/state").Body.String(), "Agent guide") {
		t.Error("the proposed page stands in the tree")
	}
	// A reference in the same folder is written at once.
	got, failed := call(t, agent, "create_page", map[string]any{"parent": "underdoc:" + s.folder, "title": "Agent reference", "kind": "reference", "markdown": "Facts."})
	if failed || strings.Contains(got, "Proposed") {
		t.Errorf("the agent side is free:\n%s", got)
	}
}

// TestReviewedFiles: in a reviewed file collection what an agent uploads and the notes it writes wait as proposals
// (T-124), through the API, MCP and its one-time link; a person reads the proposed bytes, accepts and the file is theirs.
func TestReviewedFiles(t *testing.T) {
	s := withFiles(t)
	mine := s.root(nil, "tenant")
	id := decode[finished](t, s.put(nil, `"parent":"`+mine.ID+`"`, "offer.txt", []byte("an offer\n"), 1<<16)).ID
	if got := s.send(http.MethodPut, "/api/objects/"+mine.ID+"/reviewed", `{"reviewed":true}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("anna switches the files of everyone = %d %s", got.Code, got.Body.String())
	}
	agent := merged2(annasAgent, sameSite)
	if got := s.send(http.MethodPut, "/api/files/"+id+"/notes", `{"notes":"By an agent."}`, agent); got.Code != http.StatusAccepted {
		t.Errorf("an agent's notes = %d %s", got.Code, got.Body.String())
	}
	got := s.put(agent, `"parent":"`+mine.ID+`"`, "new.txt", []byte("new\n"), 1<<16)
	if got.Code != http.StatusAccepted {
		t.Fatalf("an agent's upload = %d %s", got.Code, got.Body.String())
	}
	upload := decode[struct{ Proposed []int64 }](t, got).Proposed
	session := mcpSession(t, s.http, annasAgent)
	if got, failed := call(t, session, "set_file_notes", map[string]any{"file": "underdoc:" + id, "notes": "By an agent."}); failed || !strings.Contains(got, "Proposed, not saved") {
		t.Errorf("set_file_notes waits:\n%s", got)
	}
	got2, failed := call(t, session, "upload_link", map[string]any{"in": "underdoc:" + mine.ID, "name": "linked.txt", "size": 4})
	link := uploadLink.FindString(got2)
	if failed || link == "" {
		t.Fatalf("upload_link: %s", got2)
	}
	if got := putLink(s, link, []byte("abc\n"), nil); got.Code != http.StatusAccepted || !strings.Contains(got.Body.String(), `"proposed"`) {
		t.Errorf("through the link it waits = %d %s", got.Code, got.Body.String())
	}
	if listed := s.get("/api/files/" + mine.ID + "/list").Body.String(); !strings.Contains(listed, "offer.txt") || strings.Contains(listed, "new.txt") || strings.Contains(listed, "linked.txt") {
		t.Errorf("no file was made: %s", listed)
	}
	// The bytes are for who decides it, in the browser: not for the agent.
	content := fmt.Sprintf("/api/proposals/%d/content", upload[0])
	if got := s.send(http.MethodGet, content, "", agent); got.Code == http.StatusOK {
		t.Errorf("the agent reads the proposed bytes = %d", got.Code)
	}
	if got := s.get(content + "?download=1"); got.Code != http.StatusOK || got.Body.String() != "new\n" {
		t.Errorf("anna reads the proposed bytes = %d %q", got.Code, got.Body.String())
	}
	if got := s.send(http.MethodPost, fmt.Sprintf("/api/proposals/%d/accept", upload[0]), `{}`, agent); got.Code == http.StatusOK {
		t.Errorf("the agent accepts = %d", got.Code)
	}
	if got := s.send(http.MethodPost, fmt.Sprintf("/api/proposals/%d/accept", upload[0]), `{}`, sameSite); got.Code != http.StatusOK {
		t.Fatalf("anna accepts = %d %s", got.Code, got.Body.String())
	}
	if listed := s.get("/api/files/" + mine.ID + "/list").Body.String(); !strings.Contains(listed, "new.txt") {
		t.Errorf("the file is made: %s", listed)
	}
	// An attachment of a page of human documentation in a reviewed space waits as well, with the ID it will have.
	team := s.sharedCollection(`{"title":"Team"}`, sameSite).ID
	guide := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Restore","parent":"`+team+`","kind":"how-to"}`, sameSite)).ID
	if got := s.send(http.MethodPut, "/api/objects/"+team+"/reviewed", `{"reviewed":true}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("anna switches the team = %d %s", got.Code, got.Body.String())
	}
	if got := s.put(agent, `"page":"`+guide+`"`, "shot.txt", []byte("png\n"), 1<<16); got.Code != http.StatusAccepted || !strings.Contains(got.Body.String(), `"attachment":"a1"`) {
		t.Errorf("an agent's attachment = %d %s", got.Code, got.Body.String())
	}
	if got := s.put(nil, `"page":"`+guide+`"`, "shot.txt", []byte("png\n"), 1<<16); got.Code != http.StatusOK && got.Code != http.StatusCreated {
		t.Errorf("anna attaches = %d %s", got.Code, got.Body.String())
	}
	if got := s.send(http.MethodPut, "/api/files/"+id+"/notes", `{"notes":"By anna."}`, sameSite); got.Code != http.StatusOK {
		t.Errorf("anna writes notes = %d %s", got.Code, got.Body.String())
	}
}

// TestEveryWriteToolOfMCPIsReviewed: each MCP tool that is not read only is one whose answer in a reviewed place this
// file tests. A new write tool fails here until it is classed: proposed, refused, or free (T-35).
func TestEveryWriteToolOfMCPIsReviewed(t *testing.T) {
	s := withFiles(t)
	session := mcpSession(t, s.http, annasAgent)
	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	classed := map[string]string{
		"write": "proposed", "replace": "proposed", "set_front_matter": "proposed", "create_page": "proposed",
		"move": "proposed", "trash": "proposed", "upload_link": "proposed", "set_file_notes": "proposed",
	}
	seen := map[string]bool{}
	for _, tool := range tools.Tools {
		if tool.Annotations != nil && tool.Annotations.ReadOnlyHint {
			continue
		}
		seen[tool.Name] = true
		// The actions of a source change the outside system, nothing of UnderDoc.
		if _, ok := classed[tool.Name]; !ok && !strings.HasPrefix(tool.Name, "act_") {
			t.Errorf("the MCP tool %s writes and is not classed for reviewed places", tool.Name)
		}
	}
	for name := range classed {
		if !seen[name] {
			t.Errorf("the classed tool %s is no write tool any more: class it anew", name)
		}
	}
}

// TestMovesAcrossAReviewedPlaceWait (T-124): through MCP, an agent's move of a page into the reviewed folder and of a
// block out of its guide answer "Proposed, not saved" and change nothing; anna accepts each in the browser.
func TestMovesAcrossAReviewedPlaceWait(t *testing.T) {
	s := withReviewed(t)
	loose := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Loose","parent":"`+s.team+`","kind":"how-to"}`, sameSite)).ID
	addBlocks(t, s.site, loose, "A loose step.")
	session := mcpSession(t, s.http, annasAgent)
	got, failed := call(t, session, "move", map[string]any{"object": "underdoc:" + loose, "to": "underdoc:" + s.folder})
	if failed || !strings.Contains(got, "Proposed, not saved") {
		t.Fatalf("the move into the reviewed folder waits:\n%s", got)
	}
	got, failed = call(t, session, "move", map[string]any{"object": "underdoc:" + s.guide + "#" + s.blocks[1], "to": "underdoc:" + loose})
	if failed || !strings.Contains(got, "Proposed, not saved") {
		t.Fatalf("the move of a block out of the guide waits:\n%s", got)
	}
	if r := s.review(nil, loose); len(r.Proposals) != 1 || r.Proposals[0].Op != "move" {
		t.Fatalf("the proposal of the move on the loose page: %+v", r.Proposals)
	}
	if r := s.review(nil, s.folder); r.Here && len(r.Proposals) != 0 {
		t.Errorf("the folder holds no proposal of its own: %+v", r.Proposals)
	}
	block := s.review(nil, s.guide).Proposals
	if len(block) != 1 || block[0].Op != "blockmove" || block[0].Value != "Loose" || len(block[0].Blocks) != 1 || block[0].Blocks[0] != "1. Open the backup." {
		t.Fatalf("the proposal of the block on the guide: %+v", block)
	}
	for _, id := range []int64{s.review(nil, loose).Proposals[0].ID, block[0].ID} {
		if got := s.send(http.MethodPost, fmt.Sprintf("/api/proposals/%d/accept", id), `{}`, sameSite); got.Code != http.StatusOK {
			t.Fatalf("anna accepts %d = %d %s", id, got.Code, got.Body.String())
		}
	}
	if listed := s.get("/api/doc/" + loose).Body.String(); !strings.Contains(listed, "1. Open the backup.") {
		t.Errorf("the block is not on the loose page: %s", listed)
	}
	if r := s.review(nil, loose); !r.Held {
		t.Errorf("the loose page is not in the reviewed folder: %+v", r)
	}
}

// TestARestoreAndTermsWait (T-124): anna's agent that brings a page of the reviewed folder back from the trash answers
// 202 with the proposal, and so do search terms alone through set_front_matter; anna accepts both.
func TestARestoreAndTermsWait(t *testing.T) {
	s := withReviewed(t)
	gone := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Gone","parent":"`+s.folder+`","kind":"tutorial"}`, sameSite)).ID
	if got := s.send(http.MethodDelete, "/api/objects/"+gone, "", sameSite); got.Code != http.StatusNoContent && got.Code != http.StatusOK {
		t.Fatalf("anna deletes it = %d %s", got.Code, got.Body.String())
	}
	got := s.send(http.MethodPost, "/api/trash/"+gone+"/restore", "", merged2(annasAgent, sameSite))
	if got.Code != http.StatusAccepted || !strings.Contains(got.Body.String(), `"proposed"`) {
		t.Fatalf("the agent's restore waits = %d %s", got.Code, got.Body.String())
	}
	waiting := s.review(nil, s.folder).Proposals
	if len(waiting) != 1 || waiting[0].Op != "restore" || waiting[0].Value != "Gone" {
		t.Fatalf("the proposal of the restore on the folder: %+v", waiting)
	}
	session := mcpSession(t, s.http, annasAgent)
	answer, failed := call(t, session, "set_front_matter", map[string]any{"page": "underdoc:" + s.guide, "search_terms": []string{"restore"}})
	if failed || !strings.Contains(answer, "Proposed, not saved") {
		t.Fatalf("terms alone wait:\n%s", answer)
	}
	terms := s.review(nil, s.guide).Proposals
	if len(terms) != 1 || terms[0].Op != "terms" || terms[0].Value != "restore" {
		t.Fatalf("the proposal of the terms: %+v", terms)
	}
	for _, id := range []int64{waiting[0].ID, terms[0].ID} {
		if got := s.send(http.MethodPost, fmt.Sprintf("/api/proposals/%d/accept", id), `{}`, sameSite); got.Code != http.StatusOK {
			t.Fatalf("anna accepts %d = %d %s", id, got.Code, got.Body.String())
		}
	}
	if r := s.review(nil, gone); !r.Held {
		t.Errorf("the page is back in the reviewed folder: %+v", r)
	}
}
