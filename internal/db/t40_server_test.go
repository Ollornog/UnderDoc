// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// The review of T-40 by the team server (2026-12-14). Each test is the attack the finding describes.

// versionTexts returns the texts of the versions of a page the viewer reads.
func versionTexts(t *testing.T, db *DB, pageID, viewer string) map[string]bool {
	t.Helper()
	v, err := db.Versions(inMain(), pageID, viewer, 50)
	if err != nil {
		t.Fatalf("versions for %s: %v", viewer, err)
	}
	out := map[string]bool{}
	for _, x := range v {
		out[x.Body] = true
	}
	return out
}

// Two more persons of the tests of the horizon per account (T-67).
var (
	eve = account.User{ID: "u-eve", Login: "eve", Name: "Eve"}
	fay = account.User{ID: "u-fay", Login: "fay", Name: "Fay"}
)

// horizonSetup is the example of finding H1, per account (T-67): page P lies in folder F of a space; bob and dora edit
// the space from before P was made (no manage), dora manages P. carl reads folder G since before P, and F from the
// moment H, when P had the versions "v1" and "v2"; "v3" came after it. eve edits G only, fay nothing (the versions are
// for whoever writes).
func horizonSetup(t *testing.T) (db *DB, f, g, p Object) {
	t.Helper()
	db, ctx := setup(t)
	for _, u := range []account.User{eve, fay} {
		if err := db.SeeAccount(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	f, _ = db.CreateFolder(ctx, anna, "F", space.ID)
	g, _ = db.CreateFolder(ctx, anna, "G", space.ID)
	for _, who := range []string{bob.ID, dora.ID} {
		if err := db.SetGrant(ctx, space.ID, admin, ToPerson, who, RoleEdit); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SetGrant(ctx, g.ID, admin, ToPerson, carl.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	p, _ = db.CreatePage(ctx, anna, "P", f.ID)
	if err := db.SetGrant(ctx, p.ID, admin, ToPerson, dora.ID, RoleManage); err != nil {
		t.Fatal(err)
	}
	b, _ := db.AddBlock(ctx, p.ID, anna.ID, "", "v1")
	if _, err := db.EditBlock(ctx, p.ID, b.ID, anna.ID, "v2"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, f.ID, admin, ToPerson, carl.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if _, err := db.EditBlock(ctx, p.ID, b.ID, anna.ID, "v3"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, g.ID, admin, ToPerson, eve.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	if got := versionTexts(t, db, p.ID, carl.ID); got["v1"] || got["v2"] || !got["v3"] {
		t.Fatalf("carl reads the versions %v of P in F", got)
	}
	// Who read before keeps it (T-67): bob read the space before P was made.
	if got := versionTexts(t, db, p.ID, bob.ID); !got["v1"] || !got["v2"] || !got["v3"] {
		t.Fatalf("bob, who read the space before P was made, reads the versions %v", got)
	}
	return db, f, g, p
}

// Finding H1: a move with "history": true kept only the horizon of the object itself, and lost the one of the place
// above it. Per account (T-67), what held for a reader travels with the object: carl, who began to read P at H in F
// and reads G from before, still reads it from H once bob moved it into G, with the history or without. eve begins to
// read it with the move, and bob, who does not see its whole history, gives her none along.
func TestTheHorizonTravelsWithAMove(t *testing.T) {
	db, _, g, p := horizonSetup(t)
	if _, err := db.Move(WithHistory(asPerson(bob), bob.ID), p.ID, bob.ID, g.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got := versionTexts(t, db, p.ID, carl.ID); got["v1"] || got["v2"] || !got["v3"] {
		t.Errorf("carl began to read P at H, it moved into G which he read before; he reads %v", got)
	}
	if got := versionTexts(t, db, p.ID, eve.ID); got["v1"] || got["v2"] || got["v3"] {
		t.Errorf("bob gave along a history he does not see whole: eve reads %v", got)
	}
	if got := versionTexts(t, db, p.ID, bob.ID); !got["v1"] || !got["v3"] {
		t.Errorf("bob read P all along and reads %v after his move", got)
	}
}

// The part that travels, also when the history is given along by whoever sees it whole: dora manages P and moves it with
// the history; eve, who begins to read it there, gets it all, and carl keeps what he read, from H.
func TestTheHorizonAboveTravelsAlsoWithTheHistory(t *testing.T) {
	db, _, g, p := horizonSetup(t)
	if _, err := db.Move(WithHistory(asPerson(dora), dora.ID), p.ID, dora.ID, g.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got := versionTexts(t, db, p.ID, carl.ID); got["v1"] || got["v2"] || !got["v3"] {
		t.Errorf("after dora moved P with the history, carl reads %v; want v3 only", got)
	}
	if got := versionTexts(t, db, p.ID, eve.ID); !got["v1"] || !got["v2"] || !got["v3"] {
		t.Errorf("dora gave the history along; eve reads %v", got)
	}
	if got := versionTexts(t, db, p.ID, dora.ID); !got["v1"] || !got["v3"] {
		t.Errorf("dora, who manages P, reads %v", got)
	}
}

// The same holds for a join: bob administers a group that reads P but does not see the whole history of P; the history
// he gives along with eve is ignored. dora, who manages P, gives it along with fay.
func TestOnlyWhoSeesTheWholeHistoryGivesItAlong(t *testing.T) {
	db, _, _, p := horizonSetup(t)
	ctx := inMain()
	readers, err := db.CreateGroup(ctx, admin, "Readers", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, p.ID, admin, ToGroup, readers.ID, entries(ActRead, Allow, ActWrite, Allow), true); err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{bob.ID, dora.ID} {
		if err := db.SetGroupAdmin(ctx, admin, readers.ID, who, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SetMember(WithHistory(ctx, bob.ID), Actor{ID: bob.ID}, readers.ID, fay.ID, true); err != nil {
		t.Fatal(err)
	}
	if got := versionTexts(t, db, p.ID, fay.ID); got["v1"] || got["v3"] {
		t.Errorf("bob gave along a history he does not see whole: fay reads %v", got)
	}
	if err := db.SetMember(ctx, admin, readers.ID, fay.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMember(WithHistory(ctx, dora.ID), Actor{ID: dora.ID}, readers.ID, fay.ID, true); err != nil {
		t.Fatal(err)
	}
	if got := versionTexts(t, db, p.ID, fay.ID); !got["v1"] || !got["v3"] {
		t.Errorf("dora, who manages P, gave the history along; fay reads %v", got)
	}
}

// wider tells whether an upload carries the mark of an agent's upload.
func widerMark(t *testing.T, db *DB, d Finished) bool {
	t.Helper()
	var wider bool
	q, args := "SELECT wider FROM file_versions WHERE file = $1 AND number = $2", []any{d.File.ID, d.Version}
	if d.Page != "" {
		q, args = "SELECT wider FROM attachments WHERE page = $1 AND id = $2", []any{d.Page, d.Attachment}
	}
	if err := db.pool.QueryRow(inMain(), q, args...).Scan(&wider); err != nil {
		t.Fatal(err)
	}
	return wider
}

// Finding M3: uploading again compared only with the versions of files the agent read, never with the attachments of a
// page it read. An agent reads a page with an attachment where only anna reads, and uploads its content where everyone
// reads: marked now.
func TestAnUploadOfAnAttachmentItReadIsMarked(t *testing.T) {
	db, ctx := setup(t)
	own, _ := db.CreateCollection(ctx, anna, "Own", "")
	page, _ := db.CreatePage(ctx, anna, "Salaries", own.ID)
	secret := "8" + strings.Repeat("0", 63)
	upload(t, db, anna.ID, UploadTarget{Page: page.ID}, "salaries.pdf", 4, secret)
	if err := db.NoteAgentRead(ctx, anna.ID, page.ID); err != nil {
		t.Fatal(err)
	}
	open, _ := db.createSharedFiles(ctx, anna, "Open")
	if d := uploadAs(t, db, asAgent(anna), anna.ID, UploadTarget{Parent: open.ID}, "copy.pdf", secret, false); !widerMark(t, db, d) {
		t.Error("the agent uploaded the attachment of a page it read where more read, unmarked")
	}
}

// Finding N8: uploading again compared with every version of a file the agent read, also those behind the horizon it
// never saw: where the agent sees the mark, it tells whether a hidden version holds a content. Only the version that was
// the current one when the agent read the file counts.
func TestAnUploadIsComparedWithWhatTheAgentRead(t *testing.T) {
	db, ctx := setup(t)
	vault, _ := db.createSharedFiles(ctx, anna, "Vault")
	if err := db.SetGrant(ctx, vault.ID, admin, ToTenant, "", RoleNone); err != nil {
		t.Fatal(err)
	}
	open, _ := db.createSharedFiles(ctx, anna, "Open")
	old, current, later := "9"+strings.Repeat("0", 63), "a"+strings.Repeat("1", 63), "b"+strings.Repeat("2", 63)
	first := upload(t, db, anna.ID, UploadTarget{Parent: vault.ID}, "offer.pdf", 4, old)
	upload(t, db, anna.ID, UploadTarget{File: first.File.ID}, "offer.pdf", 4, current)
	if err := db.NoteAgentRead(ctx, anna.ID, first.File.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	upload(t, db, anna.ID, UploadTarget{File: first.File.ID}, "offer.pdf", 4, later)
	agent := asAgent(anna)
	for _, c := range []struct {
		name, sha string
		want      bool
	}{
		{"an older version it never read", old, false},
		{"the version it read", current, true},
		{"a version made after it read", later, false},
	} {
		if d := uploadAs(t, db, agent, anna.ID, UploadTarget{Parent: open.ID}, c.name+".pdf", c.sha, false); widerMark(t, db, d) != c.want {
			t.Errorf("%s: marked %v, want %v", c.name, !c.want, c.want)
		}
	}
}

// Finding M4: the diff of an open change showed the text before, also when that version is older than the horizon. An
// agent takes the price out of a page only anna reads; the change stays open; the page is opened up to carl, who edits
// it: he read the price in the diff, and taking the change back would put it back for every reader.
func TestADiffShowsNothingOlderThanTheHorizon(t *testing.T) {
	db, ctx := setup(t)
	own, _ := db.CreateCollection(ctx, anna, "Own", "")
	page, _ := db.CreatePageOf(asPerson(anna), anna, "Offer", own.ID, "", pagekind.HowTo)
	b, _ := db.AddBlock(asPerson(anna), page.ID, anna.ID, "", "Our lowest price is 7000.")
	if _, err := db.EditBlock(asAgent(anna), page.ID, b.ID, anna.ID, "Price on request."); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, page.ID, admin, ToPerson, carl.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	d, err := db.ChangeOf(ctx, page.ID, b.ID, carl.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Older || strings.Contains(d.Before, "7000") {
		t.Errorf("carl's diff: older %v, before %q", d.Older, d.Before)
	}
	if err := db.TakeBack(asPerson(carl), page.ID, b.ID, carl.ID, d.Head, nil); !errors.Is(err, ErrOlderThanHorizon) {
		t.Errorf("carl takes back what he does not see: %v", err)
	}
	if blocks, _ := db.Blocks(ctx, page.ID, anna.ID); len(blocks) != 1 || blocks[0].Body != "Price on request." {
		t.Errorf("the page after carl's taking back: %+v", blocks)
	}
	// Its owner sees it, and takes it back.
	if d, err := db.ChangeOf(ctx, page.ID, b.ID, anna.ID); err != nil || d.Older || !strings.Contains(d.Before, "7000") {
		t.Errorf("anna's diff: %+v %v", d, err)
	}
	if err := db.TakeBack(asPerson(anna), page.ID, b.ID, anna.ID, d.Head, nil); err != nil {
		t.Errorf("anna takes it back: %v", err)
	}
}

// Finding N7: the mark of an attachment could not be checked off: there was no way, so it stayed for good. A person who
// may edit the page checks it off in the browser, as a version of a file.
func TestTheMarkOfAnAttachmentIsCheckedOff(t *testing.T) {
	db, ctx := setup(t)
	vault, _ := db.createSharedFiles(ctx, anna, "Vault")
	if err := db.SetGrant(ctx, vault.ID, admin, ToTenant, "", RoleNone); err != nil {
		t.Fatal(err)
	}
	secret := "c" + strings.Repeat("3", 63)
	salaries := upload(t, db, anna.ID, UploadTarget{Parent: vault.ID}, "salaries.pdf", 4, secret)
	if err := db.NoteAgentRead(ctx, anna.ID, salaries.File.ID); err != nil {
		t.Fatal(err)
	}
	team, _ := db.createShared(ctx, anna, "Team")
	page, _ := db.CreatePage(ctx, anna, "Plan", team.ID)
	if err := db.SetEntries(ctx, page.ID, admin, ToPerson, carl.ID, entries(ActWrite, Deny), true); err != nil {
		t.Fatal(err)
	}
	d := uploadAs(t, db, asAgent(anna), anna.ID, UploadTarget{Page: page.ID}, "attached.pdf", secret, false)
	if !widerMark(t, db, d) {
		t.Fatal("the attachment is not marked")
	}
	for name, who := range map[string]context.Context{"an agent": asAgent(anna), "no person": ctx} {
		if err := db.CheckAttachment(who, page.ID, d.Attachment, anna.ID); err == nil {
			t.Errorf("%s checks the mark off", name)
		}
	}
	if err := db.CheckAttachment(asPerson(carl), page.ID, d.Attachment, carl.ID); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("carl, who may not edit the page, checks the mark off: %v", err)
	}
	if err := db.CheckAttachment(asPerson(anna), page.ID, d.Attachment, anna.ID); err != nil || widerMark(t, db, d) {
		t.Errorf("anna checks the mark off: %v", err)
	}
	if err := db.CheckAttachment(asPerson(anna), page.ID, d.Attachment, anna.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("checked twice: %v", err)
	}
}

// Finding N4: a restore locked its place FOR UPDATE, which waits for a write in the place (FOR KEY SHARE) and can
// deadlock with it as deleting a space did (B-8, finding 7). It takes the level a deletion takes, FOR NO KEY UPDATE: a
// write in the place does not hold it up.
func TestARestoreDoesNotWaitForAWriteInItsPlace(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	folder, _ := db.CreateFolder(ctx, anna, "Projects", team.ID)
	page, _ := db.CreatePage(ctx, anna, "Plan", folder.ID)
	person := asPerson(anna)
	if err := db.Delete(person, page.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	// A write in the folder holds it FOR KEY SHARE, as a new page in it does.
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR KEY SHARE", folder.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := db.Restore(person, page.ID, anna.ID)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("restore: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Error("the restore waits for a write in its place")
		_ = tx.Rollback(ctx)
		<-done
	}
}

// BlocksAt (T-37, #266) shows a page as it stood at a version, for the diff of a conflict: from before the horizon, only to
// its owner and its managers, as Versions (agreed with T-37: whoever merges second filters it).
func TestBlocksAtKeepsToTheHorizon(t *testing.T) {
	db, ctx := setup(t)
	own, _ := db.CreateCollection(ctx, anna, "Own", "")
	page, _ := db.CreatePage(ctx, anna, "Offer", own.ID)
	b, _ := db.AddBlock(ctx, page.ID, anna.ID, "", "Our lowest price is 7000.")
	then, err := db.PageVersion(ctx, page.ID, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, page.ID, admin, ToPerson, carl.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	if _, err := db.EditBlock(ctx, page.ID, b.ID, anna.ID, "Price on request."); err != nil {
		t.Fatal(err)
	}
	text := func(who string) string {
		t.Helper()
		blocks, err := db.BlocksAt(ctx, page.ID, who, then)
		if err != nil {
			t.Fatalf("blocks at %d for %s: %v", then, who, err)
		}
		var out []string
		for _, x := range blocks {
			out = append(out, x.Body)
		}
		return strings.Join(out, " | ")
	}
	if got := text(carl.ID); strings.Contains(got, "7000") {
		t.Errorf("carl, given edit after the price was taken out, reads the page as it stood then: %q", got)
	}
	if got := text(anna.ID); !strings.Contains(got, "7000") {
		t.Errorf("anna reads the page as it stood then: %q", got)
	}
}
