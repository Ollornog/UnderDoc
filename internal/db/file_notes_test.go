// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// notesFile is a file of anna in a shared folder that grants the tenant nothing, with one version.
func notesFile(t *testing.T, db *DB) (Object, Object) {
	t.Helper()
	inbox, err := db.createSharedFiles(inMain(), anna, "Inbox")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(inMain(), inbox.ID, Actor{ID: anna.ID}, ToTenant, "", RoleNone); err != nil {
		t.Fatal(err)
	}
	return inbox, upload(t, db, anna.ID, UploadTarget{Parent: inbox.ID}, "offer.pdf", 10, sha(1)).File
}

// TestFileNotes: notes and a summary of a file (T-59). A summary is for the version current when it is written: it shows
// as old once the file has a newer one. An agent's carries the AI mark, which a change by hand takes away; a change of
// the notes alone leaves the summary as it is.
func TestFileNotes(t *testing.T) {
	db, ctx := setup(t)
	_, file := notesFile(t, db)
	if v, err := db.FileNotes(ctx, file.ID, anna.ID); err != nil || v.Notes != "" || v.Summary != "" || !v.CanEdit || v.Stale {
		t.Fatalf("a file without notes: %+v %v", v, err)
	}
	v, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Summary: ptr("An offer for the roof."), Agent: true})
	if err != nil || !v.SummaryAI || v.SummaryFor != sha(1) || v.Stale || v.ChangedBy != anna.ID || v.ChangedByName != "Anna Berg" {
		t.Fatalf("the summary of an agent: %+v %v", v, err)
	}
	upload(t, db, anna.ID, UploadTarget{File: file.ID}, "offer.pdf", 20, sha(2))
	if v, err := db.FileNotes(ctx, file.ID, anna.ID); err != nil || !v.Stale || !v.SummaryAI || v.Summary != "An offer for the roof." {
		t.Errorf("after a new version the summary is old: %+v %v", v, err)
	}
	// The notes alone: the summary keeps its mark and stays old.
	if v, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Notes: ptr("Ask Bob first.\nThen sign.")}); err != nil ||
		v.Notes != "Ask Bob first.\nThen sign." || !v.SummaryAI || !v.Stale {
		t.Errorf("notes alone: %+v %v", v, err)
	}
	// The same summary sent again is no change of it.
	if v, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Summary: ptr("An offer for the roof.")}); err != nil || !v.SummaryAI || !v.Stale {
		t.Errorf("the same summary again: %+v %v", v, err)
	}
	// By hand: no mark, for the current version.
	v, err = db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Summary: ptr("An offer for the roof, second round.")})
	if err != nil || v.SummaryAI || v.Stale || v.SummaryFor != sha(2) || v.Notes != "Ask Bob first.\nThen sign." {
		t.Errorf("a summary by hand: %+v %v", v, err)
	}
	// Removed: no version to be old against.
	if v, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Summary: ptr(""), Agent: true}); err != nil || v.Summary != "" || v.SummaryAI || v.SummaryFor != "" {
		t.Errorf("a removed summary: %+v %v", v, err)
	}
	if _, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Notes: ptr(strings.Repeat("x", MaxFileNote+1))}); !errors.Is(err, ErrFileNote) {
		t.Errorf("notes too long: %v", err)
	}
	if _, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Summary: ptr("a\x00b")}); !errors.Is(err, ErrFileNote) {
		t.Errorf("a summary with a zero byte: %v", err)
	}
	// Only files have notes.
	page, _ := db.CreatePage(ctx, anna, "Page", "")
	if _, err := db.SetFileNotes(ctx, page.ID, anna.ID, NotesChange{Notes: ptr("x")}); !errors.Is(err, ErrNotFound) {
		t.Errorf("notes of a page: %v", err)
	}
}

