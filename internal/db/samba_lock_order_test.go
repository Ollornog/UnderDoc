// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"testing"
	"time"
)

// endOf reads the answer of a writer started beside the test, or fails after 30 seconds.
func endOf(t *testing.T, what string, done chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(30 * time.Second):
		t.Fatalf("%s did not end", what)
		return nil
	}
}

// holdCounter holds the counter of the storage of the tenant (migration 021) in a transaction of the test, so a writer
// that comes to it waits there with everything it locked before; rolled back, the writers go on.
func holdCounter(t *testing.T, db *DB) func() {
	t.Helper()
	held := begin(t, db)
	tag, err := held.Exec(inMain(), "SELECT 1 FROM tenant_storage FOR UPDATE")
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("the counter of the tenant is held: %v %v", tag, err)
	}
	return func() {
		if err := held.Rollback(inMain()); err != nil {
			t.Fatal(err)
		}
	}
}

// TestASambaFileInTheRootAndAnUploadBelowIt (B-39, second path of B-32): a file over Samba into the root of a library
// locks the root and then takes the counter of the storage (addVersion). An upload ending below the root, as a new file
// in a subfolder or as a new version of a file there, takes the counter (DELETE FROM uploads) and then holds the space
// for key share (insertObject, addVersion): with the root locked FOR UPDATE that was a deadlock (40P01). adopt runs
// between the two steps of the upload; the file over Samba starts there and waits for the counter.
func TestASambaFileInTheRootAndAnUploadBelowIt(t *testing.T) {
	for _, into := range []string{"a new file in a subfolder", "a new version of a file in a subfolder"} {
		t.Run(into, func(t *testing.T) {
			db, ctx := setup(t)
			lib, err := db.CreateFileCollection(ctx, anna, "Library")
			if err != nil {
				t.Fatal(err)
			}
			folder, err := db.CreateFolder(ctx, anna, "Folder", lib.ID)
			if err != nil {
				t.Fatal(err)
			}
			target := UploadTarget{Parent: folder.ID}
			if into == "a new version of a file in a subfolder" {
				target = UploadTarget{File: upload(t, db, anna.ID, UploadTarget{Parent: folder.ID}, "old.txt", 4, sha(90)).File.ID}
			}
			u, err := db.StartUpload(ctx, anna.ID, target, "up.txt", 4)
			if err != nil {
				t.Fatal(err)
			}
			if err := db.Received(ctx, u.ID, anna.ID, 0, 4); err != nil {
				t.Fatal(err)
			}
			samba := make(chan error, 1)
			adopt := func() error {
				go func() {
					_, err := db.ShareNewFile(ctx, anna.ID, lib.ID, "smb.txt", sha(97), 4, "text/plain")
					samba <- err
				}()
				untilWaiting(t, db, 1, samba)
				return nil
			}
			if _, err := db.FinishUpload(ctx, u.ID, anna.ID, sha(98), 4, "text/plain", adopt); err != nil {
				t.Errorf("the upload: %v", err)
			}
			if err := endOf(t, "the file over Samba", samba); err != nil {
				t.Errorf("the file over Samba: %v", err)
			}
		})
	}
}

// TestAnAgentsUploadIntoAReviewedFolderAndASambaFile (B-39): an upload of an agent into a reviewed folder becomes a
// proposal (proposeUpload). It takes the counter (DELETE FROM uploads) and then the folder for key share, by the foreign
// key of its row in proposals. A file over Samba into the same folder locks it and then takes the counter: FOR UPDATE
// let no key share through, a deadlock.
func TestAnAgentsUploadIntoAReviewedFolderAndASambaFile(t *testing.T) {
	db, _ := setup(t)
	inbox, _ := reviewedInbox(t, db)
	agent := asAgent(anna)
	u, err := db.StartUpload(agent, anna.ID, UploadTarget{Parent: inbox.ID}, "plan.pdf", 10)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Received(inMain(), u.ID, anna.ID, 0, 10); err != nil {
		t.Fatal(err)
	}
	samba := make(chan error, 1)
	adopt := func() error {
		go func() {
			_, err := db.ShareNewFile(asPerson(anna), anna.ID, inbox.ID, "smb.pdf", sha(97), 10, "application/pdf")
			samba <- err
		}()
		untilWaiting(t, db, 1, samba)
		return nil
	}
	_, err = db.FinishUpload(agent, u.ID, anna.ID, sha(98), 10, "application/pdf", adopt)
	var p *Proposed
	if !errors.As(err, &p) {
		t.Errorf("the upload of the agent waits as a proposal: %v", err)
	}
	if err := endOf(t, "the file over Samba", samba); err != nil {
		t.Errorf("the file over Samba: %v", err)
	}
}

