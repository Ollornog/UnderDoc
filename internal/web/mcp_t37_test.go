// SPDX-License-Identifier: MIT

package web

import (
	"bytes"
	"context"
	"fmt"
	"image/jpeg"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/files"
	"github.com/Ollornog/UnderDoc/internal/files/pdftest"
	"github.com/Ollornog/UnderDoc/internal/search"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// The second round of MCP tools (T-37): the diff of a conflict, moving a section, the filters of the search, the text of
// attachments, tolerant arguments.

// TestMCPConflictCarriesTheDiff: a write against a version the page has left answers what changed since, block by block
// and inside the border, with the version to write against, so the agent does not read again. Attack: bob's agent, which
// may only read the page, learns nothing of its old versions through a conflict.
func TestMCPConflictCarriesTheDiff(t *testing.T) {
	s, _ := adminSite(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Kasse","parent":"`+team.ID+`","kind":"reference"}`, sameSite))
	ids := addBlocks(t, s, page.ID, "Die Kasse.", "## Anmelden", "Karte stecken.")
	raw, v := readVersion(t, s, annasAgent, page.ID)
	// A person changes a block and adds one in the browser.
	if got := s.send(http.MethodPut, "/api/pages/"+page.ID+"/blocks/"+ids[2], `{"md":"Karte stecken und PIN eingeben."}`, sameSite).Code; got != http.StatusOK {
		t.Fatalf("the person's change = %d", got)
	}
	addBlocks(t, s, page.ID, "## Abmelden")
	_, now := readVersion(t, s, annasAgent, page.ID)
	edited := strings.Replace(raw[strings.Index(raw, "---\n"):], "Die Kasse.", "Die Kasse im Laden.", 1)
	got, failed := call(t, mcpSession(t, s.http, annasAgent), "write", map[string]any{"page": page.ID, "base": v, "markdown": edited})
	if !failed || !strings.Contains(got, "page changed since you read it") || !strings.Contains(got, "1 added, 1 changed") ||
		!strings.Contains(got, fmt.Sprintf("with base %d", now)) || !strings.Contains(got, "-Karte stecken.") ||
		!strings.Contains(got, "+Karte stecken und PIN eingeben.") || !strings.Contains(got, "+## Abmelden") {
		t.Errorf("a conflict:\n%s", got)
	}
	// The diff is text people wrote: inside the border, never as UnderDoc's own lines.
	if border := regexp.MustCompile(`(?s)<<<[0-9a-f]{12} changes since your version: text people wrote.*?\+Karte stecken und PIN.*<<<[0-9a-f]{12} end of the changes since your version>>>`); !border.MatchString(got) {
		t.Errorf("the diff is not inside the border:\n%s", got)
	}
	for _, b := range decode[apiDocument](t, s.get("/api/doc/"+page.ID)).Blocks {
		if strings.Contains(b.Markdown, "im Laden") {
			t.Errorf("the refused write changed the page: %+v", b)
		}
	}

	s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"tenant","role":"read"}`, sameSite)
	s.send(http.MethodGet, "/api/state", "", plain)
	got, failed = call(t, mcpSession(t, s.http, bobsAgent), "write", map[string]any{"page": page.ID, "base": v, "markdown": "Bob."})
	if !failed || !strings.Contains(got, "Not allowed") || strings.Contains(got, "Karte") {
		t.Errorf("bob's agent, which only reads, writes against an old version: %s", got)
	}
}

// TestMCPConflictCountsAsRead: the diff of a conflict shows what people wrote, so it counts as read (T-38): after a
// conflict in anna's private notes, a page her agent makes in Team names its readers; without it, nothing new is said.
func TestMCPConflictCountsAsRead(t *testing.T) {
	s, _ := adminSite(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	diary := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Diary","parent":"`+notes.ID+`"}`, sameSite))
	addBlocks(t, s, diary.ID, "Secret plan.")
	agent := mcpSession(t, s.http, annasAgent)
	if got, _ := call(t, agent, "create_page", map[string]any{"parent": team.ID, "title": "Before", "markdown": "Nothing read."}); strings.Contains(got, "readers:") {
		t.Fatalf("a page in Team before any read names its readers:\n%s", got)
	}
	if got, failed := call(t, agent, "write", map[string]any{"page": diary.ID, "base": 0, "markdown": "x"}); !failed || !strings.Contains(got, "+Secret plan.") {
		t.Fatalf("a conflict in the diary: %s", got)
	}
	if got, _ := call(t, agent, "create_page", map[string]any{"parent": team.ID, "title": "Plan", "markdown": "A plan."}); !strings.Contains(got, "readers: everyone") {
		t.Errorf("the diff of a conflict does not count as read:\n%s", got)
	}
}

