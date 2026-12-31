// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/auth"
	"github.com/Ollornog/UnderDoc/internal/id"
)

// Modes of a share link (ADR-29).
const (
	LinkRead    = "read"
	LinkComment = "comment"
	LinkEdit    = "edit"
	LinkUpload  = "upload"
)

// ErrLink is a link that cannot be made like this: a mode that does not fit the object, or an expiry in the past.
var ErrLink = errors.New("a link reads a page or the files, comments or edits, or uploads into a folder of the files, and ends in the future")

// Link is a share link, without its token: only the hash of the token is kept.
type Link struct {
	ID, Object, ObjectTitle, ObjectKind, Area string
	Mode                                      string
	// Expires is zero for a link without an end.
	Expires     time.Time
	HasPassword bool
	// PasswordHash is the Argon2id hash of the password, for checking it; never shown.
	PasswordHash        string
	CreatedBy, Creator  string
	Created             time.Time
	Frozen              string
	FrozenAt            time.Time
	Released            []string
	Users               int
	ObjectOwner, Parent string
	// History is the choice its maker kept for whoever takes it (T-67, T-91): true the old versions, while the maker
	// still manages the object; false none; nil none kept, so the setting of the tenant holds.
	History *bool
}

const linkColumns = `l.id, l.object, o.title, o.kind, o.area, l.mode, coalesce(l.expires, 'epoch'::timestamptz), l.password <> '', l.password,
	l.created_by, coalesce(a.name, l.created_by), l.created, coalesce(l.frozen, ''), coalesce(l.frozen_at, 'epoch'::timestamptz), l.released,
	(SELECT count(*) FROM share_link_users u WHERE u.link = l.id), o.owner, coalesce(o.parent, ''), l.history`

const linkJoins = ` FROM share_links l JOIN objects o ON o.id = l.object LEFT JOIN accounts a ON a.id = l.created_by`

func scanLink(row pgx.Row) (Link, error) {
	var l Link
	err := row.Scan(&l.ID, &l.Object, &l.ObjectTitle, &l.ObjectKind, &l.Area, &l.Mode, &l.Expires, &l.HasPassword, &l.PasswordHash,
		&l.CreatedBy, &l.Creator, &l.Created, &l.Frozen, &l.FrozenAt, &l.Released, &l.Users, &l.ObjectOwner, &l.Parent, &l.History)
	if l.Expires.Equal(time.Unix(0, 0)) {
		l.Expires = time.Time{}
	}
	if l.FrozenAt.Equal(time.Unix(0, 0)) {
		l.FrozenAt = time.Time{}
	}
	return l, err
}

// NewLink is what a link is made with. Frozen is the page as the link shows it, rendered by the caller with only the
// Released embeddings; empty for anything but a page.
type NewLink struct {
	Mode         string
	Expires      time.Time
	PasswordHash string
	Released     []string
	Frozen       string
}

