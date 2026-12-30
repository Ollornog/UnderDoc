// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/files"
)

// The text of files for the search (ADR-24): three ways, each switched on by the hoster, the tenant and the user in turn.
// What the server reads (server, ocr, ai) belongs to the content of a version, a blob, and to the type it read it as
// (migration 138, N13 of review round 10): it comes from the bytes and that type alone, so equal content of one type is
// read once, and a reading as another type, the bytes uploaded under another name, never stands for this one. What a browser sends belongs to the file it was sent for and the bytes of its version
// (file_browser_texts, migration 134, M14 of review round 8): it is a person's claim, checked against the right to change
// that one file, and so holds for no other file and no attachment with the same bytes. Each way keeps its own, so the
// search knows where it came from.

// Ways says which ways of reading the text of files are on.
type Ways struct {
	Browser, Server, AI bool
}

// WaySettings is what the tenant or a user set; nil takes it from above.
type WaySettings struct {
	Browser, Server, AI *bool
}

// Sources of a text the server reads from the bytes of a blob (files.TextServer and the others); the browser's is kept
// by its file (SaveFileText).
var textSources = map[string]bool{"server": true, "ocr": true, "ai": true}

// MaxFileText is the most text kept of one file, in bytes.
const MaxFileText = 1 << 20

// ErrText is a text that is not valid UTF-8, or a source that does not exist. A text that is too long is cut.
var ErrText = errors.New("a text is valid UTF-8 of at most 1 MiB from a known source")

// TextSettings returns what the tenant set ("" for account) or a user set.
func (db *DB) TextSettings(ctx context.Context, account string) (WaySettings, error) {
	var s WaySettings
	err := db.pool.QueryRow(ctx, "SELECT browser, server, ai FROM text_settings WHERE account = $1", account).Scan(&s.Browser, &s.Server, &s.AI)
	if errors.Is(err, pgx.ErrNoRows) {
		return WaySettings{}, nil
	}
	return s, err
}

// SetTextSettings keeps what the tenant ("" for account) or a user switched on or off.
func (db *DB) SetTextSettings(ctx context.Context, account string, s WaySettings) error {
	_, err := db.pool.Exec(ctx, `INSERT INTO text_settings (account, browser, server, ai) VALUES ($1, $2, $3, $4)
		ON CONFLICT (tenant, account) DO UPDATE SET browser = EXCLUDED.browser, server = EXCLUDED.server, ai = EXCLUDED.ai`, account, s.Browser, s.Server, s.AI)
	return err
}

// TextWays is what holds for a user: a way is on only where the hoster allows it, and the tenant and the user, where they
// set it, leave it on. Unset means on.
func (db *DB) TextWays(ctx context.Context, hoster Ways, user string) (Ways, error) {
	tenant, err := db.TextSettings(ctx, "")
	if err != nil {
		return Ways{}, err
	}
	own, err := db.TextSettings(ctx, user)
	if err != nil {
		return Ways{}, err
	}
	on := func(allowed bool, layers ...*bool) bool {
		for _, l := range layers {
			if l != nil && !*l {
				return false
			}
		}
		return allowed
	}
	return Ways{Browser: on(hoster.Browser, tenant.Browser, own.Browser), Server: on(hoster.Server, tenant.Server, own.Server),
		AI: on(hoster.AI, tenant.AI, own.AI)}, nil
}

// QueueText puts work for the server on the queue for a blob read as contentType: one job per way, once, and none for a
// way that read the blob as that type already (N13 of review round 10, migration 138). The same bytes uploaded again
// are not read again, by OCR or a model neither, and a reading as another type is a text of its own: it never replaces
// the text of a file whose version has the bytes as this type.
func (db *DB) QueueText(ctx context.Context, sha, contentType, account string, ways ...string) error {
	for _, way := range ways {
		if _, err := db.pool.Exec(ctx, `INSERT INTO text_jobs (blob, way, account, content_type) SELECT $1, $2, $3, $4
			WHERE NOT EXISTS (SELECT 1 FROM file_texts WHERE blob = $1 AND source = $2 AND content_type = $4)
			ON CONFLICT (tenant, blob, way, content_type) DO NOTHING`, sha, way, account, contentType); err != nil {
			return err
		}
	}
	return nil
}

// TextJob is work for the server.
type TextJob struct {
	Blob, Way, Account, ContentType string
	Tries                           int
}

// MaxTextTries is how often a job is tried before it stays failed.
const MaxTextTries = 3

// ClaimTextJob takes the next job that is due and marks it as tried, so another worker passes it by; a job whose worker
// stops is tried again later. None is ErrNotFound.
func (db *DB) ClaimTextJob(ctx context.Context, hold time.Duration) (TextJob, error) {
	var j TextJob
	err := db.pool.QueryRow(ctx, `UPDATE text_jobs SET tries = tries + 1, due = now() + $2 * interval '1 second'
		WHERE (blob, way, content_type) = (SELECT blob, way, content_type FROM text_jobs WHERE due <= now() AND tries < $1 ORDER BY due LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING blob, way, account, content_type, tries`, MaxTextTries, hold.Seconds()).Scan(&j.Blob, &j.Way, &j.Account, &j.ContentType, &j.Tries)
	if errors.Is(err, pgx.ErrNoRows) {
		return TextJob{}, ErrNotFound
	}
	return j, err
}

