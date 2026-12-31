// SPDX-License-Identifier: MIT

package main

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/store"
)

// TestARestoreBesideTheStockPutsAttachmentsOnTheNewPages (T-177): a backup restored into the database it came from finds
// every ID taken, so its pages come beside the stock under new IDs. Their attachments come to the new pages, and the
// texts name them there; the page of the stock keeps its own.
func TestARestoreBesideTheStockPutsAttachmentsOnTheNewPages(t *testing.T) {
	ctx := inMain()
	first, url := database(t)
	anna := account.User{ID: "u-anna", Login: "anna", Name: "Anna", Groups: []string{"admins"}}
	if err := first.SeeAccount(ctx, anna); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s, _ := store.Open(dir)
	space, _ := first.CreateCollection(ctx, anna, "Space", "")
	page, _ := first.CreatePage(ctx, anna, "Page", space.ID)
	shot := putFile(t, first, s, anna.ID, db.UploadTarget{Page: page.ID}, "shot.png", "pixels")
	body := "![shot](" + db.AttachmentPath(page.ID, shot.Attachment) + ")"
	if _, err := first.AddBlock(ctx, page.ID, anna.ID, "", body); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "backup")
	useDatabase(t, url)
	t.Setenv("UNDERDOC_STORE_DIR", dir)
	if code, _, errOut := runCommand(t, "export", out); code != 0 {
		t.Fatalf("export: %q", errOut)
	}
	// The stock changes after the backup: its page gets a second attachment, which the backup does not have.
	putFile(t, first, s, anna.ID, db.UploadTarget{Page: page.ID}, "later.png", "later")

	code, stdout, errOut := runCommand(t, "import", "--backup", "--owner", "anna", out)
	if code != 0 {
		t.Fatalf("restore: %d %q %q", code, stdout, errOut)
	}
	m := regexp.MustCompile(`new id: ` + page.ID + ` was taken or not valid, it is ([0-9a-z]+) now`).FindStringSubmatch(errOut)
	if m == nil {
		t.Fatalf("the page did not get a new id: %q", errOut)
	}
	restored := m[1]
	blocks, err := first.Blocks(ctx, restored, anna.ID)
	if err != nil || len(blocks) != 1 {
		t.Fatalf("the restored page: %v %v", blocks, err)
	}
	if want := "![shot](" + db.AttachmentPath(restored, shot.Attachment) + ")"; blocks[0].Body != want {
		t.Errorf("the restored text: %q, want %q", blocks[0].Body, want)
	}
	a, err := first.GetAttachment(ctx, restored, shot.Attachment, anna.ID)
	if err != nil {
		t.Fatalf("the attachment of the restored page: %v", err)
	}
	old, _ := first.GetAttachment(ctx, page.ID, shot.Attachment, anna.ID)
	if a.Blob != old.Blob || a.Name != "shot.png" {
		t.Errorf("the attachment of the restored page: %+v, want a copy of %+v", a, old)
	}
	if strings.Contains(errOut, "attachment "+shot.Attachment+" of page") {
		t.Errorf("an attachment was left out: %q", errOut)
	}
	// An import of a collection brings no attachments: a copy of the page beside it keeps the addresses as written, on
	// the page that has them.
	code, stdout, errOut = runCommand(t, "import", "--owner", "anna", filepath.Join(out, "Space"), "Space again")
	if code != 0 {
		t.Fatalf("import of the collection: %d %q %q", code, stdout, errOut)
	}
	m = regexp.MustCompile(page.ID + ` was taken or not valid, it is ([0-9a-z]+) now`).FindStringSubmatch(errOut)
	if m == nil {
		t.Fatalf("the copy of the page did not get a new id: %q", errOut)
	}
	if blocks, err := first.Blocks(ctx, m[1], anna.ID); err != nil || len(blocks) != 1 || blocks[0].Body != body {
		t.Errorf("the copy of the page: %v %v, want %q", blocks, err, body)
	}
	// The stock keeps its page as it was.
	stock, _ := first.Attachments(ctx, page.ID, anna.ID)
	if len(stock) != 2 {
		t.Errorf("the page of the stock has %d attachments, want 2", len(stock))
	}
	if blocks, _ := first.Blocks(ctx, page.ID, anna.ID); len(blocks) != 1 || blocks[0].Body != body {
		t.Errorf("the page of the stock: %v", blocks)
	}
}
