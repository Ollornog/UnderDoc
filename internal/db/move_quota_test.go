// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"testing"
)

// TestAMoveIntoAnotherRootChecksItsQuota (T-172): a file or a folder moved into another root of the view Files must fit
// the quota of that root, with every version and what lies in the trash below it, as an upload there would. Within one
// root, or into a root with room, it moves; refused, nothing moved.
func TestAMoveIntoAnotherRootChecksItsQuota(t *testing.T) {
	db := open(t)
	ctx := inMain()
	db.SetLimits(Limits{User: 1000, Collection: 50})
	if err := db.EnsureRoots(ctx, anna, true, ""); err != nil {
		t.Fatal(err)
	}
	mine := rootOfRole(t, db, anna.ID, RootUser)
	team, err := db.createSharedFiles(ctx, anna, "Team")
	if err != nil {
		t.Fatal(err)
	}
	upload(t, db, anna.ID, UploadTarget{Parent: team.ID}, "there.pdf", 20, sha(201))
	big := upload(t, db, anna.ID, UploadTarget{Parent: mine.ID}, "big.pdf", 40, sha(202)).File
	folder, err := db.CreateFolder(ctx, anna, "Folder", mine.ID)
	if err != nil {
		t.Fatal(err)
	}
	// 10 bytes in two versions, and 20 more in the trash below the folder: 30 in all.
	small := upload(t, db, anna.ID, UploadTarget{Parent: folder.ID}, "small.pdf", 5, sha(203)).File
	upload(t, db, anna.ID, UploadTarget{File: small.ID}, "small.pdf", 5, sha(204))
	trashed := upload(t, db, anna.ID, UploadTarget{Parent: folder.ID}, "trashed.pdf", 20, sha(205)).File
	if err := db.Delete(ctx, trashed.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	inside, err := db.CreateFolder(ctx, anna, "Inside", mine.ID)
	if err != nil {
		t.Fatal(err)
	}
	where := func(id string) string {
		t.Helper()
		o, err := db.Object(ctx, id, anna.ID)
		if err != nil {
			t.Fatal(err)
		}
		return o.Parent
	}

	// 20 + 40 passes the 50 of the collection.
	if _, err := db.Move(ctx, big.ID, anna.ID, team.ID, ""); !errors.Is(err, ErrQuota) {
		t.Errorf("a file larger than the room of the collection moves there: %v", err)
	}
	if got := where(big.ID); got != mine.ID {
		t.Errorf("refused, the file lies in %s", got)
	}
	// 20 + 30 does not fit into 45, the trash and every version counted; it fits into 50.
	if err := db.SetQuota(ctx, team.ID, 45); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Move(ctx, folder.ID, anna.ID, team.ID, ""); !errors.Is(err, ErrQuota) {
		t.Errorf("a folder whose files and trash pass the room of the collection moves there: %v", err)
	}
	if err := db.SetQuota(ctx, team.ID, 50); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Move(ctx, folder.ID, anna.ID, team.ID, ""); err != nil {
		t.Errorf("a folder that fits does not move: %v", err)
	}
	if r := rootUsed(t, db, team.ID); r != 50 {
		t.Errorf("the collection uses %d after the move, want 50", r)
	}
	// Back home, within the root of its own and into one with room, a file moves whatever its size.
	if _, err := db.Move(ctx, big.ID, anna.ID, inside.ID, ""); err != nil {
		t.Errorf("a move within one root: %v", err)
	}
	if err := db.SetQuota(ctx, team.ID, 1000); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Move(ctx, big.ID, anna.ID, team.ID, ""); err != nil {
		t.Errorf("a move into a root with room: %v", err)
	}
}

// rootUsed is what the files below a root take, as its quota counts them.
func rootUsed(t *testing.T, db *DB, rootID string) int64 {
	t.Helper()
	n, err := used(inMain(), db.pool, rootID)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
