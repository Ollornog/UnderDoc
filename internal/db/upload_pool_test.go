// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// uploadsAtOnce finishes eight uploads at once on a pool of four, each into a folder of its own that has a file of the
// name already, as the account of by. The share is asked about every file, through the pool as the real one does.
func uploadsAtOnce(t *testing.T, reviewed bool, by func(context.Context) context.Context, want func(error) bool) {
	t.Helper()
	var library string
	var guard sync.Once
	atOnce(t, "upload", func(t *testing.T, db *DB, ctx context.Context, i int) func(context.Context, *DB) error {
		t.Helper()
		if i == 0 {
			lib, err := db.CreateFileCollection(ctx, anna, "Library")
			if err != nil {
				t.Fatal(err)
			}
			library = lib.ID
		}
		folder, err := db.CreateFolder(ctx, anna, "Inbox "+string(rune('a'+i)), library)
		if err != nil {
			t.Fatal(err)
		}
		upload(t, db, anna.ID, UploadTarget{Parent: folder.ID}, "report.pdf", 10, sha(2*i+1))
		if reviewed {
			if err := db.SetReviewed(asPerson(anna), folder.ID, Actor{ID: anna.ID}, true); err != nil {
				t.Fatal(err)
			}
		}
		u, err := db.StartUpload(ctx, anna.ID, UploadTarget{Parent: folder.ID}, "report.pdf", 10)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Received(ctx, u.ID, anna.ID, 0, 10); err != nil {
			t.Fatal(err)
		}
		return func(ctx context.Context, db *DB) error {
			guard.Do(func() { db.SetFileGuard(shareThatReads(db)) })
			_, err := db.FinishUpload(by(ctx), u.ID, anna.ID, sha(2*i+2), 10, "application/pdf", func() error { return nil })
			if want(err) {
				return nil
			}
			return errors.Join(errors.New("unexpected"), err)
		}
	})
}

// shareThatReads is a guard that reads the database on its own, as the share does, and finds nothing open.
func shareThatReads(db *DB) func(context.Context, string) error {
	return func(ctx context.Context, _ string) error {
		var one int
		return db.pool.QueryRow(ctx, "SELECT 1").Scan(&one)
	}
}

// TestManyUploadsAtOnceOnASmallPool (B-80): finishing an upload that becomes a new version asks nothing of the pool
// while its transaction holds locks.
func TestManyUploadsAtOnceOnASmallPool(t *testing.T) {
	uploadsAtOnce(t, false, func(ctx context.Context) context.Context { return ctx },
		func(err error) bool { return err == nil })
}

// TestManyUploadsOfAnAgentAtOnceOnASmallPool (B-80): the same where the upload of an agent waits as a proposal.
func TestManyUploadsOfAnAgentAtOnceOnASmallPool(t *testing.T) {
	agent := func(ctx context.Context) context.Context {
		user := anna
		user.AuthKind = account.AuthOAuth
		return account.With(ctx, user)
	}
	uploadsAtOnce(t, true, agent,
		func(err error) bool { var p *Proposed; return errors.As(err, &p) })
}

// TestAFileThatCameSinceTheShareWasAskedIsTriedAgain (B-80): the share is asked before the transaction; a file of the
// name that appears in between is not written over unasked. The finishing goes again, asks about it and goes through.
func TestAFileThatCameSinceTheShareWasAskedIsTriedAgain(t *testing.T) {
	db, ctx := setup(t)
	lib, err := db.CreateFileCollection(ctx, anna, "Library")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := db.CreateFolder(ctx, anna, "Inbox", lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	u, err := db.StartUpload(ctx, anna.ID, UploadTarget{Parent: folder.ID}, "late.pdf", 10)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Received(ctx, u.ID, anna.ID, 0, 10); err != nil {
		t.Fatal(err)
	}
	var asked []string
	db.SetFileGuard(func(_ context.Context, objectID string) error {
		asked = append(asked, objectID)
		return nil
	})
	holder := asOwner(t, db)
	hold, err := holder.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hold.Exec(context.Background(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", folder.ID); err != nil {
		t.Fatal(err)
	}
	// The file over the share waits for the folder first, the upload behind it, having found no file of the name.
	share, done := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := db.ShareNewFile(asPerson(anna), anna.ID, folder.ID, "late.pdf", sha(91), 10, "application/pdf")
		share <- err
	}()
	untilWaiting(t, db, 1, share)
	taken := 0
	adopt := func() error { taken++; return nil }
	var finished Finished
	go func() {
		var err error
		finished, err = db.FinishUpload(ctx, u.ID, anna.ID, sha(92), 10, "application/pdf", adopt)
		done <- err
	}()
	untilWaiting(t, db, 2, share, done)
	if err := hold.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := <-share; err != nil {
		t.Fatalf("the file over the share: %v", err)
	}
	if err := <-done; err != nil || finished.Version != 2 || taken != 1 {
		t.Fatalf("want a second version with the bytes taken once, got %d %v, taken %d", finished.Version, err, taken)
	}
	if !slices.Contains(asked, finished.File.ID) {
		t.Errorf("the share was not asked about the file written to: %q", asked)
	}
}

// TestARefusedNewVersionIsLogged (B-80): a refusal by a deny met inside the transaction is logged, once, although the
// transaction is undone; also where the upload is an agent's and would wait as a proposal.
func TestARefusedNewVersionIsLogged(t *testing.T) {
	for _, c := range []struct {
		name     string
		reviewed bool
		by       func(account.User) context.Context
	}{{"a person", false, asPerson}, {"an agent", true, asAgent}} {
		t.Run(c.name, func(t *testing.T) {
			db, ctx := setup(t)
			lib, err := db.CreateFileCollection(ctx, anna, "Library")
			if err != nil {
				t.Fatal(err)
			}
			folder, err := db.CreateFolder(ctx, anna, "Inbox", lib.ID)
			if err != nil {
				t.Fatal(err)
			}
			file := upload(t, db, anna.ID, UploadTarget{Parent: folder.ID}, "report.pdf", 10, sha(1)).File
			if err := db.SetGrant(ctx, folder.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleEdit); err != nil {
				t.Fatal(err)
			}
			if err := db.SetEntries(ctx, file.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, map[string]string{ActWrite: Deny}, false); err != nil {
				t.Fatal(err)
			}
			if c.reviewed {
				if err := db.SetReviewed(asPerson(anna), folder.ID, Actor{ID: anna.ID}, true); err != nil {
					t.Fatal(err)
				}
			}
			u, err := db.StartUpload(ctx, bob.ID, UploadTarget{Parent: folder.ID}, "report.pdf", 10)
			if err != nil {
				t.Fatal(err)
			}
			if err := db.Received(ctx, u.ID, bob.ID, 0, 10); err != nil {
				t.Fatal(err)
			}
			_, err = db.FinishUpload(c.by(bob), u.ID, bob.ID, sha(2), 10, "application/pdf", func() error { return nil })
			if !errors.Is(err, ErrNotAllowed) {
				t.Fatalf("want ErrNotAllowed, got %v", err)
			}
			var n int
			if err := asOwner(t, db).QueryRow(context.Background(), "SELECT count(*) FROM audit_log WHERE action = $1 AND actor = $2 AND object = $3",
				LogRefused, bob.ID, file.ID).Scan(&n); err != nil || n != 1 {
				t.Errorf("want one refusal in the log, got %d %v", n, err)
			}
		})
	}
}
