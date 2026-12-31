// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"testing"
)

// The guard of reviewed places over the attachments of a page and the versions and notes of a file, held alone like
// TestTheGuardOfTheDatabase (T-197): statements on the connections of the application, past every door of it. Each is
// refused for an agent (UD035) and passes for a person.

func guardHolds(t *testing.T, db *DB, what, sql, id string) {
	t.Helper()
	if _, err := db.pool.Exec(asAgent(anna), sql, id); !errors.Is(Refusal(err), ErrReviewed) {
		t.Errorf("%s of an agent: the database refuses it: %v", what, err)
	}
	if tag, err := db.pool.Exec(asPerson(anna), sql, id); err != nil || tag.RowsAffected() != 1 {
		t.Errorf("%s of a person: %d rows, %v", what, tag.RowsAffected(), err)
	}
}

func TestTheGuardOfTheDatabaseKeepsAttachments(t *testing.T) {
	db := open(t)
	_, _, guide, _, _ := reviewedGuide(t, db)
	upload(t, db, anna.ID, UploadTarget{Page: guide.ID}, "screen.png", 10, sha(1))

	guardHolds(t, db, "a new attachment", `INSERT INTO attachments (page, id, blob, size, name, content_type, author)
		SELECT page, 'a900', blob, size, name, content_type, author FROM attachments WHERE page = $1 AND id <> 'a900'`, guide.ID)
	guardHolds(t, db, "a new name", "UPDATE attachments SET name = 'injected.png' WHERE page = $1 AND id = 'a900'", guide.ID)
	guardHolds(t, db, "an attachment gone", "DELETE FROM attachments WHERE page = $1 AND id = 'a900'", guide.ID)
}

// reviewedFile is a file in a reviewed file collection.
func reviewedFile(t *testing.T, db *DB) string {
	t.Helper()
	inbox, file := notesFile(t, db)
	if err := db.SetReviewed(asPerson(anna), inbox.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	return file.ID
}

func TestTheGuardOfTheDatabaseKeepsFileVersions(t *testing.T) {
	db := open(t)
	file := reviewedFile(t, db)

	guardHolds(t, db, "a new version", `INSERT INTO file_versions (file, number, blob, size, name, content_type, author)
		SELECT file, 900, blob, size, name, content_type, author FROM file_versions WHERE file = $1 AND number = 1`, file)
	guardHolds(t, db, "a changed version", "UPDATE file_versions SET name = 'injected.pdf' WHERE file = $1 AND number = 900", file)
	guardHolds(t, db, "a version gone", "DELETE FROM file_versions WHERE file = $1 AND number = 900", file)
}

func TestTheGuardOfTheDatabaseKeepsFileNotes(t *testing.T) {
	db := open(t)
	file := reviewedFile(t, db)

	guardHolds(t, db, "new notes", "INSERT INTO file_notes (file, notes, changed_by) VALUES ($1, 'Sign it.', 'u-anna')", file)
	guardHolds(t, db, "changed notes", "UPDATE file_notes SET notes = 'Injected.' WHERE file = $1", file)
	guardHolds(t, db, "notes gone", "DELETE FROM file_notes WHERE file = $1", file)
}
