// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// marks are the marks of agents' writes on the notes of a file, as its owner reads them.
func marks(t *testing.T, db *DB, fileID string) (notes, summary bool) {
	t.Helper()
	v, err := db.FileNotes(inMain(), fileID, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	return v.NotesWider, v.SummaryWider
}

// TestFileNotesWider: an agent's change of the notes of a file after reading what fewer may read is marked per field
// (T-88). No later change of an agent takes the mark away, not even one that empties the field; a person's change of the
// field ends its mark and leaves the other. A person is never marked.
func TestFileNotesWider(t *testing.T) {
	db, _ := setup(t)
	_, file := notesFile(t, db)
	wider := WithWider(asAgent(anna))
	set := func(c context.Context, change NotesChange) {
		t.Helper()
		change.Agent = change.Agent || requestAgent(c)
		if _, err := db.SetFileNotes(c, file.ID, anna.ID, change); err != nil {
			t.Fatal(err)
		}
	}
	want := func(step string, notes, summary bool) {
		t.Helper()
		if n, s := marks(t, db, file.ID); n != notes || s != summary {
			t.Errorf("%s: notes %v, summary %v; want %v, %v", step, n, s, notes, summary)
		}
	}
	set(asAgent(anna), NotesChange{Notes: ptr("From the chat.")})
	want("without the mark of the request", false, false)
	set(wider, NotesChange{Summary: ptr("Salaries: 5000.")})
	want("a marked summary", false, true)
	set(asAgent(anna), NotesChange{Summary: ptr("Salaries: five thousand."), Notes: ptr("More.")})
	want("a later change of an agent", false, true)
	// A request of an agent counts as one whatever the change says.
	if _, err := db.SetFileNotes(asAgent(anna), file.ID, anna.ID, NotesChange{Summary: ptr("Again.")}); err != nil {
		t.Fatal(err)
	}
	want("an agent that does not say it is one", false, true)
	set(asAgent(anna), NotesChange{Summary: ptr("")})
	want("an agent empties the field", false, true)
	set(wider, NotesChange{Notes: ptr("5000.")})
	want("marked notes", true, true)
	set(asPerson(anna), NotesChange{Notes: ptr("By hand.")})
	want("a person changes the notes", false, true)
	// The same text again is no change.
	set(asPerson(anna), NotesChange{Summary: ptr("")})
	want("a person sends the summary as it is", false, true)
	set(asPerson(anna), NotesChange{Summary: ptr("By hand.")})
	want("a person changes the summary", false, false)
	set(WithWider(asPerson(anna)), NotesChange{Notes: ptr("A person after all.")})
	want("a person is never marked", false, false)
}

// TestCheckFileNotes: a person who may edit the file takes the marks off in the browser, about the state they saw
// (T-88). Every other way is refused and leaves them.
func TestCheckFileNotes(t *testing.T) {
	db, ctx := setup(t)
	_, file := notesFile(t, db)
	if err := db.SetGrant(ctx, file.ID, Actor{ID: anna.ID}, ToPerson, carl.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetFileNotes(WithWider(asAgent(anna)), file.ID, anna.ID, NotesChange{Notes: ptr("5000."), Summary: ptr("Pay."), Agent: true}); err != nil {
		t.Fatal(err)
	}
	seen := func() time.Time {
		t.Helper()
		v, err := db.FileNotes(ctx, file.ID, anna.ID)
		if err != nil {
			t.Fatal(err)
		}
		return v.Changed
	}
	state := seen()
	keyed := anna
	keyed.AuthKind = account.AuthAPIKey
	password := anna
	password.AuthKind = account.AuthAppPassword
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		ctx    context.Context
		viewer string
		want   error
	}{
		"an agent":          {asAgent(anna), anna.ID, ErrAgent},
		"an API key":        {account.With(inMain(), keyed), anna.ID, ErrAgent},
		"an app password":   {account.With(inMain(), password), anna.ID, ErrAgent},
		"no request":        {inMain(), anna.ID, ErrSession},
		"a reader":          {asPerson(carl), carl.ID, ErrNotAllowed},
		"a stranger":        {asPerson(dora), dora.ID, ErrNotFound},
		"another tenant":    {account.With(tenant.With(context.Background(), "acme"), account.User{ID: anna.ID, AuthKind: account.AuthSession}), anna.ID, ErrNotFound},
		"another's session": {asPerson(carl), anna.ID, ErrSession},
	} {
		if err := db.CheckFileNotes(c.ctx, file.ID, c.viewer, state); !errors.Is(err, c.want) {
			t.Errorf("%s checks the notes: %v, want %v", name, err, c.want)
		}
	}
	if n, s := marks(t, db, file.ID); !n || !s {
		t.Fatalf("the marks after the refusals: %v %v", n, s)
	}
	// An agent changes them after the person looked: that state is not checked any more.
	if _, err := db.SetFileNotes(asAgent(anna), file.ID, anna.ID, NotesChange{Notes: ptr("Something else."), Agent: true}); err != nil {
		t.Fatal(err)
	}
	if err := db.CheckFileNotes(asPerson(anna), file.ID, anna.ID, state); !errors.Is(err, ErrNotesChanged) {
		t.Errorf("a state that is gone: %v", err)
	}
	if n, s := marks(t, db, file.ID); !n || !s {
		t.Errorf("the marks after a late check: %v %v", n, s)
	}
	if err := db.CheckFileNotes(asPerson(anna), file.ID, anna.ID, seen()); err != nil {
		t.Fatalf("anna checks: %v", err)
	}
	if n, s := marks(t, db, file.ID); n || s {
		t.Errorf("the marks after the check: %v %v", n, s)
	}
	if err := db.CheckFileNotes(asPerson(anna), file.ID, anna.ID, seen()); !errors.Is(err, ErrNotFound) {
		t.Errorf("nothing to check: %v", err)
	}
}

// TestCheckFileNotesBesideAChange: a check that runs beside a change of an agent decides on what the change leaves: it
// finds nothing of the state it names and takes no mark.
func TestCheckFileNotesBesideAChange(t *testing.T) {
	db, ctx := setup(t)
	_, file := notesFile(t, db)
	if _, err := db.SetFileNotes(WithWider(asAgent(anna)), file.ID, anna.ID, NotesChange{Notes: ptr("5000."), Agent: true}); err != nil {
		t.Fatal(err)
	}
	v, err := db.FileNotes(ctx, file.ID, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := tx.Exec(ctx, "UPDATE file_notes SET notes = 'new', changed = clock_timestamp() WHERE file = $1", file.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- db.CheckFileNotes(asPerson(anna), file.ID, anna.ID, v.Changed) }()
	select {
	case err := <-done:
		t.Fatalf("the check did not wait for the change: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, ErrNotesChanged) {
		t.Errorf("the check beside a change: %v", err)
	}
	if n, _ := marks(t, db, file.ID); !n {
		t.Error("the check took the mark of a state it never saw")
	}
}

// TestCopyCarriesTheMarksOfNotes: copying is no check (T-88): the copy of a marked file is marked.
func TestCopyCarriesTheMarksOfNotes(t *testing.T) {
	db, ctx := setup(t)
	_, file := notesFile(t, db)
	if _, err := db.SetFileNotes(WithWider(asAgent(anna)), file.ID, anna.ID, NotesChange{Notes: ptr("5000."), Agent: true}); err != nil {
		t.Fatal(err)
	}
	archive, err := db.createSharedFiles(ctx, anna, "Archive")
	if err != nil {
		t.Fatal(err)
	}
	made, err := db.Copy(asPerson(anna), file.ID, anna.ID, archive.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if n, s := marks(t, db, made.ID); !n || s {
		t.Errorf("the marks of the copy: %v %v", n, s)
	}
}
