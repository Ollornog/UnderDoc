// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Proposals of files in reviewed places (T-124, docs/page-kinds.md#reviewed-folders). What an agent uploads into a
// reviewed place, a new version of a file there, an attachment of human documentation there and the notes of a file
// there wait as proposals, as a change of the text does. The bytes of a proposed file lie in the store as every file's
// do (the table blobs), named by proposals.blob so the cleaning of the store keeps them; they count in the storage of
// the tenant with the proposal, and only who may decide the proposal reads them (ProposalContent). Accepting makes the
// file, the version or the attachment as the person, in one transaction with the end of the proposal.

// filePayload is what a proposal of a file, a version, an attachment or notes keeps besides its bytes: for a new file
// whether it takes a free name (an upload that only adds, ADR-29), for an attachment the ID it gets, for notes what the
// agent wrote and the values it named as no passwords.
type filePayload struct {
	AsNew      bool     `json:"asNew,omitempty"`
	Attachment string   `json:"attachment,omitempty"`
	Notes      *string  `json:"notes,omitempty"`
	Summary    *string  `json:"summary,omitempty"`
	Plain      []string `json:"plain,omitempty"`
}

// fileWas is what a proposal of a version or of notes remembers of its file: the number of its latest version, and
// when its notes changed last (UnixMicro, 0 for never).
type fileWas struct {
	Version int   `json:"version"`
	Notes   int64 `json:"notes"`
}

// fileProposesIn tells, inside the transaction of a change of a file and under the lock of the mode, whether the change
// of the request waits as a proposal: one of an agent, of a file in a reviewed place.
func fileProposesIn(ctx context.Context, tx pgx.Tx, o Object) (bool, error) {
	if !requestAgent(ctx) || o.Kind != KindFile {
		return false, nil
	}
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockReviewed); err != nil {
		return false, err
	}
	return inReviewed(ctx, tx, o.ID)
}

// latestVersion is the number of the latest version of a file, 0 for none.
func latestVersion(ctx context.Context, q execer, fileID string) (int, error) {
	var n int
	err := q.QueryRow(ctx, "SELECT coalesce(max(number), 0) FROM file_versions WHERE file = $1", fileID).Scan(&n)
	return n, err
}

// uploadWaits tells whether an upload of an agent becomes a proposal: into a reviewed place, as a version of a file
// there, or as an attachment of human documentation there. It runs in the transaction of the upload under the lock of
// the mode.
func uploadWaits(ctx context.Context, tx pgx.Tx, u Upload, target Object) (bool, error) {
	if u.Page != "" && !waitsKind(target.Kind, target.PageKind) {
		return false, nil
	}
	return inReviewed(ctx, tx, target.ID)
}