// TestMCPMoveASection: an agent splits a large page by moving a whole section into another page; the old addresses lead
// there. Attack: a section of anna's private notes moved into a shared page (publishing, B-5), and into its own page.
func TestMCPMoveASection(t *testing.T) {
	s, _ := adminSite(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	big := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Big","parent":"`+team.ID+`","kind":"reference"}`, sameSite))
	part := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Network","parent":"`+team.ID+`","kind":"reference"}`, sameSite))
	ids := addBlocks(t, s, big.ID, "Intro.", "## Network", "Switches.", "### Ports", "Port 9100.", "## Power", "UPS.")
	session := mcpSession(t, s.http, annasAgent)
	got, failed := call(t, session, "move", map[string]any{"object": "underdoc:" + big.ID + "#" + ids[1] + ".section", "to": part.ID})
	if failed || !strings.Contains(got, "4 blocks") || !strings.Contains(got, "the old addresses lead there") {
		t.Fatalf("move a section: %s", got)
	}
	doc := decode[apiDocument](t, s.get("/api/doc/"+big.ID))
	if len(doc.Blocks) != 3 || doc.Blocks[1].Markdown != "## Power" {
		t.Errorf("what stays: %+v", doc.Blocks)
	}
	if doc := decode[apiDocument](t, s.get("/api/doc/"+part.ID)); len(doc.Blocks) != 4 || doc.Blocks[3].Markdown != "Port 9100." {
		t.Errorf("what arrived: %+v", doc.Blocks)
	}
	if got, _ := call(t, session, "read", map[string]any{"pages": []string{big.ID + "#" + ids[3]}}); !strings.Contains(got, "moved to underdoc:"+part.ID) {
		t.Errorf("the old address of a sub block: %s", got)
	}
	if got, failed := call(t, session, "move", map[string]any{"object": big.ID + "#" + ids[5] + ".section", "to": big.ID}); !failed || !strings.Contains(got, "inside its page") {
		t.Errorf("a section into its own page: %s", got)
	}
	if got, failed := call(t, session, "move", map[string]any{"object": big.ID + "#" + ids[5] + ".t1", "to": part.ID}); !failed || !strings.Contains(got, "object:") {
		t.Errorf("a part: %s", got)
	}
	// Bob exists, so more people read Team than anna's notes.
	s.send(http.MethodGet, "/api/state", "", plain)
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	draft := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Draft","parent":"`+notes.ID+`"}`, sameSite))
	secret := addBlocks(t, s, draft.ID, "## Salaries", "Band 4.")
	if got, failed := call(t, session, "move", map[string]any{"object": draft.ID + "#" + secret[0] + ".section", "to": part.ID}); !failed || !strings.Contains(got, "Not allowed") {
		t.Errorf("an agent publishes a private section: %s", got)
	}
	if doc := decode[apiDocument](t, s.get("/api/doc/"+draft.ID)); len(doc.Blocks) != 2 {
		t.Errorf("the draft lost blocks: %+v", doc.Blocks)
	}
}

// TestMCPSearchFiltersAndArguments: the search takes the words under other names and lists in any form, says what it
// searched for, refuses a search without words and without a filter (it would list the newest pages as if they were
// hits), and narrows by kind, author, the days since a change and an offset, naming what the filters could narrow it by.
// Attack: the filter by kind and the suggestions name nothing of bob's that anna's agent may not read.
func TestMCPSearchFiltersAndArguments(t *testing.T) {
	s := withSearch(t, meiliEngine(t))
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	howto := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Zander putzen","parent":"`+team.ID+`","kind":"how-to"}`, sameSite))
	addBlocks(t, s.site, howto.ID, "Den Zander schuppen.")
	for i := range 24 {
		page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", fmt.Sprintf(`{"title":"Zander %d","parent":"%s","kind":"reference"}`, i, team.ID), sameSite))
		addBlocks(t, s.site, page.ID, "Zander im See.")
	}
	s.send(http.MethodGet, "/api/state", "", plain)
	bobs := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Zander braten","parent":"`+team.ID+`","kind":"how-to"}`, plain))
	addBlocks(t, s.site, bobs.ID, "Bob brät den Zander.")
	bobNotes := decode[apiState](t, s.getWith("/api/state", merged(plain))).Collections[0]
	secret := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Zander geheim","parent":"`+bobNotes.ID+`","kind":"how-to"}`, plain))
	addBlocks(t, s.site, secret.ID, "Bobs Zander-Rezept.")
	s.drain()
	session := mcpSession(t, s.http, annasAgent)

	for name, args := range map[string]map[string]any{"nothing": {}, "blank": {"query": "  "}, "empty list": {"tags": "[]"}} {
		if got, failed := call(t, session, "search", args); !failed || !strings.Contains(got, `{"query":`) {
			t.Errorf("a search without words, %s: %s", name, got)
		}
	}
	got, failed := call(t, session, "search", map[string]any{"q": "Zander"})
	if failed || !strings.HasPrefix(got, "Search for: Zander\n") || !strings.Contains(got, "20 of 26 found. More with offset 20.") ||
		!strings.Contains(got, "Narrow by: ") || !strings.Contains(got, "author: 1007 (Anna Berg, ") {
		t.Errorf("a search under q:\n%s", got)
	}
	if strings.Contains(got, secret.ID) || strings.Contains(got, "geheim") {
		t.Errorf("anna's agent finds bob's private page:\n%s", got)
	}
	if got, _ := call(t, session, "search", map[string]any{"suche": "Zander", "offset": 20}); !strings.Contains(got, "21 to 26 of 26 found.") || !strings.Contains(got, "\n21. [page]") {
		t.Errorf("the next hits:\n%s", got)
	}
	if got, failed := call(t, session, "search", map[string]any{"query": "Zander", "offset": 81}); !failed || !strings.Contains(got, "offset") {
		t.Errorf("an offset beyond the depth: %s", got)
	}
	got, _ = call(t, session, "search", map[string]any{"begriff": "Zander", "kind": "how-to"})
	if !strings.Contains(got, howto.ID) || !strings.Contains(got, bobs.ID) || strings.Contains(got, secret.ID) || !strings.HasSuffix(got, "2 of 2 found.") {
		t.Errorf("by kind:\n%s", got)
	}
	if got, _ := call(t, session, "search", map[string]any{"text": "Zander", "kind": "how-to", "author": "1002"}); !strings.Contains(got, bobs.ID) || strings.Contains(got, howto.ID) {
		t.Errorf("by kind and author:\n%s", got)
	}
	if got, failed := call(t, session, "search", map[string]any{"kind": "recipe"}); !failed || !strings.Contains(got, "kind: one of") {
		t.Errorf("an unknown kind: %s", got)
	}
	got, failed = call(t, session, "search", map[string]any{"kind": "how-to", "changed_days": 7})
	if failed || !strings.HasPrefix(got, "Search for: (no words: newest first)\n") || !strings.HasSuffix(got, "2 of 2 found.") {
		t.Errorf("a filter without words:\n%s", got)
	}
	// Lists in every form agents send.
	for name, types := range map[string]any{"list": []string{"page"}, "string": "page", "words": "page folder", "json in a string": `["page", ""]`} {
		if got, failed := call(t, session, "search", map[string]any{"query": "schuppen", "types": types}); failed || !strings.Contains(got, howto.ID) {
			t.Errorf("types as a %s: %s", name, got)
		}
	}
	if got, failed := call(t, session, "read", map[string]any{"pages": howto.ID + " " + bobs.ID}); failed || !strings.Contains(got, "Zander putzen") || !strings.Contains(got, "Zander braten") {
		t.Errorf("pages as one string: %.300s", got)
	}
	if got, failed := call(t, session, "set_front_matter", map[string]any{"page": howto.ID, "tags": `["fisch","küche"]`}); failed || !strings.Contains(got, "[fisch küche]") {
		t.Errorf("tags as a JSON list in a string: %s", got)
	}
}

// TestMCPAttachmentText: read_file_page reads the text of an attachment of a page by the address list_files names, also
// by the path the page shows it at, and the search names that address for a hit in it. Attack: bob's agent reads
// nothing of an attachment of anna's private page.
func TestMCPAttachmentText(t *testing.T) {
	f := withFiles(t)
	engine := meiliEngine(t)
	log := slog.New(slog.DiscardHandler)
	options := Options{DB: f.db, Store: f.store}
	f.site = newSite(t, options, sample)
	options.Search = search.NewService(engine, TitleFallback(f.db, f.site.store), tenant.Main, log)
	handler, err := New(f.site.store, log, options)
	if err != nil {
		t.Fatal(err)
	}
	f.http = handler
	ctx := tenant.With(context.Background(), tenant.Main)
	indexer := search.NewIndexer(engine, f.db, tenant.Main, log, f.db.SearchSource())
	if err := indexer.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = engine.Drop(context.Background(), tenant.Main) })

	notes := decode[apiState](t, f.get("/api/state")).Collections[0]
	page := decode[apiNode](t, f.send(http.MethodPost, "/api/pages", `{"title":"Wartung","parent":"`+notes.ID+`"}`, sameSite))
	done := decode[finished](t, f.put(nil, `"page":"`+page.ID+`"`, "protokoll.pdf", []byte("%PDF-1.7 scan"), 64))
	a, err := f.db.GetAttachment(inMain(), page.ID, done.Attach, "1007")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.FinishTextJob(inMain(), db.TextJob{Blob: a.Blob, Way: files.TextServer, Account: "1007", ContentType: a.ContentType}, files.TextServer,
		"Deckblatt\fSchranke Nord meldet E-3301.\fAnhang", nil); err != nil {
		t.Fatal(err)
	}
	if err := indexer.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	address := "underdoc:" + page.ID + "#" + done.Attach
	session := mcpSession(t, f.http, annasAgent)
	if got, failed := call(t, session, "list_files", map[string]any{"in": page.ID}); failed || !strings.Contains(got, "protokoll.pdf · application/pdf · ") || !strings.Contains(got, address) {
		t.Errorf("the attachments of the page: %s", got)
	}
	got, failed := call(t, session, "read_file_page", map[string]any{"file": address})
	if failed || !strings.Contains(got, "page 1 of 3") || !strings.Contains(got, "Deckblatt") || !strings.Contains(got, "start, middle and end") {
		t.Errorf("page 1 of the attachment: %s", got)
	}
	for _, ref := range []string{address + "#page=2", "/api/pages/" + page.ID + "/attachments/" + done.Attach + "#page=2"} {
		if got, failed := call(t, session, "read_file_page", map[string]any{"file": ref}); failed || !strings.Contains(got, "E-3301") || strings.Contains(got, "Deckblatt") {
			t.Errorf("page 2 by %s: %s", ref, got)
		}
	}
	if got, failed := call(t, session, "read_file_page", map[string]any{"file": address + "#page=4"}); !failed || !strings.Contains(got, "has 3 pages") {
		t.Errorf("beyond the end: %s", got)
	}
	if got, _ := call(t, session, "search", map[string]any{"query": "E-3301"}); !strings.Contains(got, address+"#page=2") {
		t.Errorf("the search names the attachment: %s", got)
	}
	f.send(http.MethodGet, "/api/state", "", plain)
	bobs := mcpSession(t, f.http, bobsAgent)
	for _, ref := range []string{address, address + "#page=2"} {
		if got, failed := call(t, bobs, "read_file_page", map[string]any{"file": ref}); !failed || got != errNotFound {
			t.Errorf("bob's agent reads anna's attachment by %s: %s", ref, got)
		}
	}
	if got, failed := call(t, session, "read_file_page", map[string]any{"file": "underdoc:" + page.ID + "#a99"}); !failed || got != errNotFound {
		t.Errorf("an attachment that is not there: %s", got)
	}
}

