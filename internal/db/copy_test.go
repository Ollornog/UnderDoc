// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestCopyTakesTheTreeAndTheBlocks(t *testing.T) {
	db := open(t)
	ctx := inMain()
	team, _ := db.createShared(ctx, anna, "Team")
	a, _ := db.CreatePage(ctx, anna, "A", team.ID)
	if _, err := db.CreatePage(ctx, anna, "B", team.ID); err != nil {
		t.Fatal(err)
	}
	kid, _ := db.CreatePage(ctx, anna, "Kid", a.ID)
	first, _ := db.AddBlock(ctx, a.ID, anna.ID, "", "## Plan")
	if _, err := db.AddBlock(ctx, a.ID, anna.ID, first.ID, "Two switches."); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteBlock(ctx, a.ID, first.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddBlock(ctx, kid.ID, anna.ID, "", "Below."); err != nil {
		t.Fatal(err)
	}
	made, err := db.Copy(ctx, a.ID, bob.ID, team.ID, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if made.Title != "A (copy)" || made.Owner != bob.ID || made.Kind != KindPage {
		t.Errorf("the copy: %+v", made)
	}
	if got := order(t, db, team.ID); !slices.Equal(got, []string{"A", "A (copy)", "B"}) {
		t.Errorf("the copy lies right after A: %q", got)
	}
	blocks, _ := db.Blocks(ctx, made.ID, bob.ID)
	if len(blocks) != 1 || blocks[0].ID != "b2" || blocks[0].Body != "Two switches." {
		t.Errorf("the blocks keep their IDs: %+v", blocks)
	}
	if versions, _ := db.Versions(ctx, made.ID, bob.ID, 10); len(versions) != 1 || versions[0].Author != "Bob" || versions[0].Block != "b2" {
		t.Errorf("the copy starts its own history, by the one who copied: %+v", versions)
	}
	// The next block of the copy does not take an ID the original has given out.
	if added, _ := db.AddBlock(ctx, made.ID, bob.ID, "", "New."); added.ID != "b3" {
		t.Errorf("the next block of the copy is %q", added.ID)
	}
	kids, _ := db.Children(ctx, made.ID, bob.ID)
	if len(kids) != 1 || kids[0].Title != "Kid" || kids[0].Owner != bob.ID {
		t.Fatalf("the child is copied as it is: %+v", kids)
	}
	if got, _ := db.Blocks(ctx, kids[0].ID, bob.ID); len(got) != 1 || got[0].Body != "Below." {
		t.Errorf("the blocks of the child: %+v", got)
	}
	if blocks, _ := db.Blocks(ctx, a.ID, anna.ID); len(blocks) != 1 {
		t.Errorf("the original is untouched: %+v", blocks)
	}
	if _, err := db.Copy(ctx, made.ID, bob.ID, team.ID, ""); err != nil {
		t.Errorf("a copy of a copy: %v", err)
	}
	if got := order(t, db, team.ID); got[0] != "A (copy) (copy)" {
		t.Errorf("the copy of the copy is first: %q", got)
	}
	long := strings.Repeat("x", 200)
	if got := copyTitle(long); len([]rune(got)) != 200 || !strings.HasSuffix(got, " (copy)") {
		t.Errorf("a long title stays within 200: %d", len([]rune(got)))
	}
}

func TestCopyFollowsAccessAndLimits(t *testing.T) {
	db := open(t)
	ctx := inMain()
	team, _ := db.createShared(ctx, anna, "Team")
	archive, _ := db.createShared(ctx, anna, "Archive")
	a, _ := db.CreatePage(ctx, anna, "A", team.ID)
	kid, _ := db.CreatePage(ctx, anna, "Kid", a.ID)
	if err := setLevel(db, archive.ID, "read"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Copy(ctx, a.ID, bob.ID, archive.ID, ""); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob copies into a collection he may only read: %v", err)
	}
	if _, err := db.Copy(ctx, a.ID, anna.ID, kid.ID, ""); !errors.Is(err, ErrPlace) {
		t.Errorf("A into its own child: %v", err)
	}
	if _, err := db.Copy(ctx, a.ID, anna.ID, "", ""); !errors.Is(err, ErrPlace) {
		t.Errorf("a page at the top: %v", err)
	}
	annasNotes, _ := db.Collections(ctx, anna.ID)
	secret, _ := db.CreatePage(ctx, anna, "Secret", annasNotes[0].ID)
	if _, err := db.Copy(ctx, secret.ID, bob.ID, team.ID, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob copies a page of Anna's private notes: %v", err)
	}
	if _, err := db.Copy(ctx, team.ID, anna.ID, "", ""); err != nil {
		t.Errorf("a collection at the top: %v", err)
	}
	copyLimit = 1
	defer func() { copyLimit = MaxCopy }()
	if _, err := db.Copy(ctx, a.ID, anna.ID, team.ID, ""); !errors.Is(err, ErrTooMany) {
		t.Errorf("more than the limit: %v", err)
	}
}

// TestCopyCarriesThePageFields: a copy keeps the fields of a page (T-79), of the pages below it too; the network plan
// files stay the same files, by their address.
func TestCopyCarriesThePageFields(t *testing.T) {
	db := open(t)
	ctx := inMain()
	team, _ := db.createShared(ctx, anna, "Team")
	a, _ := db.CreatePage(ctx, anna, "A", team.ID)
	kid, _ := db.CreatePage(ctx, anna, "Kid", a.ID)
	full := Fields{Category: "network", By: "Anna", Plus: People{"AB", "CD"}, Status: "open", NetPlan: "underdoc:abc123", NetPlanTarget: "file:target.yaml"}
	if _, err := db.SetPageFields(ctx, a.ID, anna.ID, full); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetPageFields(ctx, kid.ID, anna.ID, Fields{Status: "done"}); err != nil {
		t.Fatal(err)
	}
	made, err := db.Copy(ctx, a.ID, bob.ID, team.ID, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := db.PageFields(ctx, made.ID, bob.ID); err != nil || !reflect.DeepEqual(got, full) {
		t.Errorf("the fields of the copy: %+v %v", got, err)
	}
	kids, _ := db.Children(ctx, made.ID, bob.ID)
	if len(kids) != 1 {
		t.Fatalf("the child is copied: %+v", kids)
	}
	if got, err := db.PageFields(ctx, kids[0].ID, bob.ID); err != nil || got.Status != "done" {
		t.Errorf("the fields of the child: %+v %v", got, err)
	}
}

// TestCopyCarriesTheNotesOfFiles: a copy of a file, or of a folder with files, has their notes and summary (T-86): the
// AI mark stays, a summary of an older version stays old, and the copy is its copier's change. A field an import kept in
// its record is not copied, as the copy has no record; the originals stay as they are.
func TestCopyCarriesTheNotesOfFiles(t *testing.T) {
	db, ctx := setup(t)
	inbox, file := notesFile(t, db)
	if _, err := db.SetFileNotes(ctx, file.ID, anna.ID, NotesChange{Summary: ptr("An offer for the roof."), Notes: ptr("Sign it."), Agent: true}); err != nil {
		t.Fatal(err)
	}
	upload(t, db, anna.ID, UploadTarget{File: file.ID}, "offer.pdf", 20, sha(2))
	archive, _ := db.createSharedFiles(ctx, anna, "Archive")
	made, err := db.Copy(ctx, file.ID, anna.ID, archive.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	v, err := db.FileNotes(ctx, made.ID, anna.ID)
	if err != nil || v.Notes != "Sign it." || v.Summary != "An offer for the roof." || !v.SummaryAI || v.SummaryFor != sha(1) || !v.Stale ||
		v.ChangedBy != anna.ID {
		t.Errorf("the notes of the copy: %+v %v", v, err)
	}
	// Within a folder that is copied, by another person.
	sub, err := db.createSharedFiles(ctx, bob, "Bobs")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, inbox.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	folder, err := db.Copy(ctx, inbox.ID, bob.ID, sub.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	kids, _ := db.Children(ctx, folder.ID, bob.ID)
	if len(kids) != 1 {
		t.Fatalf("the file is in the copy: %+v", kids)
	}
	if v, err := db.FileNotes(ctx, kids[0].ID, bob.ID); err != nil || v.Notes != "Sign it." || v.ChangedBy != bob.ID {
		t.Errorf("notes within a copied folder: %+v %v", v, err)
	}
	// A kept field is in the record of the source only: the copy has none of it, the other field stays.
	if _, err := db.pool.Exec(ctx, "UPDATE file_notes SET notes = '', notes_kept = true WHERE file = $1", file.ID); err != nil {
		t.Fatal(err)
	}
	kept, err := db.Copy(ctx, file.ID, anna.ID, archive.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := db.FileNotes(ctx, kept.ID, anna.ID); err != nil || v.NotesKept || v.Notes != "" || v.Summary != "An offer for the roof." {
		t.Errorf("a kept field is not copied: %+v %v", v, err)
	}
	if _, err := db.pool.Exec(ctx, "UPDATE file_notes SET summary = '', summary_ai = false, summary_for = '', summary_kept = true WHERE file = $1", file.ID); err != nil {
		t.Fatal(err)
	}
	empty, err := db.Copy(ctx, file.ID, anna.ID, archive.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM file_notes WHERE file = $1", empty.ID).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("nothing to keep, no row: %d %v", rows, err)
	}
	if v, err := db.FileNotes(ctx, file.ID, anna.ID); err != nil || !v.NotesKept || !v.SummaryKept {
		t.Errorf("the original is untouched: %+v %v", v, err)
	}
}
