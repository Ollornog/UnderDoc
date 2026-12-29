// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestAHiddenAttachmentThroughBackup: UnderDoc's own backup keeps the horizon of the attachments of a page (T-67).
// carl began to read a page after a block that showed old.pdf went; restored into an empty database, with its files as
// the command line brings them after it, the page shows him new.pdf alone and anna both, as before.
func TestAHiddenAttachmentThroughBackup(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	carl := account.User{ID: "u-carl", Login: "carl", Name: "Carl"}
	first := open(t)
	if err := first.SeeAccount(ctx, carl); err != nil {
		t.Fatal(err)
	}
	space := must[db.Object](t)(first.CreateCollection(ctx, anna, "Space", ""))
	page := must[db.Object](t)(first.CreatePage(ctx, anna, "Page", space.ID))
	attach := func(name string, n int) string {
		t.Helper()
		u := must[db.Upload](t)(first.StartUpload(ctx, anna.ID, db.UploadTarget{Page: page.ID}, name, 4))
		if err := first.Received(ctx, u.ID, anna.ID, 0, 4); err != nil {
			t.Fatal(err)
		}
		return must[db.Finished](t)(first.FinishUpload(ctx, u.ID, anna.ID, fmt.Sprintf("%064x", n), 4, "application/pdf", func() error { return nil })).Attachment
	}
	old, shown := attach("old.pdf", 81), attach("new.pdf", 82)
	gone := must[db.Block](t)(first.AddBlock(ctx, page.ID, anna.ID, "", "![old]("+db.AttachmentPath(page.ID, old)+")"))
	must[db.Block](t)(first.AddBlock(ctx, page.ID, anna.ID, gone.ID, "![new]("+db.AttachmentPath(page.ID, shown)+")"))
	if err := first.DeleteBlock(ctx, page.ID, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := first.SetEntries(ctx, page.ID, db.Actor{ID: anna.ID}, db.ToPerson, carl.ID, map[string]string{db.ActRead: db.Allow}, false); err != nil {
		t.Fatal(err)
	}
	names := func(database *db.DB, pageID, viewer string) string {
		t.Helper()
		var out []string
		for _, a := range must[[]db.Attachment](t)(database.Attachments(ctx, pageID, viewer)) {
			out = append(out, a.Name)
		}
		return strings.Join(out, ",")
	}
	if got := names(first, page.ID, carl.ID); got != "new.pdf" {
		t.Fatalf("before the backup carl is listed %s", got)
	}
	files := backupFS(t, first, true)
	roots, attachments, err := first.AllFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	second := open(t)
	if err := second.SeeAccount(ctx, carl); err != nil {
		t.Fatal(err)
	}
	restored, err := Restore(ctx, second, files, "anna")
	if err != nil {
		t.Fatal(err)
	}
	if id := restored.Renamed[page.ID]; id != "" && id != page.ID {
		t.Fatalf("restored into an empty database, the page has a new ID %s", id)
	}
	if _, err := second.ImportFiles(ctx, "anna", roots, attachments, func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	for viewer, want := range map[string]string{carl.ID: "new.pdf", anna.ID: "old.pdf,new.pdf"} {
		if got := names(second, page.ID, viewer); got != want {
			t.Errorf("after the restore %s is listed %s, want %s", viewer, got, want)
		}
	}
	if slices.Contains(strings.Split(names(second, page.ID, carl.ID), ","), "old.pdf") {
		t.Error("the restore opened the old attachment to carl")
	}
}
