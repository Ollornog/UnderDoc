// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"testing"
)

// TestAnAgentGivesNoNewTableIDInAReviewedPlace (N9 of review round 8): a new ID of a table is a change of the file, which
// an agent does not make in a reviewed place, as it keeps no table there (KeepTable); an ID a person gave it reads.
func TestAnAgentGivesNoNewTableIDInAReviewedPlace(t *testing.T) {
	db, _ := setup(t)
	_, file := reviewedInbox(t, db)
	given := FileTable{Kind: TableRange, Sheet: "S1", Range: "A1:B1", Anchor: []string{"a", "b"}, FoundBlob: sha(1)}
	if _, fresh, err := db.ChooseTable(asAgent(anna), file.ID, anna.ID, given); !errors.Is(err, ErrReviewed) || fresh {
		t.Fatalf("an agent gives a table of a reviewed file an ID: %v", err)
	}
	if tables, _ := db.FileTables(inMain(), file.ID, anna.ID); len(tables) != 0 {
		t.Errorf("the refused ID is kept: %+v", tables)
	}
	made, fresh, err := db.ChooseTable(asPerson(anna), file.ID, anna.ID, given)
	if err != nil || !fresh {
		t.Fatalf("anna gives it an ID: %v", err)
	}
	if got, fresh, err := db.ChooseTable(asAgent(anna), file.ID, anna.ID, given); err != nil || fresh || got.ID != made.ID {
		t.Errorf("the agent reads the ID anna gave: %+v %v %v", got, fresh, err)
	}
}

// TestAProposedFileComesIntoNoFolderInTheTrash (N10 of review round 8): a folder put into the trash after the proposal
// was read takes no file; the proposal stays, stale, and is accepted once the folder is back.
func TestAProposedFileComesIntoNoFolderInTheTrash(t *testing.T) {
	db, _ := setup(t)
	inbox, _ := reviewedInbox(t, db)
	folder, err := db.CreateFolder(asPerson(anna), anna, "Incoming", inbox.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = proposeUploadOf(t, db, asAgent(anna), UploadTarget{Parent: folder.ID}, "plan.pdf", sha(31))
	id := proposed(t, err)[0]
	p, o, err := db.mayReview(asPerson(anna), id, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Between what Accept read and its transaction, the folder goes to the trash.
	if err := db.Delete(asPerson(anna), folder.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.acceptFile(asPerson(anna), p, o, anna.ID); !errors.Is(err, ErrProposalStale) {
		t.Fatalf("a file came into a folder in the trash: %v", err)
	}
	var left int
	if err := db.pool.QueryRow(inMain(), "SELECT count(*) FROM proposals WHERE id = $1", id).Scan(&left); err != nil || left != 1 {
		t.Fatalf("the proposal is gone: %d %v", left, err)
	}
	if _, err := db.Restore(asPerson(anna), folder.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AcceptProposal(asPerson(anna), id, anna.ID, 0, nil); err != nil {
		t.Errorf("accepted once the folder is back: %v", err)
	}
}
