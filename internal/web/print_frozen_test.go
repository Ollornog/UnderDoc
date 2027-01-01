// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestThePDFOfAPageNamesWhatItFroze (T-210): what a page computes for its reader, a data table, an embedded block and
// an embedded part, is printed with the day it was frozen, each where it stands, and listed at the end, as the Markdown
// export does; in German in the German interface. What the reader may not read shows only why and is named nowhere.
func TestThePDFOfAPageNamesWhatItFroze(t *testing.T) {
	s := withFiles(t)
	office := &printOffice{}
	s.site = newSite(t, Options{DB: s.db, Store: s.store, Office: office}, sample)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	if got := s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"tenant","role":"read"}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("grant: %d", got.Code)
	}
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	newPage := func(title, parent string, blocks ...string) string {
		t.Helper()
		id := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"`+title+`","parent":"`+parent+`"}`, sameSite)).ID
		for _, md := range blocks {
			if got := s.send(http.MethodPost, "/api/pages/"+id+"/blocks", mdJSON(md), sameSite); got.Code >= 300 {
				t.Fatalf("block %q = %d %s", md, got.Code, got.Body.String())
			}
		}
		return id
	}
	facts := newPage("Facts", team.ID, "The <!-- part t1 -->open word<!-- /part t1 --> here.")
	hidden := newPage("Vaultpage", notes.ID, "The <!-- part t1 -->hidden word<!-- /part t1 --> here.")
	plan := newPage("Plan", team.ID,
		"## Plain\n\nNothing computed here.",
		"```data\nsource: pages\ntitle: Cases\ncolumns: title\n```",
		`::embed{ref="`+facts+`#b1"}`,
		`Open: :embed{ref="`+facts+`#b1.t1"} Hidden: :embed{ref="`+hidden+`#b1.t1"}`,
		`::embed{ref="`+hidden+`#b1"}`)
	day := time.Now().UTC().Format("2006-01-02")

	print := func(headers map[string]string) string {
		t.Helper()
		office.page = ""
		if got := s.getWith("/api/pages/"+plan+"/pdf", headers); got.Code != http.StatusOK {
			t.Fatalf("pdf = %d %s", got.Code, got.Body.String())
		}
		return office.page
	}
	page := print(bob)
	for _, want := range []string{
		`<p class="text-muted-foreground" data-frozen>Frozen data as of ` + day + `: Data table: Cases</p>`,
		`<p class="text-muted-foreground" data-frozen>Frozen data as of ` + day + `: Embedded: Facts · #b1</p>`,
		`data-frozen>Frozen data as of ` + day + `: Embedded value: Facts`,
		`<section data-frozen-list><p>Embedded and frozen content on this page, as of ` + day + `:</p><ul><li>`,
		`<li>Data table: Cases</li>`, `<li>Embedded: Facts · #b1</li>`, `<li>Embedded value: Facts · #b1.t1</li>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the PDF lacks %q:\n%s", want, page)
		}
	}
	// One note per block that froze something: the plain block has none.
	if n := strings.Count(page, "data-frozen>"); n != 3 {
		t.Errorf("%d notes of frozen data:\n%s", n, page)
	}
	if !strings.Contains(page, `<div><h2 id="h-plain"`) {
		t.Errorf("the plain block is said to be frozen:\n%s", page)
	}
	// The page says "Not to be found" with the address, as the workspace does; neither title nor text goes out.
	if strings.Contains(page, "Embedded: Not") || strings.Contains(page, "Embedded value: Not") {
		t.Errorf("what bob may not read is named as frozen:\n%s", page)
	}
	for _, bad := range []string{"Vaultpage", "hidden word"} {
		if strings.Contains(page, bad) {
			t.Errorf("the PDF names %q, which bob may not read:\n%s", bad, page)
		}
	}
	german := print(merged2(bob, map[string]string{"Accept-Language": "de-DE"}))
	for _, want := range []string{"data-frozen>Eingefrorene Daten, Stand " + day + ": Datentabelle: Cases</p>",
		"Eingebettete und eingefrorene Inhalte dieser Seite, Stand " + day + ":", "<li>Eingebettet: Facts · #b1</li>"} {
		if !strings.Contains(german, want) {
			t.Errorf("the German PDF lacks %q:\n%s", want, german)
		}
	}
	// A page that embeds and computes nothing says nothing of frozen data.
	if plain := newPage("Quiet", team.ID, "Just text."); true {
		office.page = ""
		if got := s.getWith("/api/pages/"+plain+"/pdf", bob); got.Code != http.StatusOK || strings.Contains(office.page, "frozen") || strings.Contains(office.page, "Frozen") {
			t.Errorf("a quiet page = %d %s", got.Code, office.page)
		}
	}
}
