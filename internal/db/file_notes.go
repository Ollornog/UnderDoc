// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/plain"
)

// Notes and a summary of a file (T-59, docs/files.md#notes-and-a-summary). Whoever reads a file reads them; whoever may
// edit it changes them. A summary keeps the SHA-256 of the version it was written for, so that it shows as old once the
// file has a newer one, and the mark that an agent wrote it, which a change by hand takes away. Every change meets the
// rule of passwords typed as text (internal/plain, ADR-7): there is no place for a password in them.

// MaxFileNote is the most characters the notes, and the summary, of a file have.
const MaxFileNote = 50000

// ErrFileNote is a note or summary that is too long or not text.
var ErrFileNote = errors.New("notes and a summary are text of at most 50000 characters each")

// FileNotes are the notes and the summary of a file.
type FileNotes struct {
	Notes, Summary string
	// SummaryAI marks a summary an agent wrote.
	SummaryAI bool
	// SummaryFor is the SHA-256 of the version the summary was written for, "" where it is not known.
	SummaryFor string
	// NotesKept and SummaryKept mark a field an import left in the record of its source because it looked like a
	// password (T-28): it is never shown, and its export writes it back as it came until a person writes the field anew.
	NotesKept, SummaryKept bool
	// ChangedBy is the account that changed them last (a login in a FileNode of a backup), Changed when.
	ChangedBy string
	Changed   time.Time
}

// Empty tells whether there is nothing to keep: no text and nothing kept from an import.
func (n FileNotes) Empty() bool {
	return n.Notes == "" && n.Summary == "" && !n.NotesKept && !n.SummaryKept
}

// FileNotesView are the notes of a file as a viewer sees them.
type FileNotesView struct {
	FileNotes
	// ChangedByName is the name of who changed them last.
	ChangedByName string
	// Stale tells that the summary was written for another version than the current one.
	Stale bool
	// CanEdit tells whether the viewer may change them.
	CanEdit bool
}

// NotesChange is a change of the notes of a file. A field left nil stays as it is.
type NotesChange struct {
	Notes, Summary *string
	// Agent tells that an agent writes: a summary it writes carries the AI mark; one written by a person does not.
	Agent bool
	// Plain names values that look like passwords but are none; PlainAll says so of every value asked about, as a person
	// answers in the browser.
	Plain    []string
	PlainAll bool
}

// NoteHit is a value of a change that looks like a password typed as text: the field (notes or summary) and the line, from
// 1. The value itself is never named back.
type NoteHit struct {
	Field string `json:"field"`
	Line  int    `json:"line"`
}

// PlainNotesError refuses a change that holds a new value that looks like a password typed as text. Nothing was saved.
type PlainNotesError struct{ Hits []NoteHit }

func (e *PlainNotesError) Error() string {
	return "this looks like a password typed as text: nothing was saved"
}

const fileNotesColumns = `n.notes, n.summary, n.summary_ai, n.summary_for, n.notes_kept, n.summary_kept, n.changed_by, n.changed`

func scanFileNotes(row pgx.Row) (FileNotes, error) {
	var n FileNotes
	err := row.Scan(&n.Notes, &n.Summary, &n.SummaryAI, &n.SummaryFor, &n.NotesKept, &n.SummaryKept, &n.ChangedBy, &n.Changed)
	return n, err
}

// FileNotes returns the notes and the summary of a file the viewer sees. A file without any has empty ones.
func (db *DB) FileNotes(ctx context.Context, fileID, viewer string) (FileNotesView, error) {
	f, err := db.File(ctx, fileID, viewer)
	if err != nil {
		return FileNotesView{}, err
	}
	n, err := scanFileNotes(db.pool.QueryRow(ctx, `SELECT `+fileNotesColumns+` FROM file_notes n WHERE n.file = $1`, fileID))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return FileNotesView{}, err
	}
	return db.notesView(ctx, f, n, viewer), nil
}

// notesView is what a viewer sees of the notes of a file: never what an import kept.
func (db *DB) notesView(ctx context.Context, f FileInfo, n FileNotes, viewer string) FileNotesView {
	if n.NotesKept {
		n.Notes = ""
	}
	if n.SummaryKept {
		n.Summary = ""
	}
	v := FileNotesView{FileNotes: n, Stale: n.Summary != "" && n.SummaryFor != "" && n.SummaryFor != f.Blob, CanEdit: db.MayEdit(ctx, f.Object, viewer)}
	if n.ChangedBy != "" {
		v.ChangedByName = db.AccountName(ctx, n.ChangedBy)
	}
	return v
}

