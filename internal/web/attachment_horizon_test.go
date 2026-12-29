// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// The horizon per account holds for the attachments of a page (T-67) through every way of the web and the MCP access,
// against an index as far behind as it can be: bob may edit anna's page from a moment after a block that showed
// old.pdf went. He is not listed it, opens, downloads and reads none of it, finds nothing in it, the AI answers him
// nothing from it, and a page of his own that points at it exports no picture of it nor sends it through a link. anna
// sees it everywhere.
func TestAnAttachmentGoneBeforeAReaderCameThroughTheWeb(t *testing.T) {
	s := withAIFiles(t)
	own := decode[apiNode](t, s.send(http.MethodPost, "/api/collections", `{"title":"Own"}`, sameSite))
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Maintenance","parent":"`+own.ID+`"}`, sameSite))
	old := s.attach(page.ID, "old.png", "\x89PNG\r\n\x1a\nold", "Salaries markerold")
	shown := s.attach(page.ID, "new.png", "\x89PNG\r\n\x1a\nnew", "Plan markernew")
	oldPath, shownPath := "/api/pages/"+page.ID+"/attachments/"+old, "/api/pages/"+page.ID+"/attachments/"+shown
	gone := decode[apiBlock](t, s.send(http.MethodPost, "/api/pages/"+page.ID+"/blocks", `{"md":"![old](`+oldPath+`)"}`, sameSite))
	s.send(http.MethodPost, "/api/pages/"+page.ID+"/blocks", `{"md":"![new](`+shownPath+`)"}`, sameSite)
	if got := s.send(http.MethodDelete, "/api/pages/"+page.ID+"/blocks/"+gone.ID, "", sameSite).Code; got != http.StatusNoContent && got != http.StatusOK {
		t.Fatalf("delete the block = %d", got)
	}
	if got := s.send(http.MethodPut, "/api/objects/"+page.ID+"/grants", `{"kind":"person","who":"1002","role":"edit"}`, sameSite).Code; got != http.StatusNoContent {
		t.Fatalf("grant = %d", got)
	}
	s.engine.setDocs(pageDoc(page.ID), attachmentDoc(page.ID, "old.png", ""), attachmentDoc(page.ID, "new.png", ""))
	s.model.Reply = obedient

	for _, c := range []struct {
		name    string
		headers map[string]string
		sees    bool
	}{{"bob", plain, false}, {"anna", sameSite, true}} {
		names := []string{}
		for _, a := range decode[[]apiAttachment](t, s.send(http.MethodGet, "/api/pages/"+page.ID+"/attachments", "", c.headers)) {
			names = append(names, a.Name)
		}
		if want := slices.Contains(names, "old.png"); want != c.sees || !slices.Contains(names, "new.png") {
			t.Errorf("%s is listed %v", c.name, names)
		}
		for _, target := range []string{oldPath, oldPath + "?download=1"} {
			if got := s.send(http.MethodGet, target, "", c.headers).Code; (got == http.StatusOK) != c.sees {
				t.Errorf("%s: GET %s = %d", c.name, target, got)
			}
		}
		if got := s.send(http.MethodGet, oldPath+"/thumb", "", c.headers).Code; !c.sees && got != http.StatusNotFound {
			t.Errorf("%s: the thumbnail of the old attachment = %d", c.name, got)
		}
		// The search keeps no hit in the old attachment, though the index still holds one. It keeps one hit per object,
		// so each attachment is the one record found in turn.
		for name, want := range map[string]bool{"old.png": c.sees, "new.png": true} {
			s.engine.setDocs(attachmentDoc(page.ID, name, ""))
			answered := s.getWith("/api/search?q=marker", merged(c.headers))
			if found := answered.Body.String(); strings.Contains(found, `"heading":"`+name+`"`) != want {
				t.Errorf("%s searches %s: %d %s", c.name, name, answered.Code, found)
			}
		}
		s.engine.setDocs(pageDoc(page.ID), attachmentDoc(page.ID, "old.png", ""), attachmentDoc(page.ID, "new.png", ""))
		before := len(s.model.Requests())
		code, answer, raw := s.ask("What does the old scan say?", c.headers)
		sent := s.model.Requests()[before:]
		if code != http.StatusOK || len(sent) != 1 {
			t.Fatalf("%s asks: %d %s", c.name, code, raw)
		}
		if strings.Contains(sent[0].Body, "markerold") != c.sees || slices.ContainsFunc(answer.Sources, func(a apiAISource) bool { return a.Name == "old.png" }) != c.sees {
			t.Errorf("%s: the old attachment reached the model %v, the sources %+v", c.name, !c.sees, answer.Sources)
		}
	}
	// Over MCP: bob's agent is not listed it and reads none of its text.
	bobs := mcpSession(t, s.http, bobsAgent)
	if got, failed := call(t, bobs, "list_files", map[string]any{"in": page.ID}); failed || strings.Contains(got, "old.png") || !strings.Contains(got, "new.png") {
		t.Errorf("bob's agent lists:\n%s", got)
	}
	for _, ref := range []string{"underdoc:" + page.ID + "#" + old, oldPath} {
		if got, failed := call(t, bobs, "read_file_page", map[string]any{"file": ref}); !failed || got != errNotFound {
			t.Errorf("bob's agent reads %s: %s", ref, got)
		}
	}
	if got, failed := call(t, mcpSession(t, s.http, annasAgent), "read_file_page", map[string]any{"file": "underdoc:" + page.ID + "#" + old}); failed || !strings.Contains(got, "markerold") {
		t.Errorf("anna's agent reads the old attachment: %s", got)
	}
	// Typing its address into anna's page is refused to bob; a page of his own that points at it exports no picture.
	if got := s.send(http.MethodPost, "/api/pages/"+page.ID+"/blocks", `{"md":"![x](`+oldPath+`)"}`, plain).Code; got != http.StatusNotFound {
		t.Errorf("bob writes the address of the old attachment into the page = %d", got)
	}
	notes := decode[apiState](t, s.getWith("/api/state", plain)).Collections[0]
	mine := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Mine","parent":"`+notes.ID+`"}`, plain))
	s.send(http.MethodPost, "/api/pages/"+mine.ID+"/blocks", `{"md":"![x](`+oldPath+`) ![y](`+shownPath+`)"}`, plain)
	zipped := unzip(t, s.getWith("/api/objects/"+mine.ID+"/export?format=markdown", plain).Body.Bytes())
	pictures := 0
	for name, content := range zipped {
		if strings.Contains(name, "_pictures/") {
			pictures++
			if strings.Contains(content, "old") {
				t.Errorf("bob's export holds the old picture as %s", name)
			}
		}
	}
	if pictures != 1 {
		t.Errorf("bob's export holds %d pictures, want the one shown today: %v", pictures, slices.Collect(mapsKeys(zipped)))
	}
	// A link to read his page, frozen with the address in it, sends nothing of the old attachment either: its maker
	// must see what it sends. The attachment shown today comes through.
	space := decode[apiNode](t, s.send(http.MethodPost, "/api/collections", `{"title":"Bob's"}`, bobSpaces))
	shared := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Shared","parent":"`+space.ID+`"}`, plain))
	s.send(http.MethodPost, "/api/pages/"+shared.ID+"/blocks", `{"md":"![x](`+oldPath+`) ![y](`+shownPath+`)"}`, plain)
	made := s.send(http.MethodPost, "/api/objects/"+shared.ID+"/links", `{"mode":"read"}`, plain)
	if made.Code != http.StatusCreated {
		t.Fatalf("bob makes a link = %d %s", made.Code, made.Body.String())
	}
	link := decode[apiLink](t, made)
	path := pathOf(t, link.URL)
	for address, want := range map[string]int{oldPath: http.StatusNotFound, shownPath: http.StatusOK} {
		if got := s.anonymous(http.MethodGet, path+"/p/"+strings.TrimPrefix(address, "/api/pages/"), nil, nil).Code; got != want {
			t.Errorf("bob's link sends %s: %d, want %d", address, got, want)
		}
	}
}

func mapsKeys(m map[string]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}
