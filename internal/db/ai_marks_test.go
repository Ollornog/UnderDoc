// SPDX-License-Identifier: MIT

package db

import (
	"testing"
)

// TestMovingAnAttachmentKeepsItsMark: moving an attachment to the files is no check (T-127). The version it becomes
// carries the mark of an agent's upload; an unmarked attachment makes an unmarked version.
func TestMovingAnAttachmentKeepsItsMark(t *testing.T) {
	db := open(t)
	ctx := inMain()
	if err := db.EnsureRoots(ctx, anna, false, ""); err != nil {
		t.Fatal(err)
	}
	mine := rootOfRole(t, db, anna.ID, RootUser)
	team, _ := db.createShared(ctx, anna, "Team")
	page, _ := db.CreatePage(ctx, anna, "Plan", team.ID)
	marked := upload(t, db, anna.ID, UploadTarget{Page: page.ID}, "shot.png", 7, sha(1)).Attachment
	plain := upload(t, db, anna.ID, UploadTarget{Page: page.ID}, "note.png", 8, sha(2)).Attachment
	if _, err := db.pool.Exec(ctx, "UPDATE attachments SET wider = true WHERE page = $1 AND id = $2", page.ID, marked); err != nil {
		t.Fatal(err)
	}
	wider := func(attachment string) bool {
		t.Helper()
		file, err := db.MoveAttachment(ctx, page.ID, attachment, anna.ID, mine.ID)
		if err != nil {
			t.Fatal(err)
		}
		versions, err := db.FileVersions(ctx, file.ID, anna.ID)
		if err != nil || len(versions) != 1 {
			t.Fatalf("the versions of the moved attachment: %+v %v", versions, err)
		}
		return versions[0].Wider
	}
	if !wider(marked) {
		t.Error("the moved attachment lost the mark of the agent's upload")
	}
	if wider(plain) {
		t.Error("an unmarked attachment became a marked version")
	}
}
