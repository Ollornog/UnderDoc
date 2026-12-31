// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// TestAPictureGoesAlongWithItsBlock (T-175): a block moved into another page takes copies of the attachments it shows
// there, under new IDs, and its text names them. Who began to read the new page after the move sees them; the first
// page keeps its attachments as history. An attachment whose number begins like another's is not mixed up with it.
func TestAPictureGoesAlongWithItsBlock(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	from, _ := db.CreatePage(ctx, anna, "From", space.ID)
	to, _ := db.CreatePage(ctx, anna, "To", space.ID)
	var ids []string
	for i := range 10 {
		ids = append(ids, upload(t, db, anna.ID, UploadTarget{Page: from.ID}, "p"+string(rune('a'+i))+".png", int64(i+1), sha(70+i)).Attachment)
	}
	first, tenth := ids[0], ids[9]
	if first != "a1" || tenth != "a10" {
		t.Fatalf("attachments %v", ids)
	}
	other, _ := db.CreatePage(ctx, anna, "Other", space.ID)
	foreign := upload(t, db, anna.ID, UploadTarget{Page: other.ID}, "f.png", 3, sha(90)).Attachment
	body := "![p](" + AttachmentPath(from.ID, tenth) + ") and ![q](" + AttachmentPath(from.ID, first) + "?v=1) and " +
		"![p again](" + AttachmentPath(from.ID, tenth) + ") and ![f](" + AttachmentPath(other.ID, foreign) + ")"
	b, err := db.AddBlock(ctx, from.ID, anna.ID, "", body)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	moved, err := db.MoveBlockTo(ctx, from.ID, b.ID, anna.ID, to.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, carl.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	// The tenth came first in the text, so it is a1 of the new page, the first a2.
	want := "![p](" + AttachmentPath(to.ID, "a1") + ") and ![q](" + AttachmentPath(to.ID, "a2") + "?v=1) and " +
		"![p again](" + AttachmentPath(to.ID, "a1") + ") and ![f](" + AttachmentPath(other.ID, foreign) + ")"
	if got := pageText(t, db, to.ID, anna.ID); len(got) != 1 || got[0] != moved+":"+want {
		t.Fatalf("the moved block: %q, want %q", got, want)
	}
	for id, was := range map[string]string{"a1": tenth, "a2": first} {
		old, err := db.GetAttachment(ctx, from.ID, was, anna.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, who := range []string{anna.ID, bob.ID, carl.ID} {
			a, err := db.GetAttachment(ctx, to.ID, id, who)
			if err != nil {
				t.Fatalf("%s opens %s of the new page: %v", who, id, err)
			}
			if a.Blob != old.Blob || a.Size != old.Size || a.Name != old.Name || a.ContentType != old.ContentType || a.Author != old.Author {
				t.Errorf("%s of the new page is %+v, want a copy of %+v", id, a, old)
			}
		}
	}
	all, err := db.Attachments(ctx, to.ID, anna.ID)
	if err != nil || len(all) != 2 {
		t.Errorf("the new page has %d attachments (%v), want 2", len(all), err)
	}
	// The first page keeps them all, as history to whoever came later.
	for _, id := range ids {
		if _, err := db.GetAttachment(ctx, from.ID, id, anna.ID); err != nil {
			t.Errorf("%s of the first page: %v", id, err)
		}
	}
	for who, sees := range map[string]bool{bob.ID: true, carl.ID: false} {
		if _, err := db.GetAttachment(ctx, from.ID, tenth, who); (err == nil) != sees {
			t.Errorf("%s opens the picture on the first page: %v", who, err)
		}
	}
}

// TestASectionTakesItsPicturesAlong: the pictures of every block of a moved section go along.
func TestASectionTakesItsPicturesAlong(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	from, _ := db.CreatePage(ctx, anna, "From", space.ID)
	to, _ := db.CreatePage(ctx, anna, "To", space.ID)
	picture := upload(t, db, anna.ID, UploadTarget{Page: from.ID}, "p.png", 4, sha(91)).Attachment
	head, err := db.AddBlock(ctx, from.ID, anna.ID, "", "## Steps")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddBlock(ctx, from.ID, anna.ID, head.ID, "![p]("+AttachmentPath(from.ID, picture)+")"); err != nil {
		t.Fatal(err)
	}
	ids, err := db.MoveSectionTo(ctx, from.ID, head.ID, anna.ID, to.ID, "")
	if err != nil || len(ids) != 2 {
		t.Fatalf("moved %v: %v", ids, err)
	}
	got := pageText(t, db, to.ID, anna.ID)
	if len(got) != 2 || got[1] != ids[1]+":![p]("+AttachmentPath(to.ID, "a1")+")" {
		t.Fatalf("the new page: %q", got)
	}
	if _, err := db.GetAttachment(ctx, to.ID, "a1", anna.ID); err != nil {
		t.Errorf("the picture on the new page: %v", err)
	}
}

// TestAPictureWithoutRoomKeepsTheBlockWhereItIs: the copies count against the quota of the tenant. Without room for
// them the move is refused, and nothing moved.
func TestAPictureWithoutRoomKeepsTheBlockWhereItIs(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	from, _ := db.CreatePage(ctx, anna, "From", space.ID)
	to, _ := db.CreatePage(ctx, anna, "To", space.ID)
	picture := upload(t, db, anna.ID, UploadTarget{Page: from.ID}, "p.png", 40, sha(92)).Attachment
	b, err := db.AddBlock(ctx, from.ID, anna.ID, "", "![p]("+AttachmentPath(from.ID, picture)+")")
	if err != nil {
		t.Fatal(err)
	}
	db.SetLimits(Limits{Tenant: 79})
	if _, err := db.MoveBlockTo(ctx, from.ID, b.ID, anna.ID, to.ID, ""); !errors.Is(err, ErrQuota) {
		t.Fatalf("a move without room: %v, want ErrQuota", err)
	}
	if got := pageText(t, db, from.ID, anna.ID); len(got) != 1 || !strings.HasPrefix(got[0], b.ID+":") {
		t.Errorf("the first page after the refused move: %q", got)
	}
	if got := pageText(t, db, to.ID, anna.ID); len(got) != 0 {
		t.Errorf("the new page after the refused move: %q", got)
	}
	if all, _ := db.Attachments(ctx, to.ID, anna.ID); len(all) != 0 {
		t.Errorf("the new page has attachments after the refused move: %v", all)
	}
	db.SetLimits(Limits{Tenant: 80})
	if _, err := db.MoveBlockTo(ctx, from.ID, b.ID, anna.ID, to.ID, ""); err != nil {
		t.Errorf("a move with room: %v", err)
	}
}

// TestAGonePictureKeepsItsAddress: an attachment the text names that the page no longer holds is not made up on the new
// page; its address stays as it was written.
func TestAGonePictureKeepsItsAddress(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	from, _ := db.CreatePage(ctx, anna, "From", space.ID)
	to, _ := db.CreatePage(ctx, anna, "To", space.ID)
	gone := upload(t, db, anna.ID, UploadTarget{Page: from.ID}, "gone.png", 4, sha(93)).Attachment
	kept := upload(t, db, anna.ID, UploadTarget{Page: from.ID}, "kept.png", 4, sha(94)).Attachment
	body := "![g](" + AttachmentPath(from.ID, gone) + ") ![k](" + AttachmentPath(from.ID, kept) + ")"
	b, err := db.AddBlock(ctx, from.ID, anna.ID, "", body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "DELETE FROM attachments WHERE page = $1 AND id = $2", from.ID, gone); err != nil {
		t.Fatal(err)
	}
	moved, err := db.MoveBlockTo(ctx, from.ID, b.ID, anna.ID, to.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	want := moved + ":![g](" + AttachmentPath(from.ID, gone) + ") ![k](" + AttachmentPath(to.ID, "a1") + ")"
	if got := pageText(t, db, to.ID, anna.ID); len(got) != 1 || got[0] != want {
		t.Errorf("the moved block: %q, want %q", got, want)
	}
}

// TestAMoveOfAPictureTakesTheQuotaFirst: an upload takes lockQuota, then begins with a row in uploads, which holds its
// page for key share and counts its bytes in the counter of the tenant's storage. A move of a block or a section with a
// picture, and of an attachment into the files, takes the quota first too, before it locks a page or changes a size:
// otherwise it held a page or the counter, waiting for the quota, while the upload held the quota, waiting for them. The
// upload goes to the page the move comes from, or to the one it goes to.
func TestAMoveOfAPictureTakesTheQuotaFirst(t *testing.T) {
	for _, what := range []string{"a block", "a section", "an attachment into the files"} {
		for _, into := range []string{"from", "to"} {
			if what == "an attachment into the files" && into == "to" {
				continue
			}
			t.Run(what+", an upload into "+into, func(t *testing.T) {
				db, ctx := setup(t)
				space, _ := db.CreateCollection(ctx, anna, "Space", "")
				from, _ := db.CreatePage(ctx, anna, "From", space.ID)
				to, _ := db.CreatePage(ctx, anna, "To", space.ID)
				picture := upload(t, db, anna.ID, UploadTarget{Page: from.ID}, "p.png", 4, sha(95)).Attachment
				head, err := db.AddBlock(ctx, from.ID, anna.ID, "", "## Steps")
				if err != nil {
					t.Fatal(err)
				}
				b, err := db.AddBlock(ctx, from.ID, anna.ID, head.ID, "![p]("+AttachmentPath(from.ID, picture)+")")
				if err != nil {
					t.Fatal(err)
				}
				if err := db.EnsureRoots(ctx, anna, true, ""); err != nil {
					t.Fatal(err)
				}
				mine := rootOfRole(t, db, anna.ID, RootUser)
				page := map[string]string{"from": from.ID, "to": to.ID}[into]
				// An upload: it holds the quota, and is about to begin.
				up := begin(t, db)
				if _, err := up.Exec(inMain(), "SELECT pg_advisory_xact_lock($1)", lockQuota); err != nil {
					t.Fatal(err)
				}
				move := make(chan error, 1)
				go func() {
					var err error
					switch what {
					case "a block":
						_, err = db.MoveBlockTo(ctx, from.ID, b.ID, anna.ID, to.ID, "")
					case "a section":
						_, err = db.MoveSectionTo(ctx, from.ID, head.ID, anna.ID, to.ID, "")
					default:
						_, err = db.MoveAttachment(ctx, from.ID, picture, anna.ID, mine.ID)
					}
					move <- err
				}()
				untilWaiting(t, db, 1, move)
				if _, err := up.Exec(inMain(), "INSERT INTO uploads (id, owner, page, name, size) VALUES ($1, $2, $3, 'q.png', 4)",
					strings.Repeat("ab", 16), anna.ID, page); err != nil {
					t.Errorf("the upload: %v", err)
				}
				if err := up.Commit(inMain()); err != nil {
					t.Errorf("the upload: %v", err)
				}
				select {
				case err := <-move:
					if err != nil {
						t.Errorf("the move: %v", err)
					}
				case <-time.After(30 * time.Second):
					t.Fatal("the move did not end")
				}
			})
		}
	}
}
