// SPDX-License-Identifier: MIT

package db

import (
	"testing"
	"time"
)

// TestAnUploadAndAWriterOfItsPageInBothOrders (B-25): an upload into a page ends (FinishUpload) while someone writes a
// block of that page (EditBlock). The writer holds the page and then changes the size of the tenant, which takes the
// counter of its storage (migration 021); the end of an upload takes the counter as it drops its row in uploads, and the
// page only after that, for the number of the attachment. Whichever comes first, the other waits for it and both get
// through. The space of the page is held at first, so both are on their way at the same moment.
func TestAnUploadAndAWriterOfItsPageInBothOrders(t *testing.T) {
	for _, order := range []string{"the writer first", "the upload first"} {
		t.Run(order, func(t *testing.T) {
			db, ctx := setup(t)
			space, _ := db.CreateCollection(ctx, anna, "Space", "")
			page, _ := db.CreatePage(ctx, anna, "Page", space.ID)
			b, err := db.AddBlock(ctx, page.ID, anna.ID, "", "Before.")
			if err != nil {
				t.Fatal(err)
			}
			u, err := db.StartUpload(ctx, anna.ID, UploadTarget{Page: page.ID}, "p.png", 4)
			if err != nil {
				t.Fatal(err)
			}
			if err := db.Received(ctx, u.ID, anna.ID, 0, 4); err != nil {
				t.Fatal(err)
			}
			held := begin(t, db)
			if _, err := held.Exec(inMain(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", space.ID); err != nil {
				t.Fatal(err)
			}
			edit, finish := make(chan error, 1), make(chan error, 1)
			write := func() {
				go func() {
					_, err := db.EditBlock(ctx, page.ID, b.ID, anna.ID, "After, and longer than before.")
					edit <- err
				}()
			}
			end := func() {
				go func() {
					_, err := db.FinishUpload(ctx, u.ID, anna.ID, sha(96), 4, "image/png", func() error { return nil })
					finish <- err
				}()
			}
			if order == "the writer first" {
				write()
				untilWaiting(t, db, 1, edit)
				end()
			} else {
				end()
				untilWaiting(t, db, 1, finish)
				write()
			}
			untilWaiting(t, db, 2, edit, finish)
			if err := held.Rollback(inMain()); err != nil {
				t.Fatal(err)
			}
			for what, done := range map[string]chan error{"the writer": edit, "the upload": finish} {
				select {
				case err := <-done:
					if err != nil {
						t.Errorf("%s: %v", what, err)
					}
				case <-time.After(30 * time.Second):
					t.Fatalf("%s did not end", what)
				}
			}
			if all, err := db.Attachments(ctx, page.ID, anna.ID); err != nil || len(all) != 1 {
				t.Errorf("the page has %d attachments (%v), want the upload", len(all), err)
			}
		})
	}
}