// TestMCPPageImage: a page of a scanned PDF, as a file or attached to a page, comes as its picture, never as the bytes
// of the file; a page of text, a file that is no PDF and a page beyond the end are refused with a word. Attack: bob's
// agent gets no picture of anna's scan.
func TestMCPPageImage(t *testing.T) {
	s := withFiles(t)
	mine := s.root(nil, "user")
	scan := pdftest.Build([]pdftest.Page{{JPEG: pdftest.ScanJPEG(1240, 1754, 400), W: 1240, H: 1754}, {Text: "Typed"}})
	file := decode[finished](t, s.put(nil, `"parent":"`+mine.ID+`"`, "scan.pdf", scan, 64<<10)).ID
	text := decode[finished](t, s.put(nil, `"parent":"`+mine.ID+`"`, "notes.txt", []byte("Plain text."), 64)).ID
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Receipts","parent":"`+notes.ID+`"}`, sameSite))
	attached := decode[finished](t, s.put(nil, `"page":"`+page.ID+`"`, "receipt.pdf", scan, 64<<10)).Attach
	session := mcpSession(t, s.http, annasAgent)
	picture := func(session *mcp.ClientSession, ref string) (*mcp.CallToolResult, string) {
		t.Helper()
		result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "read_file_page", Arguments: map[string]any{"file": ref, "image": true}})
		if err != nil {
			t.Fatal(err)
		}
		var words strings.Builder
		for _, c := range result.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				words.WriteString(tc.Text)
			}
		}
		return result, words.String()
	}
	for _, ref := range []string{"underdoc:" + file, "underdoc:" + page.ID + "#" + attached} {
		result, words := picture(session, ref)
		if result.IsError || len(result.Content) != 2 || !strings.Contains(words, "page 1 as a picture") {
			t.Fatalf("the picture of %s: %s", ref, words)
		}
		img, ok := result.Content[1].(*mcp.ImageContent)
		if !ok || img.MIMEType != "image/jpeg" {
			t.Fatalf("no JPEG for %s: %#v", ref, result.Content[1])
		}
		config, err := jpeg.DecodeConfig(bytes.NewReader(img.Data))
		if err != nil || config.Height != files.ScanImageEdge || bytes.Contains(img.Data, []byte("%PDF")) {
			t.Errorf("the picture of %s: %+v %v", ref, config, err)
		}
	}
	for ref, want := range map[string]string{
		"underdoc:" + file + "#page=2": "no scan",
		"underdoc:" + file + "#page=3": "has 2 pages",
		"underdoc:" + text:             "no PDF",
	} {
		if result, words := picture(session, ref); !result.IsError || !strings.Contains(words, want) {
			t.Errorf("%s: %s", ref, words)
		}
	}
	s.send(http.MethodGet, "/api/state", "", plain)
	bobs := mcpSession(t, s.http, bobsAgent)
	for _, ref := range []string{"underdoc:" + file, "underdoc:" + page.ID + "#" + attached} {
		if result, words := picture(bobs, ref); !result.IsError || words != errNotFound {
			t.Errorf("bob's agent sees anna's scan %s: %s", ref, words)
		}
	}
}