// CreateLink makes a share link on an object the actor manages, and returns it with its token, which is shown this once.
// Nothing private gets a link, and upload only fits a folder or collection of the files.
func (db *DB) CreateLink(ctx context.Context, objectID string, actor Actor, in NewLink) (Link, string, error) {
	o, err := db.Object(ctx, objectID, actor.ID)
	if err != nil {
		return Link{}, "", err
	}
	if private, err := isPrivate(ctx, db.pool, o.ID); err != nil || private {
		if err == nil {
			err = ErrPrivate
		}
		return Link{}, "", err
	}
	if err := db.mayDo(ctx, o, actor.ID, ActShare); err != nil {
		return Link{}, "", err
	}
	// A link never lends more than its maker holds (ADR-29): share alone does not make a link to edit. Held by the rights:
	// the mode of the place holds for whoever acts through the link (T-187).
	held, err := db.heldByRights(ctx, o.ID, actor.ID)
	if err != nil {
		return Link{}, "", err
	}
	lends := PresetActions(in.Mode)
	if in.Mode == LinkUpload {
		lends = []string{ActCreate}
	}
	for _, a := range lends {
		if !slices.Contains(held, a) {
			return Link{}, "", ErrNotAllowed
		}
	}
	switch in.Mode {
	case LinkRead:
		// Anyone reads a page frozen, or a file or folder of the files; a collection or folder of the documents is
		// shared with accounts only, to comment or edit.
		if o.Area == AreaDocs && !HasBlocks(o.Kind) {
			return Link{}, "", ErrLink
		}
	case LinkComment, LinkEdit:
	case LinkUpload:
		if o.Area != AreaFiles || (o.Kind != KindCollection && o.Kind != KindFolder) {
			return Link{}, "", ErrLink
		}
	default:
		return Link{}, "", ErrLink
	}
	if IsDivider(o.Kind) || (!in.Expires.IsZero() && !in.Expires.After(time.Now())) {
		return Link{}, "", ErrLink
	}
	token, hash, err := auth.NewToken()
	if err != nil {
		return Link{}, "", err
	}
	var expires *time.Time
	if !in.Expires.IsZero() {
		expires = &in.Expires
	}
	var frozen *string
	var frozenAt *time.Time
	if o.Kind == KindPage || o.Kind == KindNotes {
		now := time.Now()
		frozen, frozenAt = &in.Frozen, &now
	}
	linkID := id.New()
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO share_links (id, object, token, mode, password, expires, created_by, frozen, frozen_at, released)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, linkID, objectID, hash, in.Mode, in.PasswordHash, expires, actor.ID, frozen, frozenAt,
			nonNil(in.Released)); err != nil {
			return err
		}
		// The choice of its maker for whoever takes it (T-67): the whole history only from who manages the object, and
		// only while they still do when it is taken (laterReader).
		stored, choose, err := storedHistory(ctx, tx, objectID)
		if err != nil {
			return err
		}
		if choose {
			if _, err := tx.Exec(ctx, "UPDATE share_links SET history = $2 WHERE id = $1", linkID, stored); err != nil {
				return err
			}
		}
		// A link that shows the object widens who reads it (T-40): an agent restoring something into it compares it
		// with the moment of the deletion. One to upload shows nothing. Accounts begin to read it when they take the
		// link (UseLink, T-67); whoever reads it through a link without an account reads no versions.
		if in.Mode != LinkUpload {
			return markWidened(ctx, tx, []string{objectID})
		}
		return nil
	})
	if err != nil {
		return Link{}, "", err
	}
	l, err := db.link(ctx, linkID)
	return l, token, err
}

func (db *DB) link(ctx context.Context, linkID string) (Link, error) {
	l, err := scanLink(db.pool.QueryRow(ctx, `SELECT `+linkColumns+linkJoins+` WHERE l.id = $1`, linkID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Link{}, ErrNotFound
	}
	return l, err
}

// LinkByToken returns the live link of a token: one that is gone, has expired, lies on something in the trash or
// something private, or whose maker no longer manages its object looks like one that never was.
func (db *DB) LinkByToken(ctx context.Context, token string) (Link, error) {
	l, err := scanLink(db.pool.QueryRow(ctx, `SELECT `+linkColumns+linkJoins+` WHERE l.token = $1 AND (l.expires IS NULL OR l.expires > now())
		AND o.deleted_at IS NULL AND (object_decide(l.object, l.created_by, 'share', false, false)).allowed`, auth.HashToken(token)))
	if errors.Is(err, pgx.ErrNoRows) {
		return Link{}, ErrNotFound
	}
	if err != nil {
		return Link{}, err
	}
	if private, err := isPrivate(ctx, db.pool, l.Object); err != nil || private {
		return Link{}, ErrNotFound
	}
	return l, nil
}

// Links lists share links, newest first: of one object if objectID is set, else all. Administrators see every link;
// everyone else the links they made and those on objects they manage (ADR-29).
func (db *DB) Links(ctx context.Context, actor Actor, objectID string) ([]Link, error) {
	rows, err := db.pool.Query(ctx, `SELECT `+linkColumns+linkJoins+` WHERE ($2 = '' OR l.object = $2) AND o.deleted_at IS NULL
		AND ($3 OR l.created_by = $1 OR object_may(l.object, $1, 'share')) ORDER BY l.created DESC, l.id`, actor.ID, objectID, actor.Admin)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Link, error) { return scanLink(row) })
}

// mayChangeLink tells whether the actor may revoke or renew a link: whoever made it, whoever manages its object, and
// administrators.
func (db *DB) mayChangeLink(ctx context.Context, linkID string, actor Actor) (Link, error) {
	l, err := db.link(ctx, linkID)
	if err != nil {
		return Link{}, err
	}
	// Agents never make or revoke links (ADR-36).
	if err := noAgent(ctx); err != nil {
		return Link{}, err
	}
	if actor.Admin || l.CreatedBy == actor.ID {
		return l, nil
	}
	held, err := db.ActionsOf(ctx, l.Object, actor.ID)
	if err != nil {
		return Link{}, err
	}
	if !slices.Contains(held, ActShare) {
		if !slices.Contains(held, ActRead) {
			return Link{}, ErrNotFound
		}
		return Link{}, ErrNotAllowed
	}
	return l, nil
}

