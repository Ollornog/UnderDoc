// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strings"
	"testing"
)

// TestAFolderSavesAsPDF (T-209): a collection goes to the Office module as one document of its pages in the order of
// the tree, not of their titles or of when they were made, a folder below it with its own pages in its place, each on a
// sheet of its own. Attack: a page bob may not read is not in his PDF, nor named; his agent gets the same; a person
// without a right to the place, with or without the role of a delegated administrator, gets no PDF and learns nothing.
func TestAFolderSavesAsPDF(t *testing.T) {
	s := withFiles(t)
	office := &printOffice{}
	s.site = newSite(t, Options{DB: s.db, Store: s.store, Office: office}, sample)
	// Bob, carl and dora come in once, so they are accounts a right can name.
	for _, h := range []map[string]string{plain, carlHeaders, doraHeaders} {
		s.send(http.MethodGet, "/api/state", "", h)
	}
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	if got := s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"tenant","role":"read"}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("grant: %d", got.Code)
	}
	newPage := func(title, parent, body string) string {
		t.Helper()
		id := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"`+title+`","parent":"`+parent+`"}`, sameSite)).ID
		if got := s.send(http.MethodPost, "/api/pages/"+id+"/blocks", mdJSON(body), sameSite); got.Code >= 300 {
			t.Fatalf("block = %d %s", got.Code, got.Body.String())
		}
		return id
	}
	move := func(id, after string) {
		t.Helper()
		if got := s.send(http.MethodPost, "/api/objects/"+id+"/move", `{"parent":"`+team.ID+`","after":"`+after+`"}`, sameSite); got.Code >= 300 {
			t.Fatalf("move = %d %s", got.Code, got.Body.String())
		}
	}
	// Made A, B, C; the tree is C, Sub (Inner), A, B: neither the alphabet nor the order they came in.
	a := newPage("Alpha", team.ID, "ALPHABODY")
	b := newPage("Bravo", team.ID, "BRAVOBODY")
	c := newPage("Charlie", team.ID, "CHARLIEBODY")
	sub := decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"Sub","parent":"`+team.ID+`"}`, sameSite)).ID
	newPage("Inner", sub, "INNERBODY")
	move(c, "")
	move(sub, c)
	move(a, sub)
	move(b, a)
	if got := s.send(http.MethodPut, "/api/objects/"+b+"/grants", `{"kind":"person","who":"1002","actions":{"read":"deny"}}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("deny = %d %s", got.Code, got.Body.String())
	}

	print := func(headers map[string]string, want int) string {
		t.Helper()
		office.page = ""
		got := s.getWith("/api/objects/"+team.ID+"/pdf", merged(headers))
		if got.Code != want {
			t.Fatalf("pdf = %d, want %d: %s", got.Code, want, got.Body.String())
		}
		if want == http.StatusOK && (got.Header().Get("Content-Type") != "application/pdf" || !strings.Contains(got.Header().Get("Content-Disposition"), "Team.pdf")) {
			t.Errorf("headers %v", got.Header())
		}
		return office.page
	}
	order := func(page string, words ...string) {
		t.Helper()
		last := -1
		for _, w := range words {
			at := strings.Index(page, w)
			if at < 0 || at < last {
				t.Errorf("%s is not in its place (%d after %d):\n%s", w, at, last, page)
			}
			last = at
		}
	}
	anna := print(sameSite, http.StatusOK)
	order(anna, "<h1>Team</h1>", "CHARLIEBODY", "<h1>Sub</h1>", "INNERBODY", "ALPHABODY", "BRAVOBODY")
	if n := strings.Count(anna, "<article data-print-page>"); n != 6 {
		t.Errorf("%d pages in the PDF, want 6", n)
	}
	if !strings.Contains(anna, "[data-print-page]+[data-print-page]{break-before:page}") || !strings.Contains(anna, `content="`+noLoad+`"`) {
		t.Errorf("each page on a sheet of its own, nothing loaded:\n%.600s", anna)
	}
	for who, headers := range map[string]map[string]string{"bob": bob, "bob's agent": bobsAgent} {
		page := print(headers, http.StatusOK)
		order(page, "CHARLIEBODY", "INNERBODY", "ALPHABODY")
		if strings.Contains(page, "Bravo") || strings.Contains(page, "BRAVOBODY") || strings.Contains(page, b) {
			t.Errorf("%s: the PDF holds the page he may not read:\n%s", who, page)
		}
	}
	// Anna's own notes: nobody else gets a PDF of them, whatever role of administration they hold.
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	newPage("Vault", notes.ID, "VAULTBODY")
	for who, headers := range map[string]map[string]string{"bob": bob, "bob's agent": bobsAgent, "carl": carlHeaders, "dora, a delegate": doraHeaders} {
		office.page = ""
		if got := s.getWith("/api/objects/"+notes.ID+"/pdf", merged(headers)); got.Code != http.StatusNotFound || office.page != "" {
			t.Errorf("%s: anna's notes = %d, sent %q", who, got.Code, office.page)
		}
	}
	// Nothing at the address, and no PDF without the module.
	if got := s.getWith("/api/objects/nothing123/pdf", merged(sameSite)); got.Code != http.StatusNotFound {
		t.Errorf("nothing = %d", got.Code)
	}
	old := folderPDFBytes
	folderPDFBytes = 10
	if got := s.getWith("/api/objects/"+team.ID+"/pdf", merged(sameSite)); got.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("too large = %d %s", got.Code, got.Body.String())
	}
	folderPDFBytes = old
	plain := newSite(t, Options{DB: s.db, Store: s.store}, sample)
	if got := plain.getWith("/api/objects/"+team.ID+"/pdf", merged(sameSite)); got.Code != http.StatusNotFound {
		t.Errorf("without the module = %d", got.Code)
	}
}