// proposeUpload turns a complete upload of an agent into a proposal where it waits (uploadWaits), inside the
// transaction of the upload: the upload ends, its bytes go into the store (adopt) and the proposal names them. It
// answers nil where the upload does not wait, and the caller goes on. A new file with the name of a file in its folder
// becomes a proposal of a new version of that file, as an upload of a person does, unless it only adds (asNew).
func (db *DB) proposeUpload(ctx context.Context, tx pgx.Tx, u Upload, target Object, viewer, sha string, size int64, contentType string, asNew bool, checks *uploadChecks, adopt func() error) (*Proposed, error) {
	wait, err := uploadWaits(ctx, tx, u, target)
	if err != nil || !wait {
		return nil, err
	}
	object, op, name := target.ID, ProposeAttach, u.Name
	var payload filePayload
	var was []byte
	switch {
	case u.File != "":
		op, name = ProposeVersion, target.Title
	case u.Parent != "":
		op = ProposeFile
		if asNew {
			payload.AsNew = true
			if name, err = freeName(ctx, tx, u.Parent, u.Name); err != nil {
				return nil, err
			}
			break
		}
		existing, err := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM objects o WHERE parent = $1 AND lower(title) = lower($2) AND `+alive+`
			ORDER BY kind = 'file' DESC LIMIT 1`, u.Parent, u.Name))
		switch {
		case err == nil && existing.Kind != KindFile:
			return nil, fmt.Errorf("%w: a %s has this name", ErrPlace, existing.Kind)
		case err == nil:
			// The same name: a new version of that file, which the agent must be allowed to change.
			if checks.refused, err = decide(ctx, tx, existing, viewer, ActWrite); err != nil {
				return nil, err
			}
			if err := db.openInShare(ctx, checks, existing); err != nil {
				return nil, err
			}
			object, op, name = existing.ID, ProposeVersion, existing.Title
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, err
		}
	default:
		// The ID the attachment will have is given out now, so the agent can name it in the text it proposes.
		var number int
		if err := tx.QueryRow(ctx, "UPDATE objects SET next_attachment = next_attachment + 1 WHERE id = $1 RETURNING next_attachment - 1", u.Page).Scan(&number); err != nil {
			return nil, err
		}
		payload.Attachment = fmt.Sprintf("a%d", number)
	}
	if op == ProposeVersion {
		n, err := latestVersion(ctx, tx, object)
		if err != nil {
			return nil, err
		}
		if was, err = json.Marshal(fileWas{Version: n}); err != nil {
			return nil, err
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if err := roomForProposals(ctx, tx, object, viewer); err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, "DELETE FROM uploads WHERE id = $1 AND owner = $2 AND received = size", u.ID, viewer)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrUpload
	}
	if _, err := tx.Exec(ctx, "INSERT INTO blobs (sha256, size) VALUES ($1, $2) ON CONFLICT (tenant, sha256) DO NOTHING", sha, size); err != nil {
		return nil, err
	}
	if err := adopt(); err != nil {
		return nil, err
	}
	// A newer version proposed by the same person's agents takes the place of the older one.
	if op == ProposeVersion {
		if _, err := tx.Exec(ctx, "DELETE FROM proposals WHERE object = $1 AND op = 'version' AND author = $2", object, viewer); err != nil {
			return nil, err
		}
	}
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO proposals (object, op, payload, author, wider, was, blob, size, name, content_type)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		object, op, raw, viewer, requestWider(ctx), was, sha, size, name, contentType).Scan(&id); err != nil {
		return nil, err
	}
	if err := withinStorage(ctx, tx); err != nil {
		return nil, err
	}
	return &Proposed{Object: object, IDs: []int64{id}, Attachment: payload.Attachment}, nil
}

// markProposedUpload marks a proposed upload of an agent as written after reading what fewer may read, where the
// upload of it would be marked (markReupload, T-40): the person who decides it sees so.
func (db *DB) markProposedUpload(ctx context.Context, viewer, sha string, p *Proposed) error {
	read, err := db.ReadBlob(ctx, viewer, sha)
	if err != nil || !read {
		return err
	}
	readers, err := db.ReadersOf(ctx, p.Object)
	if err != nil {
		return err
	}
	wider, err := db.ReadsAgainstBlob(ctx, viewer, readers, sha)
	if err != nil || !wider {
		return err
	}
	_, err = db.pool.Exec(ctx, "UPDATE proposals SET wider = true WHERE id = ANY ($1)", p.IDs)
	return err
}

// describeFile says what a proposal of a file, a version, an attachment or notes brings, and whether it is stale: a new
// file whose name is taken meanwhile, a version over a file that got a newer one, an attachment whose ID is taken,
// notes that changed since.
func (db *DB) describeFile(ctx context.Context, o Object, op, name string, payload, was []byte, s shown) (shown, error) {
	var v filePayload
	_ = json.Unmarshal(payload, &v)
	var w fileWas
	if len(was) > 0 {
		if err := json.Unmarshal(was, &w); err != nil {
			return s, err
		}
	}
	var err error
	switch op {
	case ProposeFile:
		s.value = name
		if !v.AsNew {
			s.stale, err = nameTaken(ctx, db.pool, o.ID, name)
		}
	case ProposeVersion:
		var n int
		if n, err = latestVersion(ctx, db.pool, o.ID); err == nil {
			s.stale = n != w.Version
		}
		s.value, s.current = name, o.Title
	case ProposeAttach:
		s.value = name
		err = db.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM attachments WHERE page = $1 AND id = $2)", o.ID, v.Attachment).Scan(&s.stale)
	case ProposeNotes:
		var n FileNotes
		n, err = scanFileNotes(db.pool.QueryRow(ctx, `SELECT `+fileNotesMarked+` FROM file_notes n WHERE n.file = $1`, o.ID))
		if errors.Is(err, pgx.ErrNoRows) {
			n, err = FileNotes{}, nil
		}
		s.value, s.current = notesWords(v, n)
		s.stale = notesStamp(n) != w.Notes
	}
	return s, err
}

// nameTaken tells whether an entry of a folder has a name already, ignoring case.
func nameTaken(ctx context.Context, q execer, folder, name string) (bool, error) {
	var taken bool
	err := q.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM objects WHERE parent = $1 AND lower(title) = lower($2) AND deleted_at IS NULL)", folder, name).Scan(&taken)
	return taken, err
}

// notesStamp is when notes changed last, as fileWas keeps it.
func notesStamp(n FileNotes) int64 {
	if n.Changed.IsZero() {
		return 0
	}
	return n.Changed.UnixMicro()
}

// notesWords says in words what a proposal of notes proposes and what stands there now: the notes, the summary, or
// both under their names.
func notesWords(v filePayload, n FileNotes) (value, current string) {
	var a, b []string
	if v.Notes != nil {
		a, b = append(a, "Notes:\n"+*v.Notes), append(b, "Notes:\n"+n.Notes)
	}
	if v.Summary != nil {
		a, b = append(a, "Summary:\n"+*v.Summary), append(b, "Summary:\n"+n.Summary)
	}
	return strings.Join(a, "\n\n"), strings.Join(b, "\n\n")
}

// acceptFile makes the file, the version or the attachment a proposal brings, as the viewer, in one transaction with
// the end of the proposal, so its bytes always have a reference the cleaning of the store keeps.
func (db *DB) acceptFile(ctx context.Context, p proposalRow, o Object, viewer string) (Accepted, error) {
	var v filePayload
	if err := json.Unmarshal(p.payload, &v); err != nil {
		return Accepted{}, err
	}
	var w fileWas
	if len(p.was) > 0 {
		if err := json.Unmarshal(p.was, &w); err != nil {
			return Accepted{}, err
		}
	}
	if p.op == ProposeVersion {
		if err := db.guardFile(ctx, o); err != nil {
			return Accepted{}, err
		}
	}
	out := Accepted{Object: o.ID, Blob: p.blob, ContentType: p.contentType}
	done := Finished{}
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		// As every write of file bytes: the room is checked under lockQuota (two accepts never both see the same room),
		// then the bytes are held against the cleaning of the store.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockQuota); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockBlobs); err != nil {
			return err
		}
		if _, err := db.proposal(ctx, tx, p.id, true); err != nil {
			return err
		}
		// The folder, the file or the page is locked while the change is made, as for an upload (FOR NO KEY UPDATE,
		// B-7), and must still be out of the trash then: put there since it was read, nothing comes into it (N10 of review
		// round 8). A page or a folder is locked before the proposal goes (B-32), as an upload ending there locks it: the
		// row of the proposal takes the counter of the tenant's storage (migration 021), and a person writing the page held
		// it and waited for the counter. A file keeps the order of every writer of versions, the counter before the file.
		lockPlace := func() error {
			var live bool
			if err := tx.QueryRow(ctx, "SELECT o.deleted_at IS NULL FROM objects o WHERE id = $1 FOR NO KEY UPDATE", o.ID).Scan(&live); err != nil {
				return err
			}
			if !live {
				return ErrProposalStale
			}
			return nil
		}
		if p.op != ProposeVersion {
			if err := lockPlace(); err != nil {
				return err
			}
		}
		// The proposal goes first, so the room it took is free for what it becomes.
		if _, err := tx.Exec(ctx, "DELETE FROM proposals WHERE id = $1", p.id); err != nil {
			return err
		}
		root := ""
		if p.op != ProposeAttach {
			var err error
			if root, err = rootOf(ctx, tx, o.ID); err != nil {
				return err
			}
		}
		if err := db.checkRoom(ctx, tx, root, p.size); err != nil {
			return err
		}
		if p.op == ProposeVersion {
			if err := lockPlace(); err != nil {
				return err
			}
		}
		var err error
		switch p.op {
		case ProposeFile:
			name := p.name
			if v.AsNew {
				if name, err = freeName(ctx, tx, o.ID, p.name); err != nil {
					return err
				}
			} else if taken, err := nameTaken(ctx, tx, o.ID, p.name); err != nil || taken {
				if err == nil {
					err = ErrProposalStale
				}
				return err
			}
			if done.File, err = insertObject(ctx, tx, Object{Kind: KindFile, Title: name, Owner: viewer, Parent: o.ID}); err != nil {
				return err
			}
			done.Version, err = addVersion(ctx, tx, done.File.ID, viewer, p.blob, p.size, name, p.contentType)
			out.Object = done.File.ID
		case ProposeVersion:
			n, err := latestVersion(ctx, tx, o.ID)
			if err != nil {
				return err
			}
			if n != w.Version {
				return ErrProposalStale
			}
			done.File = o
			done.Version, err = addVersion(ctx, tx, o.ID, viewer, p.blob, p.size, o.Title, p.contentType)
			if err != nil {
				return err
			}
		case ProposeAttach:
			var taken bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM attachments WHERE page = $1 AND id = $2)", o.ID, v.Attachment).Scan(&taken); err != nil {
				return err
			}
			if taken || !strings.HasPrefix(v.Attachment, "a") {
				return ErrProposalStale
			}
			if err := holdSpace(ctx, tx, o.ID); err != nil {
				return err
			}
			done.Page, done.Attachment = o.ID, v.Attachment
			_, err = tx.Exec(ctx, `INSERT INTO attachments (page, id, blob, size, name, content_type, author) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				o.ID, v.Attachment, p.blob, p.size, p.name, p.contentType, viewer)
		}
		if err != nil {
			return err
		}
		if err := endWindow(ctx, tx, p, viewer); err != nil {
			return err
		}
		return withinStorage(ctx, tx)
	})
	if err != nil {
		return Accepted{}, err
	}
	out.File = &done
	return out, nil
}