// FinishTextJob ends a job: with its text kept, or failed with why; a failure is tried again later until MaxTextTries.
// source is the way that read, empty where none did (a blob too large, a way switched off). What OCR or a model read and
// found nothing in is kept as an empty text, so the next upload of the bytes does not read them again; the readers pass
// it by (file_texts_of). The server's own reading is cheap and leads a PDF without text on to OCR by the ways of whoever
// uploads it, so its empty result is not kept.
func (db *DB) FinishTextJob(ctx context.Context, j TextJob, source, text string, failure error) error {
	if failure != nil {
		_, err := db.pool.Exec(ctx, `UPDATE text_jobs SET failed = $4, due = now() + interval '10 minutes' * tries
			WHERE blob = $1 AND way = $2 AND content_type = $3`, j.Blob, j.Way, j.ContentType, failure.Error())
		return err
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if text != "" || source == files.TextOCR || source == files.TextAI {
			if err := saveText(ctx, tx, j.Blob, j.ContentType, source, text, j.Account); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, "DELETE FROM text_jobs WHERE blob = $1 AND way = $2 AND content_type = $3", j.Blob, j.Way, j.ContentType)
		return err
	})
}

// saveText keeps a text the server read of a blob as contentType from one source, replacing what that source said of
// that reading before. The same bytes read as the same type give the same text, whoever uploaded them, so it holds for
// every file and attachment with them as that type (file_reading, migration 138).
func saveText(ctx context.Context, tx pgx.Tx, sha, contentType, source, text, author string) error {
	if !textSources[source] {
		return ErrText
	}
	text = cutText(text)
	_, err := tx.Exec(ctx, `INSERT INTO file_texts (blob, content_type, source, text, author) VALUES ($1, $2, $3, $4, nullif($5, ''))
		ON CONFLICT (tenant, blob, source, content_type) DO UPDATE SET text = EXCLUDED.text, author = EXCLUDED.author, at = now()`,
		sha, contentType, source, text, author)
	return err
}

// cutText cleans a text and cuts it to MaxFileText.
func cutText(text string) string {
	text = cleanText(text)
	if len(text) > MaxFileText {
		// A rune cut in half at the end is dropped.
		text = strings.ToValidUTF8(text[:MaxFileText], "")
	}
	return text
}

// FileText is a text of a file and where it came from.
type FileText struct {
	Source string
	Text   string
	At     time.Time
}

// SaveFileText keeps the text the browser of a user read from the current version of a file (ADR-24, the way of the
// browser; source is files.TextBrowser, the one source a person gives). Who may change the file may give its text, and
// it is kept for this file and the bytes of this version alone (M14): a copy of the same bytes elsewhere gives that copy
// its text, never this one. In a reviewed place an agent is refused (ErrReviewed through mayDo), as for a rename: the
// text is no proposal, a person's browser reads it again.
func (db *DB) SaveFileText(ctx context.Context, fileID, viewer, source, text string) error {
	if source != files.TextBrowser || !utf8.ValidString(text) {
		return ErrText
	}
	f, err := db.File(ctx, fileID, viewer)
	if err != nil {
		return err
	}
	if err := db.mayDo(ctx, f.Object, viewer, ActWrite); err != nil {
		return err
	}
	// The version may change meanwhile: then the text stands for the bytes it was read from and shows only where they are
	// the current version of this file again.
	_, err = db.pool.Exec(ctx, `INSERT INTO file_browser_texts (file, blob, text, author) VALUES ($1, $2, $3, $4)
		ON CONFLICT (tenant, file, blob) DO UPDATE SET text = EXCLUDED.text, author = EXCLUDED.author, at = now()`,
		f.ID, f.Blob, cutText(text), viewer)
	return err
}

// textsOf reads the texts of a blob, of the file f, or of an attachment (file empty) of the type contentType, the best
// first (file_texts_of).
func (db *DB) textsOf(ctx context.Context, blob, file, contentType string) ([]FileText, error) {
	rows, err := db.pool.Query(ctx, `SELECT source, text, at FROM file_texts_of($1, $2, $3) ORDER BY rank`, blob, file, contentType)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (FileText, error) {
		var t FileText
		err := row.Scan(&t.Source, &t.Text, &t.At)
		return t, err
	})
}

// FileTexts returns the texts of the current version of a file the viewer sees, the best first: what the content says
// itself before what was recognised in pixels.
func (db *DB) FileTexts(ctx context.Context, fileID, viewer string) ([]FileText, error) {
	f, err := db.File(ctx, fileID, viewer)
	if err != nil {
		return nil, err
	}
	return db.textsOf(ctx, f.Blob, f.ID, "")
}

// UseAIPages counts pages a model for OCR read for an account this month, refused with ErrQuota if that passes the
// quota of the user or of the tenant (0: none).
func (db *DB) UseAIPages(ctx context.Context, account string, pages, userQuota, tenantQuota int) error {
	month := time.Now().UTC().Format("2006-01") + "-01"
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockQuota); err != nil {
			return err
		}
		var mine, all int
		if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT pages FROM ai_ocr_usage WHERE account = $1 AND month = $2), 0),
			coalesce((SELECT sum(pages) FROM ai_ocr_usage WHERE month = $2), 0)`, account, month).Scan(&mine, &all); err != nil {
			return err
		}
		if (userQuota > 0 && mine+pages > userQuota) || (tenantQuota > 0 && all+pages > tenantQuota) {
			return ErrQuota
		}
		_, err := tx.Exec(ctx, `INSERT INTO ai_ocr_usage (account, month, pages) VALUES ($1, $2, $3)
			ON CONFLICT (tenant, account, month) DO UPDATE SET pages = ai_ocr_usage.pages + EXCLUDED.pages`, account, month, pages)
		return err
	})
}

// cleanText trims a text and drops what no search needs.
// cleanText trims a text at both ends, but keeps its page breaks (files.PageBreak), so a PDF that starts or ends with an
// empty page keeps its pages counted (ADR-34).
func cleanText(text string) string { return strings.Trim(strings.ToValidUTF8(text, ""), " \t\r\n\v") }