// TestFileNotesRights: whoever reads the file reads its notes; whoever may edit it changes them. Every other way is
// refused: a reader, the agent of a reader, a delegated administrator, the admin of a group that only reads, an
// agent kept out by a deny, another tenant.
func TestFileNotesRights(t *testing.T) {
	db, ctx := setup(t)
	inbox, file := notesFile(t, db)
	if _, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Notes: ptr("Anna's notes.")}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, file.ID, Actor{ID: anna.ID}, ToPerson, carl.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	group, err := db.CreateGroup(asPerson(anna), admin, "Readers", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetMember(asPerson(anna), admin, group.ID, bob.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGroupAdmin(asPerson(anna), admin, group.ID, bob.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, file.ID, Actor{ID: anna.ID}, ToGroup, group.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if v, err := db.FileNotes(ctx, file.ID, carl.ID); err != nil || v.Notes != "Anna's notes." || v.CanEdit {
		t.Errorf("carl reads: %+v %v", v, err)
	}
	for name, c := range map[string]struct {
		ctx    context.Context
		viewer string
		want   error
	}{
		"a reader":                        {asPerson(carl), carl.ID, ErrNotAllowed},
		"the agent of a reader":           {asAgent(carl), carl.ID, ErrNotAllowed},
		"a delegated administrator":       {asPerson(dora), dora.ID, ErrNotFound},
		"the admin of a group that reads": {asPerson(bob), bob.ID, ErrNotAllowed},
		"another tenant":                  {tenant.With(context.Background(), "acme"), anna.ID, ErrNotFound},
	} {
		if name == "another tenant" {
			if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.SetFileNotes(c.ctx, file.ID, c.viewer, NotesChange{Notes: ptr("mine now")}); !errors.Is(err, c.want) {
			t.Errorf("%s changes the notes: %v, want %v", name, err, c.want)
		}
		if c.want == ErrNotFound {
			if _, err := db.FileNotes(c.ctx, file.ID, c.viewer); !errors.Is(err, ErrNotFound) {
				t.Errorf("%s reads the notes: %v", name, err)
			}
		}
	}
	// An agent of anna writes, until agents are kept out of the folder.
	if _, err := db.SetFileNotes(asAgent(anna), file.ID, anna.ID, NotesChange{Summary: ptr("By an agent."), Agent: true}); err != nil {
		t.Errorf("anna's agent: %v", err)
	}
	if err := db.SetEntries(ctx, inbox.ID, admin, ToAgents, "", entries(ActWrite, Deny), true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetFileNotes(asAgent(anna), file.ID, anna.ID, NotesChange{Summary: ptr("Again."), Agent: true}); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("anna's agent kept out: %v", err)
	}
	if v, _ := db.FileNotes(ctx, file.ID, anna.ID); v.Notes != "Anna's notes." || v.Summary != "By an agent." {
		t.Errorf("after the refusals: %+v", v)
	}
}

// TestFileNotesPasswords: a new value that looks like a password typed as text is refused, named by field and line,
// unless the change names it as none or a person answered so; a value that was there is not asked about again. What an
// import kept out is never shown and asked about as new.
func TestFileNotesPasswords(t *testing.T) {
	db, ctx := setup(t)
	_, file := notesFile(t, db)
	var plain *PlainNotesError
	_, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Notes: ptr("Door.\nRouter password: hunter2x"), Summary: ptr("ok")})
	if !errors.As(err, &plain) || len(plain.Hits) != 1 || plain.Hits[0] != (NoteHit{Field: "notes", Line: 2}) || strings.Contains(err.Error(), "hunter2x") {
		t.Fatalf("a password in the notes: %v %+v", err, plain)
	}
	if v, _ := db.FileNotes(ctx, file.ID, anna.ID); v.Summary != "" || v.Notes != "" {
		t.Errorf("a refused change saved something: %+v", v)
	}
	if _, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Summary: ptr("api key = abcd1234")}); !errors.As(err, &plain) || plain.Hits[0].Field != "summary" {
		t.Errorf("a password in the summary: %v", err)
	}
	if _, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Notes: ptr("Router password: hunter2x"), Plain: []string{"hunter2x"}}); err != nil {
		t.Errorf("named as none: %v", err)
	}
	if _, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Notes: ptr("Router password: hunter2x\nmore")}); err != nil {
		t.Errorf("the value was there already: %v", err)
	}
	if _, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Summary: ptr("Wifi password: s3cretwifi"), PlainAll: true}); err != nil {
		t.Errorf("answered by a person: %v", err)
	}
	// What an import kept out: never shown, and the same text again is new.
	if _, err := db.pool.Exec(ctx, "UPDATE file_notes SET notes = 'PIN: 4711-2', notes_kept = true WHERE file = $1", file.ID); err != nil {
		t.Fatal(err)
	}
	if v, err := db.FileNotes(ctx, file.ID, anna.ID); err != nil || v.Notes != "" || !v.NotesKept {
		t.Errorf("kept notes are shown: %+v %v", v, err)
	}
	if _, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Notes: ptr("PIN: 4711-2")}); !errors.As(err, &plain) {
		t.Errorf("the kept value written again is not asked about: %v", err)
	}
	if v, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Notes: ptr("No PIN here.")}); err != nil || v.NotesKept || v.Notes != "No PIN here." {
		t.Errorf("new notes replace the kept ones: %+v %v", v, err)
	}
}

// TestFileNotesInParallel: changes of the notes and of the summary at the same time both stay, and a summary written while
// a new version comes is for the version that was current when it was saved.
func TestFileNotesInParallel(t *testing.T) {
	db, ctx := setup(t)
	_, file := notesFile(t, db)
	for round := range 8 {
		var wg sync.WaitGroup
		errs := make([]error, 2)
		notes, summary := fmt.Sprintf("notes %d", round), fmt.Sprintf("summary %d", round)
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, errs[0] = db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Notes: &notes})
		}()
		go func() {
			defer wg.Done()
			_, errs[1] = db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Summary: &summary, Agent: true})
		}()
		wg.Wait()
		if errs[0] != nil || errs[1] != nil {
			t.Fatal(errs)
		}
		if v, _ := db.FileNotes(ctx, file.ID, anna.ID); v.Notes != notes || v.Summary != summary {
			t.Fatalf("round %d lost a change: %+v", round, v)
		}
	}
}