// TestDescriptionInTheBrowserAndThroughMCP: the description of a page has a way in the browser now, so agents set it
// too (T-37); both read it back from the document. Attack: bob, who only reads, and a description too long.
func TestDescriptionInTheBrowserAndThroughMCP(t *testing.T) {
	s, _ := adminSite(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Kasse","parent":"`+team.ID+`","kind":"reference"}`, sameSite))
	got := s.send(http.MethodPut, "/api/objects/"+page.ID+"/description", `{"description":"Die Kassen im Laden."}`, sameSite)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"description":"Die Kassen im Laden."`) {
		t.Fatalf("the browser sets it: %d %s", got.Code, got.Body)
	}
	if doc := decode[apiDocument](t, s.get("/api/doc/"+page.ID)); doc.Description != "Die Kassen im Laden." {
		t.Errorf("the document: %q", doc.Description)
	}
	if got := s.send(http.MethodPut, "/api/objects/"+page.ID+"/description", `{"description":"`+strings.Repeat("x", 121)+`"}`, sameSite); got.Code != http.StatusBadRequest {
		t.Errorf("121 characters = %d", got.Code)
	}
	session := mcpSession(t, s.http, annasAgent)
	if got, failed := call(t, session, "set_front_matter", map[string]any{"page": page.ID, "description": "Kassen, Terminals und Bargeld."}); failed ||
		!strings.Contains(got, `description "Kassen, Terminals und Bargeld."`) {
		t.Errorf("an agent sets it: %s", got)
	}
	if got, failed := call(t, session, "set_front_matter", map[string]any{"page": page.ID, "description": strings.Repeat("x", 121)}); !failed || !strings.Contains(got, "120 characters") {
		t.Errorf("an agent, 121 characters: %s", got)
	}
	s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"tenant","role":"read"}`, sameSite)
	if got := s.send(http.MethodPut, "/api/objects/"+page.ID+"/description", `{"description":"Bob's."}`, plain); got.Code != http.StatusForbidden {
		t.Errorf("bob, who only reads = %d", got.Code)
	}
	if got, failed := call(t, mcpSession(t, s.http, bobsAgent), "set_front_matter", map[string]any{"page": page.ID, "description": "Bob's agent."}); !failed || !strings.Contains(got, "Not allowed") {
		t.Errorf("bob's agent: %s", got)
	}
	if doc := decode[apiDocument](t, s.get("/api/doc/"+page.ID)); doc.Description != "Kassen, Terminals und Bargeld." {
		t.Errorf("a refused description changed it: %q", doc.Description)
	}
}
