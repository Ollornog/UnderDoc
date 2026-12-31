// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/store"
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
		// A link to comment, then bob given edit with the history: making a link lets nobody read until someone takes it,
		// so it holds nothing back from bob, who is given the history (T-67).
		id = page("Linked")
		if got := s.send(http.MethodPost, "/api/objects/"+id+"/links", `{"mode":"comment","history":`+history+`}`, sameSite).Code; got != http.StatusOK && got != http.StatusCreated {
			t.Fatalf("link = %d", got)
		}
		if got := s.send(http.MethodPut, "/api/objects/"+id+"/grants", `{"kind":"person","who":"1002","role":"edit","history":true}`, sameSite).Code; got != http.StatusNoContent {
			t.Fatalf("grant = %d", got)
		}
		if n := versionsOfBob(id); n != 2 {
			t.Errorf("linked with history %s, then bob given edit with the history: he reads %d old versions, want 2", history, n)
		}
	}
}

// Review of T-40 by the team server, finding N7, through the API: the attachments of a page show the mark of an agent's
// upload, and a person who may edit the page checks it off.
func TestTheMarkOfAnAttachmentThroughTheAPI(t *testing.T) {
	url := pgtest.URL(t)
	database, err := db.Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	files, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &filesSite{site: newSite(t, Options{DB: database, Store: files}, sample), db: database, store: files}
	team := f.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, f.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`, sameSite)).ID
	att := decode[finished](t, f.put(nil, `"page":"`+page+`"`, "plan.pdf", []byte("%PDF-1.4 plan"), 64)).Attach
	// The mark as an agent's upload of something it read leaves it.
	conn, err := pgx.Connect(inMain(), url.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(inMain()) }()
	if tag, err := conn.Exec(inMain(), "UPDATE attachments SET wider = true WHERE page = $1 AND id = $2", page, att); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("mark: %v", err)
	}
	list := func() []apiAttachment {
		t.Helper()
		return decode[[]apiAttachment](t, f.send(http.MethodGet, "/api/pages/"+page+"/attachments", "", sameSite))
	}
	if l := list(); len(l) != 1 || !l[0].Wider {
		t.Fatalf("the attachments show %+v", l)
	}
	check := "/api/pages/" + page + "/attachments/" + att + "/check"
	if got := f.send(http.MethodPost, check, "", sameSite).Code; got != http.StatusNoContent {
		t.Errorf("anna checks the mark off = %d", got)
	}
	if l := list(); len(l) != 1 || l[0].Wider {
		t.Errorf("after the check the attachments show %+v", l)
	}
	if got := f.send(http.MethodPost, check, "", sameSite).Code; got != http.StatusNotFound {
		t.Errorf("checked twice = %d", got)
	}
}

// Finding M4 through the API: the diff of an open change says that the text before is older than the horizon instead of
// showing it to an editor who came in later, and taking it back is refused to them.
func TestADiffOlderThanTheHorizonThroughTheAPI(t *testing.T) {
	s := withDatabase(t)
	s.getWith("/api/state", plain) // bob has an account
	own := decode[apiNode](t, s.send(http.MethodPost, "/api/collections", `{"title":"Own"}`, sameSite))
	guide := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Offer","parent":"`+own.ID+`","kind":"how-to"}`, sameSite))
	ids := addBlocks(t, s, guide.ID, "Our lowest price is 7000.")
	blocks := "/api/pages/" + guide.ID + "/blocks/"
	if got := s.send(http.MethodPut, blocks+ids[0], `{"md":"Price on request."}`, asAgentOf).Code; got != http.StatusOK {
		t.Fatalf("the agent edits = %d", got)
	}
	if got := s.send(http.MethodPut, "/api/objects/"+guide.ID+"/grants", `{"kind":"person","who":"1002","role":"edit"}`, sameSite).Code; got != http.StatusNoContent {
		t.Fatalf("bob given edit = %d", got)
	}
	bobs := decode[apiChange](t, s.getWith(blocks+ids[0]+"/change", plain))
	if !bobs.Older || bobs.Before != "" {
		t.Errorf("bob's diff: %+v", bobs)
	}
	if got := s.send(http.MethodPost, blocks+ids[0]+"/takeback", `{"version":`+strconv.FormatInt(bobs.Version, 10)+`}`, plain).Code; got != http.StatusForbidden {
		t.Errorf("bob takes back what he does not see = %d", got)
	}
	if annas := decode[apiChange](t, s.get(blocks+ids[0]+"/change")); annas.Older || annas.Before != "Our lowest price is 7000." {
		t.Errorf("anna's diff: %+v", annas)
	}
}
