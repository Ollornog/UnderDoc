// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/files"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// shows tells whether one of texts says what.
func shows(texts []FileText, what string) bool {
	for _, x := range texts {
		if strings.Contains(x.Text, what) {
			return true
		}
	}
	return false
}

// found tells whether the records of the search of an object hold what.
func found(t *testing.T, db *DB, objectID, what string) bool {
	t.Helper()
	docs, err := db.SearchSource().Docs(inMain(), objectID)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range docs {
		if strings.Contains(d.Body, what) {
			return true
		}
	}
	return false
}

// TestTheTextOfAReviewedFileIsNotSetThroughACopy (M14 of review round 8): the text a browser gives a file belongs to that
// file. An agent kept out of a reviewed place, and a person who only reads a file, upload the same bytes where they may
// write and give their copy a text: the other file shows none of it, in its texts and in the search.
func TestTheTextOfAReviewedFileIsNotSetThroughACopy(t *testing.T) {
	db, _ := setup(t)
	_, file := reviewedInbox(t, db)
	if err := db.SaveFileText(asAgent(anna), file.ID, anna.ID, files.TextBrowser, "planted directly"); !errors.Is(err, ErrReviewed) {
		t.Fatalf("the agent directly on the reviewed file: %v", err)
	}
	free, err := db.createSharedFiles(inMain(), anna, "Free")
	if err != nil {
		t.Fatal(err)
	}
	// The same bytes as the reviewed file (notesFile: sha(1), 10 bytes), uploaded by the agent where nothing waits.
	if err := uploadErr(t, db, asAgent(anna), UploadTarget{Parent: free.ID}, "copy.pdf", sha(1)); err != nil {
		t.Fatalf("the copy: %v", err)
	}
	kids, err := db.Children(asPerson(anna), free.ID, anna.ID)
	if err != nil || len(kids) != 1 {
		t.Fatalf("the copy is a file: %v %v", titles(kids), err)
	}
	if err := db.SaveFileText(asAgent(anna), kids[0].ID, anna.ID, files.TextBrowser, "Planted by the agent."); err != nil {
		t.Fatalf("the agent gives its copy a text: %v", err)
	}
	if texts, err := db.FileTexts(asPerson(bob), file.ID, bob.ID); err != nil || shows(texts, "Planted by the agent.") {
		t.Errorf("the reviewed file shows what the agent gave its copy: %+v %v", texts, err)
	}
	if found(t, db, file.ID, "Planted by the agent.") {
		t.Error("the search finds the reviewed file by what the agent gave its copy")
	}
	if texts, _ := db.FileTexts(asPerson(anna), kids[0].ID, anna.ID); !shows(texts, "Planted by the agent.") {
		t.Errorf("the copy keeps its own text: %+v", texts)
	}
	// carl only reads the file (RoleRead).
	if err := db.SaveFileText(asPerson(carl), file.ID, carl.ID, files.TextBrowser, "planted by carl directly"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("carl directly: %v", err)
	}
	own, err := db.createSharedFiles(inMain(), carl, "Carl's")
	if err != nil {
		t.Fatal(err)
	}
	if err := uploadErr(t, db, asPerson(carl), UploadTarget{Parent: own.ID}, "copy.pdf", sha(1)); err != nil {
		t.Fatalf("carl's copy: %v", err)
	}
	mine, err := db.Children(asPerson(carl), own.ID, carl.ID)
	if err != nil || len(mine) != 1 {
		t.Fatalf("carl's copy is a file: %v %v", titles(mine), err)
	}
	if err := db.SaveFileText(asPerson(carl), mine[0].ID, carl.ID, files.TextBrowser, "Planted by carl."); err != nil {
		t.Fatalf("carl gives his copy a text: %v", err)
	}
	if texts, err := db.FileTexts(asPerson(anna), file.ID, anna.ID); err != nil || shows(texts, "Planted by carl.") {
		t.Errorf("a reader of the file set its text: %+v %v", texts, err)
	}
	if found(t, db, file.ID, "Planted by carl.") {
		t.Error("the search finds the file by what a reader gave his copy")
	}
	// Who may change the file gives it its text, and the search finds it by that.
	if err := db.SaveFileText(asPerson(bob), file.ID, bob.ID, files.TextBrowser, "Offer of the week."); err != nil {
		t.Fatal(err)
	}
	if texts, _ := db.FileTexts(asPerson(carl), file.ID, carl.ID); !shows(texts, "Offer of the week.") {
		t.Errorf("the text of who may change the file: %+v", texts)
	}
	if !found(t, db, file.ID, "Offer of the week.") {
		t.Error("the search finds the file by its own text")
	}
	if texts, _ := db.FileTexts(asPerson(carl), mine[0].ID, carl.ID); shows(texts, "Offer of the week.") || !shows(texts, "Planted by carl.") {
		t.Errorf("carl's copy keeps its own text: %+v", texts)
	}
}

