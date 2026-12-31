// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/search"
)

// Of the attachments of a page only those a hit names are given to the model (T-166), each from the page of the text its
// own hit points to. The name is matched twice, by the database and where the passages are made: one check of each.
func TestOnlyTheHitAttachmentsOfAPageReachTheModel(t *testing.T) {
	s := withAIFiles(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Maintenance","parent":"`+team.ID+`"}`, sameSite))
	addBlocks(t, s.site, page.ID, "The barrier is serviced every month.")
	first := s.attach(page.ID, "a.txt", "a", "a-one markeraone\fa-two markeratwo\fa-three markerathree")
	second := s.attach(page.ID, "b.txt", "b", "b-one markerbone\fb-two markerbtwo\fb-three markerbthree")
	s.attach(page.ID, "c.txt", "c", "c-one markercone")

	// The database gives the attachment asked for and no other of the page.
	got, err := s.db.AIFiles(inMain(), []db.AIFileWant{{Object: page.ID, Name: "a.txt"}}, "1007")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Attachment != first {
		t.Fatalf("asked for a.txt: %+v", got)
	}

	s.model.Reply = obedient
	// The search keeps one hit per object, so two attachments of one page are hit only where the search of everything and
	// that of files alone rank them differently.
	s.engine.setDocs(attachmentDoc(page.ID, "b.txt · page 3", "page=3"))
	s.engine.untyped = []search.Doc{attachmentDoc(page.ID, "a.txt · page 2", "page=2")}
	code, answer, raw := s.ask("What does the barrier report?", nil)
	sent := s.model.Requests()
	if code != http.StatusOK || len(sent) != 1 {
		t.Fatalf("%d %s", code, raw)
	}
	for _, word := range []string{"markeratwo", "markerathree", "markerbthree"} {
		if !strings.Contains(sent[0].Body, word) {
			t.Errorf("%s did not reach the model", word)
		}
	}
	for _, word := range []string{"markeraone", "markerbone", "markerbtwo", "markercone", "c.txt"} {
		if strings.Contains(sent[0].Body, word) || strings.Contains(raw, word) {
			t.Errorf("%s reached the model or the answer", word)
		}
	}
	want := []struct {
		attachment string
		page       int
	}{{first, 2}, {second, 3}}
	if len(answer.Sources) != len(want) {
		t.Fatalf("the sources %+v", answer.Sources)
	}
	for i, w := range want {
		if src := answer.Sources[i]; src.Attachment != w.attachment || src.Page != w.page {
			t.Errorf("source %d: %+v, want %+v", i, src, w)
		}
	}
}