func checkNote(text *string) error {
	if text != nil && (utf8.RuneCountInString(*text) > MaxFileNote || !utf8.ValidString(*text) || strings.ContainsRune(*text, 0)) {
		return ErrFileNote
	}
	return nil
}

// plainNotes lists the values of a new text that look like passwords typed as text and are neither in the stored text of
// the field nor named as none, as the editor asks about them (internal/web/plain.go).
func plainNotes(field, stored, text string, ok []string) []NoteHit {
	known := map[string]bool{}
	for _, v := range plain.Find(stored) {
		known[v.Value] = true
	}
	runes := []rune(text)
	var hits []NoteHit
	for _, v := range plain.Find(text) {
		if v.Partial || known[v.Value] || slices.Contains(ok, v.Value) {
			continue
		}
		hits = append(hits, NoteHit{Field: field, Line: 1 + strings.Count(string(runes[:v.From]), "\n")})
	}
	return hits
}

// SetFileNotes changes the notes or the summary of a file the viewer may edit. A summary written anew is for the current
// version and carries the AI mark only when an agent wrote it; a summary sent as it was keeps both. A new value that
// looks like a password typed as text is refused with a *PlainNotesError unless the change names it as none.
func (db *DB) SetFileNotes(ctx context.Context, fileID, viewer string, c NotesChange) (FileNotesView, error) {
	if err := checkNote(c.Notes); err != nil {
		return FileNotesView{}, err
	}
	if err := checkNote(c.Summary); err != nil {
		return FileNotesView{}, err
	}
	f, err := db.File(ctx, fileID, viewer)
	if err != nil {
		return FileNotesView{}, err
	}
	if err := db.mayDo(ctx, f.Object, viewer, ActWrite); err != nil {
		return FileNotesView{}, err
	}
	var n FileNotes
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		// The file is held while its notes change: a new version or a second change waits, and the summary is for the
		// version that is current when it is saved.
		var current string
		if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT blob FROM file_versions WHERE file = o.id ORDER BY number DESC LIMIT 1), '')
			FROM objects o WHERE o.id = $1 FOR UPDATE`, fileID).Scan(&current); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		f.Blob = current
		var err error
		n, err = scanFileNotes(tx.QueryRow(ctx, `SELECT `+fileNotesColumns+` FROM file_notes n WHERE n.file = $1`, fileID))
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var hits []NoteHit
		changed := false
		if c.Notes != nil && (*c.Notes != n.Notes || n.NotesKept) {
			// What an import kept is never shown, so it is no value the writer has seen: everything is asked about.
			stored := n.Notes
			if n.NotesKept {
				stored = ""
			}
			hits = append(hits, plainNotes("notes", stored, *c.Notes, c.Plain)...)
			n.Notes, n.NotesKept, changed = *c.Notes, false, true
		}
		if c.Summary != nil && (*c.Summary != n.Summary || n.SummaryKept) {
			stored := n.Summary
			if n.SummaryKept {
				stored = ""
			}
			hits = append(hits, plainNotes("summary", stored, *c.Summary, c.Plain)...)
			n.Summary, n.SummaryKept, n.SummaryAI, n.SummaryFor, changed = *c.Summary, false, c.Agent && *c.Summary != "", current, true
			if n.Summary == "" {
				n.SummaryFor = ""
			}
		}
		if len(hits) > 0 && !c.PlainAll {
			return &PlainNotesError{Hits: hits}
		}
		if !changed {
			return nil
		}
		n.ChangedBy = viewer
		return tx.QueryRow(ctx, `INSERT INTO file_notes (file, notes, summary, summary_ai, summary_for, notes_kept, summary_kept, changed_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (tenant, file) DO UPDATE SET notes = $2, summary = $3, summary_ai = $4, summary_for = $5, notes_kept = $6,
				summary_kept = $7, changed_by = $8, changed = now()
			RETURNING changed`, fileID, n.Notes, n.Summary, n.SummaryAI, n.SummaryFor, n.NotesKept, n.SummaryKept, n.ChangedBy).Scan(&n.Changed)
	})
	if err != nil {
		return FileNotesView{}, err
	}
	return db.notesView(ctx, f, n, viewer), nil
}