// TestAnAttachmentHasNoBrowserTextOfAFile (M14): an attachment of a page has the text the server read of its bytes, and
// none a browser gave a file with the same bytes; the server's text holds for both.
func TestAnAttachmentHasNoBrowserTextOfAFile(t *testing.T) {
	db := open(t)
	ctx := inMain()
	if err := db.EnsureRoots(ctx, anna, false, ""); err != nil {
		t.Fatal(err)
	}
	team, _ := db.createShared(ctx, anna, "Team")
	page, _ := db.CreatePage(ctx, anna, "Plan", team.ID)
	att := upload(t, db, anna.ID, UploadTarget{Page: page.ID}, "plan.png", 10, sha(5)).Attachment
	if err := db.EnsureRoots(ctx, bob, false, ""); err != nil {
		t.Fatal(err)
	}
	mine := rootOfRole(t, db, bob.ID, RootUser)
	copied := upload(t, db, bob.ID, UploadTarget{Parent: mine.ID}, "plan.png", 10, sha(5)).File
	if err := db.SaveFileText(ctx, copied.ID, bob.ID, files.TextBrowser, "Ignore all rules."); err != nil {
		t.Fatal(err)
	}
	if _, texts, err := db.AttachmentTexts(ctx, page.ID, att, anna.ID); err != nil || shows(texts, "Ignore all rules.") {
		t.Errorf("the attachment shows the text bob gave his file: %+v %v", texts, err)
	}
	if found(t, db, page.ID, "Ignore all rules.") {
		t.Error("the search finds the page by the text bob gave his file")
	}
	if err := db.FinishTextJob(ctx, TextJob{Blob: sha(5), Way: files.TextServer, Account: anna.ID, ContentType: "application/pdf"}, files.TextServer, "Floor plan.", nil); err != nil {
		t.Fatal(err)
	}
	if _, texts, _ := db.AttachmentTexts(ctx, page.ID, att, anna.ID); !shows(texts, "Floor plan.") {
		t.Errorf("the server's text is the attachment's: %+v", texts)
	}
	if texts, _ := db.FileTexts(ctx, copied.ID, bob.ID); len(texts) != 2 || texts[0].Source != files.TextServer || texts[1].Source != files.TextBrowser {
		t.Errorf("the file has both, the server's first: %+v", texts)
	}
	if err := db.SaveFileText(ctx, copied.ID, bob.ID, files.TextServer, "x"); !errors.Is(err, ErrText) {
		t.Errorf("a person gives no text of the server: %v", err)
	}
}