// ProposedContent is the file a proposal brings, for who may decide it: the hash of its bytes in the store, its name
// and type.
type ProposedContent struct {
	Blob, Name, ContentType string
	Size                    int64
}

// ProposalContent returns the file a proposal brings, for a person in the browser who may decide it and whose horizon
// it is not older than (T-124): nobody else reads the bytes of what waits.
func (db *DB) ProposalContent(ctx context.Context, id int64, viewer string) (ProposedContent, error) {
	p, o, err := db.mayReview(ctx, id, viewer)
	if err != nil {
		return ProposedContent{}, err
	}
	if p.blob == "" {
		return ProposedContent{}, ErrNotFound
	}
	if older, err := db.proposalOlder(ctx, o.ID, viewer, p.at, 0); err != nil || older {
		if err == nil {
			err = ErrProposalOlder
		}
		return ProposedContent{}, err
	}
	return ProposedContent{Blob: p.blob, Name: p.name, ContentType: p.contentType, Size: p.size}, nil
}

// proposeNotes keeps a change of notes of an agent to a file in a reviewed place as a proposal, inside the transaction
// of the change, where the file is held: what it would write, and when the notes changed last, so accepting refuses
// notes that changed since.
func proposeNotes(ctx context.Context, tx pgx.Tx, fileID, viewer string, c NotesChange, n FileNotes) (*Proposed, error) {
	raw, err := json.Marshal(filePayload{Notes: c.Notes, Summary: c.Summary, Plain: c.Plain})
	if err != nil {
		return nil, err
	}
	was, err := json.Marshal(fileWas{Notes: notesStamp(n)})
	if err != nil {
		return nil, err
	}
	if err := roomForProposals(ctx, tx, fileID, viewer); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM proposals WHERE object = $1 AND op = 'notes' AND author = $2", fileID, viewer); err != nil {
		return nil, err
	}
	var id int64
	if err := tx.QueryRow(ctx, "INSERT INTO proposals (object, op, payload, author, wider, was) VALUES ($1, 'notes', $2, $3, $4, $5) RETURNING id",
		fileID, raw, viewer, requestWider(ctx), was).Scan(&id); err != nil {
		return nil, err
	}
	if err := withinStorage(ctx, tx); err != nil {
		return nil, err
	}
	return &Proposed{Object: fileID, IDs: []int64{id}}, nil
}

// applyNotes writes the notes a proposal holds, as the viewer, if they did not change since it was made.
func (db *DB) applyNotes(ctx context.Context, p proposalRow, o Object, viewer string) error {
	var v filePayload
	if err := json.Unmarshal(p.payload, &v); err != nil {
		return err
	}
	var w fileWas
	if err := json.Unmarshal(p.was, &w); err != nil {
		return err
	}
	seen := w.Notes
	_, err := db.SetFileNotes(ctx, o.ID, viewer, NotesChange{Notes: v.Notes, Summary: v.Summary, Agent: true, Plain: v.Plain, seen: &seen})
	return err
}
