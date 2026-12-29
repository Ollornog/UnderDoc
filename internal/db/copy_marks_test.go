// SPDX-License-Identifier: MIT

package db

import (
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// TestCopyKeepsTheMarksOfAgents: copying is no check (T-110). The copy of a page keeps the hints of changes by agents
// nobody checked, with whom the agent worked for and whether it wrote after reading what fewer may read, and the marks of
// its attachments; the copy of a file keeps the mark of the version it starts with.
func TestCopyKeepsTheMarksOfAgents(t *testing.T) {
	db := open(t)
	ctx := inMain()
	agent, wider, person := asAgent(anna), WithWider(asAgent(anna)), asPerson(anna)
	team, _ := db.createShared(ctx, anna, "Team")
	guide, _ := db.CreatePageOf(person, anna, "Restore", team.ID, "", pagekind.HowTo)
	first, _ := db.AddBlock(person, guide.ID, anna.ID, "", "Open the backup.")
	second, _ := db.AddBlock(person, guide.ID, anna.ID, first.ID, "Copy the files.")
	gone, _ := db.AddBlock(person, guide.ID, anna.ID, second.ID, "Sleep.")
	mine, _ := db.AddBlock(person, guide.ID, anna.ID, gone.ID, "By a person.")
	if _, err := db.EditBlock(wider, guide.ID, first.ID, anna.ID, "Open the backup of 5000."); err != nil {
		t.Fatal(err)
	}
	if _, err := db.EditBlock(agent, guide.ID, second.ID, anna.ID, "Copy all files."); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteBlock(agent, guide.ID, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	att := upload(t, db, anna.ID, UploadTarget{Page: guide.ID}, "plan.png", 4, sha(3)).Attachment
	plain := upload(t, db, anna.ID, UploadTarget{Page: guide.ID}, "note.png", 4, sha(4)).Attachment
	if _, err := db.pool.Exec(ctx, "UPDATE attachments SET wider = true WHERE page = $1 AND id = $2", guide.ID, att); err != nil {
		t.Fatal(err)
	}
	before, err := db.AIChanges(ctx, guide.ID, anna.ID)
	if err != nil || len(before) != 3 {
		t.Fatalf("the original: %+v %v", before, err)
	}
	// The original time is kept, not the time of copying.
	then := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	if _, err := db.pool.Exec(ctx, "UPDATE ai_changes SET at = $2 WHERE page = $1", guide.ID, then); err != nil {
		t.Fatal(err)
	}

	made, err := db.Copy(asPerson(bob), guide.ID, bob.ID, team.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	check := func(step, page string) []AIChange {
		t.Helper()
		changes, err := db.AIChanges(ctx, page, bob.ID)
		if err != nil {
			t.Fatal(err)
		}
		one, two := changeOf(t, changes, first.ID), changeOf(t, changes, second.ID)
		if len(changes) != 2 || one == nil || two == nil || changeOf(t, changes, mine.ID) != nil {
			t.Fatalf("%s: the hints of the two blocks that are there: %+v", step, changes)
		}
		if !one.Wider || two.Wider {
			t.Errorf("%s: the mark of reading narrower content: %+v %+v", step, one, two)
		}
		for _, c := range []*AIChange{one, two} {
			if c.By != "Anna Berg" || !c.At.Equal(then) || c.Deleted {
				t.Errorf("%s: by whom and when: %+v", step, c)
			}
		}
		return changes
	}
	changes := check("the copy", made.ID)
	// The block is new in the copy: there is no earlier text here.
	diff, err := db.ChangeOf(asPerson(bob), made.ID, first.ID, bob.ID)
	if err != nil || diff.Before != "" || diff.Older || diff.Now != "Open the backup of 5000." || diff.By != "Anna Berg" {
		t.Errorf("the diff in the copy: %+v %v", diff, err)
	}
	again, err := db.Copy(asPerson(bob), made.ID, bob.ID, team.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	check("a copy of the copy", again.ID)
	atts, err := db.Attachments(ctx, made.ID, bob.ID)
	if err != nil || len(atts) != 2 {
		t.Fatalf("the attachments: %+v %v", atts, err)
	}
	for _, a := range atts {
		if a.Wider != (a.ID == att) || a.ID != att && a.ID != plain {
			t.Errorf("the mark of an attachment: %+v", a)
		}
	}
	// Checking the copy leaves the original open.
	one := changeOf(t, changes, first.ID)
	if err := db.CheckChange(asPerson(bob), made.ID, first.ID, bob.ID, one.Head); err != nil {
		t.Fatalf("checking the copy: %v", err)
	}
	if left, _ := db.AIChanges(ctx, guide.ID, anna.ID); changeOf(t, left, first.ID) == nil {
		t.Errorf("the hint of the original went with the check of the copy: %+v", left)
	}
	// A further change of an agent on the copy is by the person that agent works for, not the one of the copy.
	if _, err := db.EditBlock(asAgent(bob), made.ID, second.ID, bob.ID, "Copy them again."); err != nil {
		t.Fatal(err)
	}
	after, _ := db.AIChanges(ctx, made.ID, bob.ID)
	if c := changeOf(t, after, second.ID); c == nil || c.By != "Bob" || c.At.Equal(then) {
		t.Errorf("a later change of an agent: %+v", c)
	}
}

// TestCopyKeepsTheMarkOfAFileVersion: the copy of a file starts with its current content and keeps the mark that version
// has (T-110); a mark of an older version does not mark newer content.
func TestCopyKeepsTheMarkOfAFileVersion(t *testing.T) {
	db, ctx := setup(t)
	inbox, file := notesFile(t, db)
	marked := func(fileID string) bool {
		t.Helper()
		versions, err := db.FileVersions(ctx, fileID, anna.ID)
		if err != nil || len(versions) == 0 {
			t.Fatalf("versions: %v", err)
		}
		return versions[0].Wider
	}
	mark := func() {
		t.Helper()
		if _, err := db.pool.Exec(ctx, "UPDATE file_versions SET wider = true WHERE file = $1", file.ID); err != nil {
			t.Fatal(err)
		}
	}
	cp := func() string {
		t.Helper()
		made, err := db.Copy(asPerson(anna), file.ID, anna.ID, inbox.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		return made.ID
	}
	mark()
	if !marked(cp()) {
		t.Error("the copy of a marked version is not marked")
	}
	upload(t, db, anna.ID, UploadTarget{File: file.ID}, "offer.pdf", 20, sha(2))
	if marked(cp()) {
		t.Error("a mark of an older version marks the copy of newer content")
	}
}