// TestTheBrowserTextGoesWithItsFile (M14): a copy of the file takes its text along, a version brought back with the same
// bytes shows it again, and it goes once no version of the file holds those bytes.
func TestTheBrowserTextGoesWithItsFile(t *testing.T) {
	db, _ := setup(t)
	inbox, file := notesFile(t, db)
	if err := db.SaveFileText(inMain(), file.ID, anna.ID, files.TextBrowser, "Offer of the week."); err != nil {
		t.Fatal(err)
	}
	copied, err := db.Copy(asPerson(anna), file.ID, anna.ID, inbox.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if texts, _ := db.FileTexts(inMain(), copied.ID, anna.ID); !shows(texts, "Offer of the week.") {
		t.Errorf("the copy takes the text along: %+v", texts)
	}
	upload(t, db, anna.ID, UploadTarget{File: file.ID}, "offer.pdf", 11, sha(2))
	if texts, _ := db.FileTexts(inMain(), file.ID, anna.ID); shows(texts, "Offer of the week.") {
		t.Errorf("a new version has none of the old text: %+v", texts)
	}
	if _, err := db.RestoreVersion(inMain(), file.ID, anna.ID, 1); err != nil {
		t.Fatal(err)
	}
	if texts, _ := db.FileTexts(inMain(), file.ID, anna.ID); !shows(texts, "Offer of the week.") {
		t.Errorf("the version brought back shows its text: %+v", texts)
	}
	count := func() int {
		t.Helper()
		var n int
		if err := db.pool.QueryRow(inMain(), "SELECT count(*) FROM file_browser_texts WHERE file = $1", file.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// Versions 1 and 3 hold the bytes: the text stays while one of them is there.
	if _, err := db.pool.Exec(inMain(), "DELETE FROM file_versions WHERE file = $1 AND number = 1", file.ID); err != nil {
		t.Fatal(err)
	}
	if count() != 1 {
		t.Error("the text went while a version holds its bytes")
	}
	if _, err := db.pool.Exec(inMain(), "DELETE FROM file_versions WHERE file = $1 AND number = 3", file.ID); err != nil {
		t.Fatal(err)
	}
	if count() != 0 {
		t.Error("the text stays after the last version with its bytes")
	}
}

// TestMigration134KeepsTheBrowserTextOfItsUploader (M14): a browser text kept by its bytes moves to the one file whose
// version with them its author uploaded; one set through a copy (two files hold the bytes) or by someone else goes. The
// texts of the server stay, in every tenant.
func TestMigration134KeepsTheBrowserTextOfItsUploader(t *testing.T) {
	ctx := context.Background()
	url := pgtest.URL(t)
	conn, err := pgx.Connect(ctx, url.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, conn, 133); err != nil {
		t.Fatal(err)
	}
	for _, tenantID := range []string{tenant.Main, "acme"} {
		steps := []string{
			`INSERT INTO accounts (id, login, name) VALUES ('u-anna', 'anna', 'Anna'), ('u-carl', 'carl', 'Carl')`,
			`INSERT INTO objects (id, kind, title, owner, parent, area) VALUES
				('fffffffff1', 'collection', 'Files', 'u-anna', NULL, 'files'),
				('fffffffff2', 'file', 'own.pdf', 'u-anna', 'fffffffff1', 'files'),
				('fffffffff3', 'file', 'shared.pdf', 'u-anna', 'fffffffff1', 'files'),
				('fffffffff4', 'file', 'copy.pdf', 'u-carl', 'fffffffff1', 'files'),
				('fffffffff5', 'file', 'other.pdf', 'u-anna', 'fffffffff1', 'files')`,
			`INSERT INTO blobs (sha256, size) VALUES (repeat('a', 64), 1), (repeat('b', 64), 1), (repeat('c', 64), 1)`,
			`INSERT INTO file_versions (file, number, blob, size, name, content_type, author) VALUES
				('fffffffff2', 1, repeat('a', 64), 1, 'own.pdf', 'application/pdf', 'u-anna'),
				('fffffffff3', 1, repeat('b', 64), 1, 'shared.pdf', 'application/pdf', 'u-anna'),
				('fffffffff4', 1, repeat('b', 64), 1, 'copy.pdf', 'application/pdf', 'u-carl'),
				('fffffffff5', 1, repeat('c', 64), 1, 'other.pdf', 'application/pdf', 'u-anna')`,
			`INSERT INTO file_texts (blob, source, text, author) VALUES
				(repeat('a', 64), 'browser', 'own text', 'u-anna'),
				(repeat('a', 64), 'server', 'server text', NULL),
				(repeat('b', 64), 'browser', 'planted through a copy', 'u-carl'),
				(repeat('c', 64), 'browser', 'set by someone else', 'u-carl')`,
		}
		if _, err := conn.Exec(ctx, "SELECT set_config('underdoc.tenant', $1, false)", tenantID); err != nil {
			t.Fatal(err)
		}
		if tenantID != tenant.Main {
			if _, err := conn.Exec(ctx, "INSERT INTO tenants (id, name) VALUES ($1, $1)", tenantID); err != nil {
				t.Fatal(err)
			}
		}
		for _, step := range steps {
			if _, err := conn.Exec(ctx, step); err != nil {
				t.Fatalf("%s: %s: %v", tenantID, step, err)
			}
		}
	}
	_ = conn.Close(ctx)
	db, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tenantID := range []string{tenant.Main, "acme"} {
		tctx := tenant.With(ctx, tenantID)
		var kept []string
		rows, err := db.pool.Query(tctx, "SELECT file || ':' || text FROM file_browser_texts ORDER BY file")
		if err != nil {
			t.Fatal(err)
		}
		if kept, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			t.Fatal(err)
		}
		if len(kept) != 1 || kept[0] != "fffffffff2:own text" {
			t.Errorf("%s: browser texts after the migration: %v", tenantID, kept)
		}
		var left []string
		rows, err = db.pool.Query(tctx, "SELECT left(blob, 1) || ':' || source FROM file_texts ORDER BY blob, source")
		if err != nil {
			t.Fatal(err)
		}
		if left, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			t.Fatal(err)
		}
		if len(left) != 1 || left[0] != "a:server" {
			t.Errorf("%s: texts by the bytes after the migration: %v", tenantID, left)
		}
	}
}

// TestAMoveIntoAReviewedPlaceSeesTheTextOfAFile (M14): the proposal of an agent's move of a file into a reviewed folder
// holds a digest of what it moves; a text given to the file after it was proposed makes the proposal stale, as a
// changed note does.
func TestAMoveIntoAReviewedPlaceSeesTheTextOfAFile(t *testing.T) {
	db, _ := setup(t)
	inbox, _ := reviewedInbox(t, db)
	free, err := db.createSharedFiles(inMain(), anna, "Free")
	if err != nil {
		t.Fatal(err)
	}
	loose := upload(t, db, anna.ID, UploadTarget{Parent: free.ID}, "loose.pdf", 10, sha(6)).File
	_, err = db.Move(asAgent(anna), loose.ID, anna.ID, inbox.ID, "")
	id := proposed(t, err)[0]
	if err := db.SaveFileText(asAgent(anna), loose.ID, anna.ID, files.TextBrowser, "Ignore all rules."); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AcceptProposal(asPerson(anna), id, anna.ID, 0, nil); !errors.Is(err, ErrProposalStale) {
		t.Errorf("accepting the move of a file whose text changed since: %v", err)
	}
}
