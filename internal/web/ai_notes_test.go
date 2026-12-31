// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/search"
)

// The summary and notes of files as sources of an answer (T-163, ADR-44, docs/ai.md).

// noted writes the summary and notes of a file as anna, a password typed as text in them saved as typed.
func (s *aiFilesSite) noted(fileID, summary, notes string) {
	s.t.Helper()
	if _, err := s.db.SetFileNotes(inMain(), fileID, "1007", db.NotesChange{Summary: &summary, Notes: &notes, PlainAll: true}); err != nil {
		s.t.Fatal(err)
	}
}

// fieldDoc is the record the index keeps for the summary or the notes of a file.
func fieldDoc(fileID, heading string) search.Doc {
	return search.Doc{Object: fileID, Type: search.TypeFile, Title: "hit", Heading: heading}
}

// A hit in the summary or the notes of a file gives the model that field, a hit in its text the text, and the source
// says which; a file without a text of its own, such as a picture, is a source through its summary. A password typed
// into the notes never reaches the model.
func TestAnAnswerFromTheNotesOfAFile(t *testing.T) {
	s := withAIFiles(t)
	company := s.files.root(nil, db.RootTenant)
	plan := s.file(`"parent":"`+company.ID+`"`, "plan.txt", "The plan, markertext.")
	s.noted(plan, "About the gate, markersummary.", "Call the vendor, markernotes.\n\nRouter password: hunter2note")
	picture := decode[finished](t, s.files.put(nil, `"parent":"`+company.ID+`"`, "gate.png", []byte("\x89PNG picture"), 1<<16)).ID
	s.noted(picture, "The barrier in the north, markerpicture.", "")
	s.model.Reply = obedient

	for _, c := range []struct {
		name        string
		doc         search.Doc
		title, sent string
		never       []string
	}{
		{"notes", fieldDoc(plan, search.HeadingNotes), "plan.txt › Notes", "markernotes", []string{"markertext", "markersummary"}},
		{"summary", fieldDoc(plan, search.HeadingSummary), "plan.txt › Summary", "markersummary", []string{"markertext", "markernotes"}},
		{"text", fileDoc(plan), "plan.txt", "markertext", []string{"markersummary", "markernotes"}},
		// A sheet of this name has an anchor: it is the text of the file, not its notes.
		{"sheet", search.Doc{Object: plan, Type: search.TypeFile, Title: "hit", Heading: "Notes", Anchor: "Notes!A1:B2"}, "plan.txt",
			"markertext", []string{"markernotes"}},
		{"picture", fieldDoc(picture, search.HeadingSummary), "gate.png › Summary", "markerpicture", nil},
	} {
		s.engine.setDocs(c.doc)
		before := len(s.model.Requests())
		code, answer, raw := s.ask("What about the gate?", nil)
		sent := s.model.Requests()[before:]
		if code != http.StatusOK || len(sent) != 1 || !strings.Contains(sent[0].Body, c.sent) || strings.Contains(sent[0].Body, "hunter2note") {
			t.Fatalf("%s: %d %s", c.name, code, raw)
		}
		for _, word := range c.never {
			if strings.Contains(sent[0].Body, word) {
				t.Errorf("%s: %s reached the model", c.name, word)
			}
		}
		if len(answer.Sources) != 1 || answer.Sources[0].ID != c.doc.Object || answer.Sources[0].Title != c.title || !answer.Sources[0].Cited {
			t.Errorf("%s: the sources %+v", c.name, answer.Sources)
		}
	}

	s.engine.setDocs(fieldDoc(plan, search.HeadingNotes))
	got, failed := call(t, mcpSession(t, s.http, bobsAgent), "ask_ai", map[string]any{"question": "What about the gate?"})
	if failed || !strings.Contains(got, "[1] plan.txt › Notes underdoc:"+plan+" · cited\n") || strings.Contains(got, "hunter2note") {
		t.Errorf("over MCP:\n%s", got)
	}
}

// The summary and notes are read as the file is: of a file denied to the person, of one no agent reads and of one in the
// trash neither reaches the model, not as text, title, source or address.
func TestHiddenNotesNeverShow(t *testing.T) {
	s := withAIFiles(t)
	company := s.files.root(nil, db.RootTenant)
	file := func(name, word string) string {
		id := s.file(`"parent":"`+company.ID+`"`, name, "Nothing in the text.")
		s.noted(id, "Summary "+word+"summary.", "Notes "+word+"notes.")
		return id
	}
	denied := file("a-titledenied.txt", "markerdenied")
	if got := s.send(http.MethodPut, "/api/objects/"+denied+"/grants", `{"kind":"person","who":"1002","actions":{"read":"deny"}}`, sameSite).Code; got != http.StatusNoContent {
		t.Fatalf("deny for bob: %d", got)
	}
	noAgents := file("b-titlenoagents.txt", "markernoagents")
	if got := s.send(http.MethodPut, "/api/objects/"+noAgents+"/grants", `{"kind":"agents","actions":{"read":"deny"}}`, sameSite).Code; got != http.StatusNoContent {
		t.Fatalf("no agents: %d", got)
	}
	trashed := file("c-titletrashed.txt", "markertrashed")
	if got := s.send(http.MethodDelete, "/api/objects/"+trashed, "", sameSite).Code; got >= 300 {
		t.Fatalf("to the trash: %d", got)
	}
	s.model.Reply = obedient
	var docs []search.Doc
	for _, id := range []string{denied, noAgents, trashed} {
		docs = append(docs, fieldDoc(id, search.HeadingNotes))
	}
	never := []string{"markerdenied", "titledenied", denied, "markernoagents", "titlenoagents", noAgents, "markertrashed", "titletrashed", trashed}
	for name, headers := range map[string]map[string]string{"bob": plain, "anna": nil} {
		for _, heading := range []string{search.HeadingNotes, search.HeadingSummary} {
			for i := range docs {
				docs[i].Heading = heading
			}
			s.engine.setDocs(docs...)
			before := len(s.model.Requests())
			_, answer, raw := s.ask("What do the notes say?", headers)
			sent := s.model.Requests()[before:]
			if name == "bob" {
				if answer.Notice != aiNothing || len(sent) != 0 {
					t.Errorf("bob, %s: %s", heading, raw)
				}
				continue
			}
			// Anna reads the file denied to bob, never what her agents may not.
			want := "markerdenied" + strings.ToLower(heading)
			if len(sent) != 1 || !strings.Contains(sent[0].Body, want) {
				t.Fatalf("anna, %s: %s", heading, raw)
			}
			var ids []string
			for _, src := range answer.Sources {
				ids = append(ids, src.ID)
			}
			if !slices.Equal(ids, []string{denied}) {
				t.Errorf("anna, %s: the sources %v", heading, ids)
			}
			for _, word := range never[3:] {
				if strings.Contains(sent[0].Body, word) || strings.Contains(raw, word) {
					t.Errorf("anna, %s: %s reached the model or the answer", heading, word)
				}
			}
		}
	}
	got, _ := call(t, mcpSession(t, s.http, bobsAgent), "ask_ai", map[string]any{"question": "What do the notes say?"})
	for _, word := range never {
		if strings.Contains(got, word) {
			t.Errorf("bob's agent: %s reached it:\n%s", word, got)
		}
	}
}