// TestAcceptingAFileIntoASubfolderAndASambaFileInTheRoot (B-39): accepting a proposed file locks its folder, takes the
// counter (DELETE FROM proposals) and then holds the space for key share as it makes the file. A file over Samba into
// the root of the library locks the root and then takes the counter. The accept comes to the counter first and waits
// there, held by the test; the file over Samba comes after it.
func TestAcceptingAFileIntoASubfolderAndASambaFileInTheRoot(t *testing.T) {
	db, ctx := setup(t)
	lib, err := db.CreateFileCollection(ctx, anna, "Library")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := db.CreateFolder(ctx, anna, "Inbox", lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetReviewed(asPerson(anna), folder.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	_, err = proposeUploadOf(t, db, asAgent(anna), UploadTarget{Parent: folder.ID}, "plan.pdf", sha(91))
	var p *Proposed
	if !errors.As(err, &p) || len(p.IDs) == 0 {
		t.Fatalf("the upload of the agent waits: %v", err)
	}
	release := holdCounter(t, db)
	accept, samba := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := db.Accept(asPerson(anna), p.IDs[0], anna.ID, 0, nil)
		accept <- err
	}()
	untilWaiting(t, db, 1, accept)
	go func() {
		_, err := db.ShareNewFile(asPerson(anna), anna.ID, lib.ID, "smb.pdf", sha(97), 10, "application/pdf")
		samba <- err
	}()
	untilWaiting(t, db, 2, accept, samba)
	release()
	for what, done := range map[string]chan error{"the accept": accept, "the file over Samba": samba} {
		if err := endOf(t, what, done); err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
	if kids, err := db.Children(asPerson(anna), folder.ID, anna.ID); err != nil || len(kids) != 1 || kids[0].Title != "plan.pdf" {
		t.Errorf("the accepted file is in the folder: %v %v", titles(kids), err)
	}
}

// TestASambaFileAndAnUploadOfTheSameNameMakeOneFile (B-39): what the lock of the folder is for. A file over Samba checks
// that nothing in the folder has its name and then makes it; an upload of the same name ending there meanwhile must
// wait, then find the file and become its new version. FOR NO KEY UPDATE holds it back as FOR UPDATE did, at the lock
// of its folder. A transaction of the test holds the space, which stops the file over Samba after its check, before it
// makes the file.
func TestASambaFileAndAnUploadOfTheSameNameMakeOneFile(t *testing.T) {
	db, ctx := setup(t)
	lib, err := db.CreateFileCollection(ctx, anna, "Library")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := db.CreateFolder(ctx, anna, "Folder", lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	u, err := db.StartUpload(ctx, anna.ID, UploadTarget{Parent: folder.ID}, "same.txt", 4)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Received(ctx, u.ID, anna.ID, 0, 4); err != nil {
		t.Fatal(err)
	}
	held := begin(t, db)
	if _, err := held.Exec(inMain(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", lib.ID); err != nil {
		t.Fatal(err)
	}
	samba, finish := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := db.ShareNewFile(ctx, anna.ID, folder.ID, "same.txt", sha(97), 4, "text/plain")
		samba <- err
	}()
	untilWaiting(t, db, 1, samba)
	go func() {
		_, err := db.FinishUpload(ctx, u.ID, anna.ID, sha(98), 4, "text/plain", func() error { return nil })
		finish <- err
	}()
	untilWaiting(t, db, 2, samba, finish)
	if err := held.Rollback(inMain()); err != nil {
		t.Fatal(err)
	}
	for what, done := range map[string]chan error{"the file over Samba": samba, "the upload": finish} {
		if err := endOf(t, what, done); err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
	kids, err := db.Children(ctx, folder.ID, anna.ID)
	if err != nil || len(kids) != 1 {
		t.Fatalf("one file of the name: %v %v", titles(kids), err)
	}
	if versions, err := db.FileVersions(ctx, kids[0].ID, anna.ID); err != nil || len(versions) != 2 {
		t.Errorf("the upload is the second version of the file over Samba: %d versions, %v", len(versions), err)
	}
}

// TestARenameAndAMoveOfAFolderWaitForAFileOverSamba (B-39): the folder of a file over Samba is locked while the name is
// checked and the file made; since B-39 FOR NO KEY UPDATE, which a rename or a move of the folder, each locking it FOR
// NO KEY UPDATE itself, still waits for. The file over Samba is held at the counter, after its lock of the folder.
func TestARenameAndAMoveOfAFolderWaitForAFileOverSamba(t *testing.T) {
	for _, change := range []string{"a rename", "a move"} {
		t.Run(change, func(t *testing.T) {
			db, ctx := setup(t)
			lib, err := db.CreateFileCollection(ctx, anna, "Library")
			if err != nil {
				t.Fatal(err)
			}
			folder, err := db.CreateFolder(ctx, anna, "Folder", lib.ID)
			if err != nil {
				t.Fatal(err)
			}
			other, err := db.CreateFolder(ctx, anna, "Other", lib.ID)
			if err != nil {
				t.Fatal(err)
			}
			upload(t, db, anna.ID, UploadTarget{Parent: lib.ID}, "seed.txt", 4, sha(80))
			release := holdCounter(t, db)
			samba, changed := make(chan error, 1), make(chan error, 1)
			go func() {
				_, err := db.ShareNewFile(ctx, anna.ID, folder.ID, "smb.txt", sha(97), 4, "text/plain")
				samba <- err
			}()
			untilWaiting(t, db, 1, samba)
			go func() {
				var err error
				if change == "a rename" {
					_, err = db.Rename(ctx, folder.ID, anna.ID, "Renamed")
				} else {
					_, err = db.Move(ctx, folder.ID, anna.ID, other.ID, "")
				}
				changed <- err
			}()
			// The change must wait for the file over Samba: ended before, it did not.
			untilWaiting(t, db, 2, samba, changed)
			release()
			for what, done := range map[string]chan error{"the file over Samba": samba, change: changed} {
				if err := endOf(t, what, done); err != nil {
					t.Errorf("%s: %v", what, err)
				}
			}
			kids, err := db.Children(ctx, folder.ID, anna.ID)
			if err != nil || len(kids) != 1 || kids[0].Title != "smb.txt" {
				t.Errorf("the file over Samba is in the folder: %v %v", titles(kids), err)
			}
		})
	}
}