// RevokeLink ends a link for good: it answers like one that never was, and whoever opened it to comment or edit loses
// that role.
func (db *DB) RevokeLink(ctx context.Context, linkID string, actor Actor) (Link, error) {
	l, err := db.mayChangeLink(ctx, linkID, actor)
	if err != nil {
		return Link{}, err
	}
	_, err = db.pool.Exec(ctx, "DELETE FROM share_links WHERE id = $1", linkID)
	return l, err
}

// RenewLink freezes a page of a link again, as it is now, with the embeddings released now. Only who manages it does.
func (db *DB) RenewLink(ctx context.Context, linkID string, actor Actor, frozen string, released []string) error {
	l, err := db.mayChangeLink(ctx, linkID, actor)
	if err != nil {
		return err
	}
	if l.ObjectKind != KindPage && l.ObjectKind != KindNotes {
		return ErrLink
	}
	_, err = db.pool.Exec(ctx, "UPDATE share_links SET frozen = $2, frozen_at = now(), released = $3 WHERE id = $1", linkID, frozen, nonNil(released))
	return err
}

// SetLinkHistory changes the choice a link keeps for whoever takes it from now on (T-91): give the old versions (true),
// give none (false), or nil to take the choice back, so the setting of the tenant holds. No narrows and comes from
// whoever may change the link; yes only from who manages its object (the one that sees all of it), and taking the
// choice back, which may widen to what the tenant sets, from who manages it or an administrator. Whoever took the link
// already keeps what they were given. It returns the link, for the log.
func (db *DB) SetLinkHistory(ctx context.Context, linkID string, actor Actor, history *bool) (Link, error) {
	l, err := db.mayChangeLink(ctx, linkID, actor)
	if err != nil {
		return Link{}, err
	}
	if history == nil || *history {
		manages, err := db.May(ctx, l.Object, actor.ID, ActManage)
		if err != nil {
			return Link{}, err
		}
		if !manages && (history != nil || !actor.Admin) {
			return Link{}, ErrNotAllowed
		}
	}
	_, err = db.pool.Exec(ctx, "UPDATE share_links SET history = $2 WHERE id = $1", linkID, history)
	return l, err
}

// UseLink gives an account the role of a link to comment or edit, from now on and as long as the link lives. Taking it
// is when the account begins to read through it (T-67), not the making of the link. It is settled under the lock of
// the rights, so a change of rights at the same moment and the link taken see each other (found beside T-85).
func (db *DB) UseLink(ctx context.Context, linkID, accountID string) error {
	unlock, err := db.rights.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if err := lockRights(ctx, tx); err != nil {
			return err
		}
		var object string
		err := tx.QueryRow(ctx, `SELECT l.object FROM share_links l WHERE l.id = $1 AND l.mode IN ('comment', 'edit')
			AND NOT EXISTS (SELECT 1 FROM share_link_users u WHERE u.link = l.id AND u.account = $2)`, linkID, accountID).Scan(&object)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		values, err := noHistory(ctx, tx)
		if err != nil {
			return err
		}
		return readerChange(ctx, tx, accountID, []string{object}, false, values, func() error {
			_, err := tx.Exec(ctx, "INSERT INTO share_link_users (link, account) VALUES ($1, $2) ON CONFLICT DO NOTHING", linkID, accountID)
			return err
		})
	})
}

// passLife is how long a browser that gave the password of a link may read it.
const passLife = 24 * time.Hour

// GivePass records that a browser gave the right password of a link, and returns the value of its cookie.
func (db *DB) GivePass(ctx context.Context, linkID string) (string, error) {
	value, hash, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	if _, err := db.pool.Exec(ctx, "DELETE FROM share_link_passes WHERE expires < now()"); err != nil {
		return "", err
	}
	_, err = db.pool.Exec(ctx, "INSERT INTO share_link_passes (pass, link, expires) VALUES ($1, $2, $3)", hash, linkID, time.Now().Add(passLife))
	return value, err
}

