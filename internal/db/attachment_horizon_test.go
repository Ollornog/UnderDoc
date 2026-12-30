// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/files"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
	"github.com/Ollornog/UnderDoc/internal/search"
)

// The horizon per account holds for the attachments of a page too (T-67): an attachment that only versions of the page
// from before an account began to read it showed is history, for its owner and its managers, not for the later reader.

// horizonPage is a page anna owns in a space of her own with two attachments, each with a text: old.pdf, which a block
// showed and lost before carl began to read the page, and new.pdf, which a block shows today. carl may edit the page from
// a moment after the block went.
type horizonPage struct {
	page          Object
	old, shown    string
	oldBlob, blob string
	mid           time.Time
}

func newHorizonPage(t *testing.T, db *DB, ctx context.Context) horizonPage {
	t.Helper()
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	page, err := db.CreatePage(ctx, anna, "Page", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	h := horizonPage{page: page, oldBlob: sha(61), blob: sha(62)}
	h.old = upload(t, db, anna.ID, UploadTarget{Page: page.ID}, "old.pdf", 4, h.oldBlob).Attachment
	gone, err := db.AddBlock(ctx, page.ID, anna.ID, "", "![old]("+AttachmentPath(page.ID, h.old)+")")
	if err != nil {
		t.Fatal(err)
	}
	h.shown = upload(t, db, anna.ID, UploadTarget{Page: page.ID}, "new.pdf", 4, h.blob).Attachment
	if _, err := db.AddBlock(ctx, page.ID, anna.ID, gone.ID, "![new]("+AttachmentPath(page.ID, h.shown)+")"); err != nil {
		t.Fatal(err)
	}
	for blob, text := range map[string]string{h.oldBlob: "Salaries markerold", h.blob: "Plan markernew"} {
		if err := db.FinishTextJob(ctx, TextJob{Blob: blob, Way: files.TextServer, Account: anna.ID, ContentType: "application/pdf"}, files.TextServer, text, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.DeleteBlock(ctx, page.ID, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	h.mid = clock(t, db, ctx)
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, page.ID, admin, ToPerson, carl.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	return h
}

func attachmentIDs(t *testing.T, db *DB, ctx context.Context, pageID, viewer string) []string {
	t.Helper()
	list, err := db.Attachments(ctx, pageID, viewer)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, a := range list {
		out = append(out, a.ID)
	}
	return out
}

// Way 1, the list: the later reader is not shown the attachment, nor can open it; its owner is. The attachment still
// hangs at the page; only its block was taken out of the text before the horizon, and that is history.
func TestAnAttachmentGoneBeforeAReaderCameIsNotListed(t *testing.T) {
	db, ctx := setup(t)
	h := newHorizonPage(t, db, ctx)
	var attached int
	if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM attachments WHERE page = $1 AND id = $2", h.page.ID, h.old).Scan(&attached); err != nil || attached != 1 {
		t.Fatalf("the old attachment still hangs at the page: %d %v", attached, err)
	}
	if got := attachmentIDs(t, db, ctx, h.page.ID, carl.ID); !slices.Equal(got, []string{h.shown}) {
		t.Errorf("carl is listed %v, want only %s", got, h.shown)
	}
	if got := attachmentIDs(t, db, ctx, h.page.ID, anna.ID); !slices.Equal(got, []string{h.old, h.shown}) {
		t.Errorf("anna is listed %v", got)
	}
	if _, err := db.GetAttachment(ctx, h.page.ID, h.old, carl.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("carl opens the old attachment: %v", err)
	}
	if _, err := db.GetAttachment(ctx, h.page.ID, h.shown, carl.ID); err != nil {
		t.Errorf("carl opens the attachment shown today: %v", err)
	}
	if _, err := db.GetAttachment(ctx, h.page.ID, h.old, anna.ID); err != nil {
		t.Errorf("anna opens the old attachment: %v", err)
	}
}

// Way 2, the search: one index for every reader, so it holds the attachments the page shows today, as it holds the
// text of today and not that of old versions.
func TestAnAttachmentGoneIsNotFound(t *testing.T) {
	db, ctx := setup(t)
	h := newHorizonPage(t, db, ctx)
	docs, err := db.SearchSource().Docs(ctx, h.page.ID)
	if err != nil {
		t.Fatal(err)
	}
	var headings []string
	for _, d := range docs {
		if d.Type == search.TypeFile {
			headings = append(headings, d.Heading)
		}
	}
	if !slices.Equal(headings, []string{"new.pdf"}) {
		t.Errorf("the records of attachments are headed %q, want only new.pdf", headings)
	}
}

// Way 3, the text an agent reads (read_file_page): the later reader reads none of the old attachment.
func TestTheTextOfAnAttachmentGoneIsNotRead(t *testing.T) {
	db, ctx := setup(t)
	h := newHorizonPage(t, db, ctx)
	if _, texts, err := db.AttachmentTexts(asAgent(carl), h.page.ID, h.old, carl.ID); !errors.Is(err, ErrNotFound) || len(texts) != 0 {
		t.Errorf("carl's agent reads the old attachment: %v %q", err, texts)
	}
	if _, texts, err := db.AttachmentTexts(asAgent(carl), h.page.ID, h.shown, carl.ID); err != nil || len(texts) != 1 {
		t.Errorf("carl's agent reads the attachment shown today: %v %q", err, texts)
	}
	if _, texts, err := db.AttachmentTexts(asAgent(anna), h.page.ID, h.old, anna.ID); err != nil || len(texts) != 1 {
		t.Errorf("anna's agent reads the old attachment: %v %q", err, texts)
	}
}

// Way 4, a source of the AI (T-139): asked by its name, the old attachment gives the later reader nothing.
func TestAnAttachmentGoneIsNoSourceOfTheAI(t *testing.T) {
	db, ctx := setup(t)
	h := newHorizonPage(t, db, ctx)
	wants := []AIFileWant{{Object: h.page.ID, Name: "old.pdf"}, {Object: h.page.ID, Name: "new.pdf"}}
	names := func(viewer string) []string {
		got, err := db.AIFiles(ctx, wants, viewer)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, f := range got {
			out = append(out, f.Name)
		}
		return out
	}
	if got := names(carl.ID); !slices.Equal(got, []string{"new.pdf"}) {
		t.Errorf("carl's sources %q", got)
	}
	if got := names(anna.ID); !slices.Equal(got, []string{"old.pdf", "new.pdf"}) {
		t.Errorf("anna's sources %q", got)
	}
}

// Writing the address of an attachment is no way around the horizon (T-67): carl, who may edit the page, may not put
// the old attachment back by typing its address, in a new block or an old one; what he sees he writes. Once its owner
// shows it again, after carl came, it is carl's too, also after it goes again, and he may show it himself.
func TestTheAddressOfAHiddenAttachmentIsNotWritten(t *testing.T) {
	db, ctx := setup(t)
	h := newHorizonPage(t, db, ctx)
	old := "![x](" + AttachmentPath(h.page.ID, h.old) + ")"
	if _, err := db.AddBlock(ctx, h.page.ID, carl.ID, "", old); !errors.Is(Refusal(err), ErrNotFound) {
		t.Fatalf("carl writes the address of the old attachment: %v", err)
	}
	mine, err := db.AddBlock(ctx, h.page.ID, carl.ID, "", "Mine, see ![y]("+AttachmentPath(h.page.ID, h.shown)+")")
	if err != nil {
		t.Fatalf("carl writes the address of the attachment shown today: %v", err)
	}
	if _, err := db.EditBlock(ctx, h.page.ID, mine.ID, carl.ID, mine.Body+" and "+old); !errors.Is(Refusal(err), ErrNotFound) {
		t.Errorf("carl adds the old attachment to his block: %v", err)
	}
	if _, err := db.AddBlock(asAgent(carl), h.page.ID, carl.ID, "", old); !errors.Is(Refusal(err), ErrNotFound) {
		t.Errorf("carl's agent writes the address of the old attachment: %v", err)
	}
	if got := attachmentIDs(t, db, ctx, h.page.ID, carl.ID); !slices.Equal(got, []string{h.shown}) {
		t.Errorf("after the refusals carl is listed %v", got)
	}
	// anna shows it again: from then on it is carl's as well, also once it went again.
	again, err := db.AddBlock(ctx, h.page.ID, anna.ID, "", old)
	if err != nil {
		t.Fatalf("anna shows the old attachment again: %v", err)
	}
	if got := attachmentIDs(t, db, ctx, h.page.ID, carl.ID); !slices.Equal(got, []string{h.old, h.shown}) {
		t.Errorf("shown again, carl is listed %v", got)
	}
	if err := db.DeleteBlock(ctx, h.page.ID, again.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if got := attachmentIDs(t, db, ctx, h.page.ID, carl.ID); !slices.Equal(got, []string{h.old, h.shown}) {
		t.Errorf("gone again after carl came, carl is listed %v", got)
	}
	if _, err := db.AddBlock(ctx, h.page.ID, carl.ID, "", old); err != nil {
		t.Errorf("carl shows what he saw: %v", err)
	}
}

// What stood on the page when a reader came is theirs (T-67): carl came while a block showed the attachment; anna takes
// the block out later, and carl still sees the attachment and may put the block back, as taking back in the editor does.
func TestWhatStoodWhenTheReaderCameStaysTheirs(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	page, _ := db.CreatePage(ctx, anna, "Page", space.ID)
	scan := upload(t, db, anna.ID, UploadTarget{Page: page.ID}, "scan.pdf", 4, sha(63)).Attachment
	body := "![scan](" + AttachmentPath(page.ID, scan) + ")"
	b, err := db.AddBlock(ctx, page.ID, anna.ID, "", body)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, page.ID, admin, ToPerson, carl.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteBlock(ctx, page.ID, b.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if got := attachmentIDs(t, db, ctx, page.ID, carl.ID); !slices.Equal(got, []string{scan}) {
		t.Errorf("carl came while the block stood; he is listed %v", got)
	}
	if _, err := db.AddBlock(ctx, page.ID, carl.ID, "", body); err != nil {
		t.Errorf("carl puts back what stood when he came: %v", err)
	}
}

// The address of a1 is the start of that of a10 (T-67): a page shows a10 today, and a1 only showed before carl came.
func TestA10DoesNotShowA1(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	page, _ := db.CreatePage(ctx, anna, "Page", space.ID)
	var ids []string
	for i := range 10 {
		ids = append(ids, upload(t, db, anna.ID, UploadTarget{Page: page.ID}, "scan.pdf", 4, sha(70+i)).Attachment)
	}
	if ids[0] != "a1" || ids[9] != "a10" {
		t.Fatalf("the attachments are %v", ids)
	}
	gone, err := db.AddBlock(ctx, page.ID, anna.ID, "", "![one]("+AttachmentPath(page.ID, "a1")+")")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddBlock(ctx, page.ID, anna.ID, gone.ID, "![ten]("+AttachmentPath(page.ID, "a10")+") and [ten](<"+AttachmentPath(page.ID, "a10")+"?download=1>)"); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteBlock(ctx, page.ID, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, page.ID, admin, ToPerson, carl.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	// a2 to a9 no version showed: they are in no history and every reader's.
	if got := attachmentIDs(t, db, ctx, page.ID, carl.ID); !slices.Equal(got, ids[1:]) {
		t.Errorf("carl is listed %v, want all but a1", got)
	}
	if _, err := db.AddBlock(ctx, page.ID, carl.ID, "", "![one]("+AttachmentPath(page.ID, "a1")+")"); !errors.Is(Refusal(err), ErrNotFound) {
		t.Errorf("carl writes the address of a1: %v", err)
	}
}

// The same name and the same content at an attachment the reader sees (T-67): what decides is the attachment, never its
// name or its blob. carl sees the copy shown today and reads its text, the old one stays hidden from him by its address
// and as a source of the AI, though both have one name.
func TestTheSameNameOrBlobDoesNotOpenAHiddenAttachment(t *testing.T) {
	db, ctx := setup(t)
	h := newHorizonPage(t, db, ctx)
	twin := upload(t, db, anna.ID, UploadTarget{Page: h.page.ID}, "old.pdf", 4, h.oldBlob).Attachment
	if _, err := db.AddBlock(ctx, h.page.ID, anna.ID, "", "![twin]("+AttachmentPath(h.page.ID, twin)+")"); err != nil {
		t.Fatal(err)
	}
	if got := attachmentIDs(t, db, ctx, h.page.ID, carl.ID); !slices.Equal(got, []string{h.shown, twin}) {
		t.Errorf("carl is listed %v", got)
	}
	if _, err := db.GetAttachment(ctx, h.page.ID, h.old, carl.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("carl opens the old attachment beside its twin: %v", err)
	}
	if _, texts, err := db.AttachmentTexts(ctx, h.page.ID, twin, carl.ID); err != nil || len(texts) != 1 {
		t.Errorf("carl reads the twin: %v %q", err, texts)
	}
	got, err := db.AIFiles(ctx, []AIFileWant{{Object: h.page.ID, Name: "old.pdf"}}, carl.ID)
	if err != nil || len(got) != 1 || got[0].Attachment != twin {
		t.Errorf("carl's sources by the shared name: %+v %v", got, err)
	}
	if got, _ := db.AIFiles(ctx, []AIFileWant{{Object: h.page.ID, Name: "old.pdf"}}, anna.ID); len(got) != 2 {
		t.Errorf("anna's sources by the shared name: %+v", got)
	}
}

// Who else reads later (T-67): the agent of the later reader is held as he is; an administrator, also an auditor of the
// gate, who gives herself reading later is a later reader, as administrators manage rights, not content; an account
// whose sign-in is unsettled sees what the page shows today. The agent of the owner sees all of it.
func TestOtherLaterReadersOfAnAttachment(t *testing.T) {
	db, ctx := setup(t)
	if err := db.SeeAccount(ctx, account.User{ID: dora.ID, Login: dora.Login, Name: dora.Name, Admin: true, Auditor: true}); err != nil {
		t.Fatal(err)
	}
	h := newHorizonPage(t, db, ctx)
	if err := db.SetGrant(ctx, h.page.ID, Actor{ID: dora.ID, Admin: true}, ToPerson, dora.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		ctx     context.Context
		viewer  string
		wantOld bool
	}{
		"carl's agent": {asAgent(carl), carl.ID, false},
		"dora":         {asPerson(dora), dora.ID, false},
		"anna's agent": {asAgent(anna), anna.ID, true},
	} {
		got := attachmentIDs(t, db, c.ctx, h.page.ID, c.viewer)
		if want := slices.Contains(got, h.old); want != c.wantOld || !slices.Contains(got, h.shown) {
			t.Errorf("%s is listed %v", name, got)
		}
	}
	if _, err := db.pool.Exec(ctx, "UPDATE accounts SET unsettled = now() WHERE id = $1", bob.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, h.page.ID, admin, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if got := attachmentIDs(t, db, ctx, h.page.ID, bob.ID); !slices.Equal(got, []string{h.shown}) {
		t.Errorf("bob, unsettled, is listed %v", got)
	}
}

// A copy takes along what stands now (T-67): no versions go with it, so an attachment only old versions showed would be
// in no history there and every reader's. Neither carl's copy nor anna's has the old attachment, and dora, who reads
// anna's copy, neither lists nor finds it. The findings of the page do not name the old attachment to carl.
func TestACopyAndTheFindingsHoldToTheHorizon(t *testing.T) {
	db, ctx := setup(t)
	h := newHorizonPage(t, db, ctx)
	for _, who := range []account.User{carl, anna} {
		mine, err := db.CreateCollection(ctx, who, "Mine", "")
		if err != nil {
			t.Fatal(err)
		}
		made, err := db.Copy(asPerson(who), h.page.ID, who.ID, mine.ID, "")
		if err != nil {
			t.Fatalf("%s copies the page: %v", who.Login, err)
		}
		if got := attachmentIDs(t, db, ctx, made.ID, who.ID); !slices.Equal(got, []string{h.shown}) {
			t.Errorf("%s's copy has %v, want only %s", who.Login, got, h.shown)
		}
		if who.ID != anna.ID {
			continue
		}
		if err := db.SetGrant(ctx, made.ID, admin, ToPerson, dora.ID, RoleRead); err != nil {
			t.Fatal(err)
		}
		if got := attachmentIDs(t, db, ctx, made.ID, dora.ID); !slices.Equal(got, []string{h.shown}) {
			t.Errorf("dora reads anna's copy with %v", got)
		}
		docs, err := db.SearchSource().Docs(ctx, made.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range docs {
			if d.Type == search.TypeFile && d.Heading != "new.pdf" {
				t.Errorf("the copy is found by %q", d.Heading)
			}
		}
	}
	named := func(viewer string) bool {
		found, err := db.Findings(ctx, h.page.ID, viewer)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(found, func(f pagekind.Finding) bool { return f.Code == pagekind.CodeUnlinkedFile })
	}
	if named(carl.ID) {
		t.Error("the findings name the old attachment to carl")
	}
	if !named(anna.ID) {
		t.Error("the findings do not name the old attachment to anna")
	}
}

// The mark of an agent's upload on an attachment carl does not see is not his to take off (T-67); anna's it is.
func TestTheMarkOfAHiddenAttachmentIsNotChecked(t *testing.T) {
	db, ctx := setup(t)
	h := newHorizonPage(t, db, ctx)
	if _, err := db.pool.Exec(ctx, "UPDATE attachments SET wider = true WHERE page = $1", h.page.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.CheckAttachment(asPerson(carl), h.page.ID, h.old, carl.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("carl checks the old attachment: %v", err)
	}
	if err := db.CheckAttachment(asPerson(carl), h.page.ID, h.shown, carl.ID); err != nil {
		t.Errorf("carl checks the attachment shown today: %v", err)
	}
	if err := db.CheckAttachment(asPerson(anna), h.page.ID, h.old, anna.ID); err != nil {
		t.Errorf("anna checks the old attachment: %v", err)
	}
}

// An attachment no version of the page ever showed is in no history (T-67): uploaded before carl came and not yet put
// into the text, it is his as every reader's, found by the search, and he may show it.
func TestAnAttachmentNeverShownIsEveryReaders(t *testing.T) {
	db, ctx := setup(t)
	h := newHorizonPage(t, db, ctx)
	time.Sleep(5 * time.Millisecond)
	// Uploaded before dora came, never shown.
	loose := upload(t, db, anna.ID, UploadTarget{Page: h.page.ID}, "loose.pdf", 4, sha(64)).Attachment
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, h.page.ID, admin, ToPerson, dora.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	if got := attachmentIDs(t, db, ctx, h.page.ID, dora.ID); !slices.Equal(got, []string{h.shown, loose}) {
		t.Errorf("dora is listed %v", got)
	}
	if _, err := db.AddBlock(ctx, h.page.ID, dora.ID, "", "![loose]("+AttachmentPath(h.page.ID, loose)+")"); err != nil {
		t.Errorf("dora shows the attachment nobody showed: %v", err)
	}
}

// A known limit (docs/rights.md, T-67): a block moved to another page takes the address of its picture along, which
// stays an attachment of the first page. That page shows it no more, so who began to read the first page after the
// move does not see it there, nor through the page it was moved to; who came before does.
func TestAPictureMovedAwayIsHistoryOnItsFirstPage(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	from, _ := db.CreatePage(ctx, anna, "From", space.ID)
	to, _ := db.CreatePage(ctx, anna, "To", space.ID)
	picture := upload(t, db, anna.ID, UploadTarget{Page: from.ID}, "p.png", 4, sha(65)).Attachment
	b, err := db.AddBlock(ctx, from.ID, anna.ID, "", "![p]("+AttachmentPath(from.ID, picture)+")")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if _, err := db.MoveBlockTo(ctx, from.ID, b.ID, anna.ID, to.ID, ""); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, carl.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	for who, sees := range map[string]bool{bob.ID: true, carl.ID: false} {
		if _, err := db.GetAttachment(ctx, from.ID, picture, who); (err == nil) != sees {
			t.Errorf("%s opens the moved picture: %v", who, err)
		}
	}
}
