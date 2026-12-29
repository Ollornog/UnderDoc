// SPDX-License-Identifier: MIT

package share

import (
	"os"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// TestSambaInAReviewedPlace (T-125, T-35): people use the share, so in a reviewed folder Bob's save over SMB is a version
// of his at once; a service account is an agent wherever it writes, so nothing it changes there is taken: its save,
// rename, move and deletion go back on disk, its new file and folder stay there without becoming objects; while the same
// service account saves in a folder that is not reviewed.
func TestSambaInAReviewedPlace(t *testing.T) {
	f := setup(t)
	ctx := inMain()
	// A service account as the gate passes one on, allowed by its lasting ID (B-3).
	svc := account.User{ID: "77", RemoteID: "77", Login: "sync-bot", Name: "Sync bot", AuthKind: account.AuthAPIKey, Kind: account.KindService}
	bound, err := f.db.BindGate(ctx, svc)
	if err != nil {
		t.Fatal(err)
	}
	svc.ID = bound.ID
	if err := f.db.SetServiceAccounts(ctx, []string{svc.RemoteID}); err != nil {
		t.Fatal(err)
	}
	f.password(svc)
	admin := db.Actor{ID: anna.ID}
	for _, who := range []string{bob.ID, svc.ID} {
		if err := f.db.SetGrant(ctx, f.company.ID, admin, db.ToPerson, who, db.RoleEdit); err != nil {
			t.Fatal(err)
		}
	}
	person := account.With(ctx, account.User{ID: anna.ID, Login: anna.Login, Name: anna.Name, AuthKind: account.AuthSession})
	guides, err := f.db.CreateFolder(person, anna, "Guides", f.company.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.SetReviewed(person, guides.ID, admin, true); err != nil {
		t.Fatal(err)
	}
	open, err := f.db.CreateFolder(person, anna, "Open", f.company.ID)
	if err != nil {
		t.Fatal(err)
	}
	held := f.upload(anna.ID, guides.ID, "restore.txt", "one")
	free := f.upload(anna.ID, open.ID, "notes.txt", "one")
	f.sync()

	f.write("Guides/restore.txt", "two, by Bob")
	f.h.wrote("bob", f.path("Guides/restore.txt"))
	f.sync()
	if v := f.versions(held.ID); len(v) != 2 || v[0].Author != bob.ID || f.current(held.ID) != "two, by Bob" {
		t.Fatalf("Bob's save in the reviewed folder: %+v", v)
	}

	f.write("Guides/restore.txt", "three, by the bot")
	f.h.wrote("sync-bot", f.path("Guides/restore.txt"))
	f.write("Guides/new.txt", "made by the bot")
	f.h.wrote("sync-bot", f.path("Guides/new.txt"))
	f.sync()
	if v := f.versions(held.ID); len(v) != 2 || f.current(held.ID) != "two, by Bob" {
		t.Errorf("the bot's save in the reviewed folder was taken: %+v", v)
	}
	if got := f.read("Guides/restore.txt"); got != "two, by Bob" {
		t.Errorf("the refused save is not put back on disk: %q", got)
	}
	if _, err := os.Stat(f.path("Guides/new.txt")); err != nil {
		t.Errorf("the refused new file stays on disk, as anything new the database does not take: %v", err)
	}
	if kids, err := f.db.Children(ctx, guides.ID, anna.ID); err != nil || len(kids) != 1 {
		t.Errorf("the bot's new file in the reviewed folder became an object: %+v %v", kids, err)
	}

	if err := os.Rename(f.path("Guides/restore.txt"), f.path("Guides/renamed.txt")); err != nil {
		t.Fatal(err)
	}
	f.h.wrote("sync-bot", f.path("Guides/renamed.txt"))
	f.sync()
	if o, err := f.db.Object(ctx, held.ID, anna.ID); err != nil || o.Title != "restore.txt" || f.read("Guides/restore.txt") != "two, by Bob" {
		t.Errorf("the bot's rename in the reviewed folder was taken: %+v %v", o, err)
	}
	// A new folder, a move and a deletion by the bot.
	if err := os.Mkdir(f.path("Guides/Drafts"), 0o770); err != nil {
		t.Fatal(err)
	}
	f.h.wrote("sync-bot", f.path("Guides/Drafts"))
	f.sync()
	if kids, err := f.db.Children(ctx, guides.ID, anna.ID); err != nil || len(kids) != 1 {
		t.Errorf("the bot's new folder in the reviewed folder became an object: %+v %v", kids, err)
	}
	if err := os.Rename(f.path("Guides/restore.txt"), f.path("Open/restore.txt")); err != nil {
		t.Fatal(err)
	}
	f.h.wrote("sync-bot", f.path("Open/restore.txt"))
	f.sync()
	if o, err := f.db.Object(ctx, held.ID, anna.ID); err != nil || o.Parent != guides.ID || f.read("Guides/restore.txt") != "two, by Bob" {
		t.Errorf("the bot's move out of the reviewed folder was taken: %+v %v", o, err)
	}
	if err := os.Remove(f.path("Guides/restore.txt")); err != nil {
		t.Fatal(err)
	}
	f.h.wrote("sync-bot", f.path("Guides/restore.txt"))
	f.sync()
	if o, err := f.db.Object(ctx, held.ID, anna.ID); err != nil || o.Title != "restore.txt" || f.read("Guides/restore.txt") != "two, by Bob" {
		t.Errorf("the bot's deletion in the reviewed folder was taken: %+v %v", o, err)
	}
	if p, err := f.db.Proposals(person, held.ID, anna.ID); err != nil || len(p) != 0 {
		t.Errorf("a change over SMB is refused, not proposed: %+v %v", p, err)
	}
	f.write("Open/notes.txt", "two, by the bot")
	f.h.wrote("sync-bot", f.path("Open/notes.txt"))
	f.sync()
	if v := f.versions(free.ID); len(v) != 2 || v[0].Author != svc.ID || f.current(free.ID) != "two, by the bot" {
		t.Errorf("the bot's save in a folder that is not reviewed: %+v", v)
	}
}