// HasPass tells whether the value of a cookie lets a browser read a link with a password.
func (db *DB) HasPass(ctx context.Context, linkID, value string) bool {
	if value == "" {
		return false
	}
	var ok bool
	err := db.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM share_link_passes WHERE pass = $1 AND link = $2 AND expires > now())",
		auth.HashToken(value), linkID).Scan(&ok)
	return err == nil && ok
}

// Below tells whether an object lies at or below another one, outside the trash, and whether the maker of a link sees it
// now: what a link to a folder may reach. A link never shows more than its maker sees, checked for each object (ADR-29),
// so a folder below that breaks the inheritance and shuts the maker out stays out of the link.
func (db *DB) Below(ctx context.Context, objectID, top, maker string) bool {
	var ok bool
	err := db.pool.QueryRow(ctx, `WITH RECURSIVE up AS (
			SELECT id, parent, deleted_at FROM objects WHERE id = $1
			UNION ALL SELECT p.id, p.parent, p.deleted_at FROM objects p JOIN up ON p.id = up.parent WHERE up.id <> $2
		)
		SELECT EXISTS (SELECT 1 FROM up WHERE id = $2) AND NOT EXISTS (SELECT 1 FROM up WHERE deleted_at IS NOT NULL)
			AND (object_decide($1, $3, 'read', false, false)).allowed`, objectID, top, maker).Scan(&ok)
	return err == nil && ok
}

// Shared is an object as a link shows it.
type Shared struct {
	ID, Title, Kind string
	Size            int64
	Changed         time.Time
}

// SharedFiles lists the folders and files directly inside a folder of a link, by name, for whoever holds the link: those
// the maker of the link sees now. The caller has checked that the folder lies below the object of the link.
func (db *DB) SharedFiles(ctx context.Context, folderID, maker string) ([]Shared, error) {
	rows, err := db.pool.Query(ctx, `SELECT o.id, o.title, o.kind, coalesce((SELECT v.size FROM file_versions v WHERE v.file = o.id
			ORDER BY v.number DESC LIMIT 1), 0), o.changed
		FROM objects o WHERE o.parent = $1 AND `+alive+` AND o.kind IN ('folder', 'file') AND (object_decide(o.id, $2, 'read', false, false)).allowed
		ORDER BY o.kind = 'file', lower(o.title), o.id`, folderID, maker)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Shared, error) {
		var s Shared
		err := row.Scan(&s.ID, &s.Title, &s.Kind, &s.Size, &s.Changed)
		return s, err
	})
}

// SharedFile returns the current version of a file for whoever holds a link to it or to a folder above it: the caller
// has checked that.
func (db *DB) SharedFile(ctx context.Context, fileID string) (FileVersion, error) {
	var v FileVersion
	err := db.pool.QueryRow(ctx, `SELECT v.number, v.blob, v.size, v.name, v.content_type FROM file_versions v JOIN objects o ON o.id = v.file
		WHERE v.file = $1 AND o.kind = 'file' AND o.deleted_at IS NULL ORDER BY v.number DESC LIMIT 1`, fileID).
		Scan(&v.Number, &v.Blob, &v.Size, &v.Name, &v.ContentType)
	if errors.Is(err, pgx.ErrNoRows) {
		return FileVersion{}, ErrNotFound
	}
	return v, err
}

// SharedAttachment returns an attachment of a page for a link that shows the page frozen. The caller has checked that
// the maker of the link sees the page now (Below) and that the frozen page shows the attachment. The maker must see the
// attachment too, by their horizon on its page (T-67): a frozen page of another page that only shows its address gives
// nothing its maker does not see.
func (db *DB) SharedAttachment(ctx context.Context, pageID, attachmentID, maker string) (Attachment, error) {
	return scanAttachment(db.pool.QueryRow(ctx, `SELECT `+attachmentColumns+` FROM attachments a WHERE page = $1 AND id = $3 AND `+attachmentSeen2,
		pageID, maker, attachmentID))
}

// SettleUpload ends an upload whose size was only known as an upper bound when it began, such as one through a link: it
// now has exactly n bytes, all received.
func (db *DB) SettleUpload(ctx context.Context, uploadID, viewer string, n int64) error {
	tag, err := db.pool.Exec(ctx, "UPDATE uploads SET size = $3, received = $3, touched = now() WHERE id = $1 AND owner = $2 AND $3 <= size AND $3 >= 0",
		uploadID, viewer, n)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrUpload
	}
	return err
}
