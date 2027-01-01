// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// Files (ADR-28): a file is an object of the area Files with its versions; each version names a blob of the content
// store by its SHA-256. The roots of the view Files are collections too (addendum of 2026-11-17): the folder of the
// tenant, one folder per user and collections. Who sees and changes what follows ADR-29: a user's folder is private, the
// folder of the tenant grants read to the whole tenant and edit to its group of writers.

// Roles of the roots of the view Files.
const (
	RootTenant     = "tenant"
	RootUser       = "user"
	RootCollection = "collection"
)

// Titles the roots get when they are made; their owner may rename them.
const (
	TenantFolder = "Company"
	MyFiles      = "My files"
)

// Errors of files a caller can tell apart.
var (
	ErrFileName = errors.New("a file name is not . or .., and has 1 to 200 characters without / \\ or control characters")
	ErrTooLarge = errors.New("the file is larger than allowed")
	ErrQuota    = errors.New("the quota does not leave room for this")
	ErrUpload   = errors.New("this upload is not complete or does not match")
	ErrNotFile  = errors.New("this is not a file")
	// ErrNoLink is a space the viewer sees without files of its own, or with files the viewer does not see.
	ErrNoLink = errors.New("this space names no files you see")
)

// Limits are the sizes the files may have, in bytes; 0 means no limit. The tenant limit covers all files, versions and
// attachments of the tenant; the others are defaults for roots that have no quota of their own.
type Limits struct {
	MaxFile    int64
	Tenant     int64
	User       int64
	Collection int64
}

// SetLimits sets the limits for files. Without it nothing is limited.
func (db *DB) SetLimits(l Limits) { db.limits = l }

// Root is a root of the view Files.
type Root struct {
	Object
	Role string
	// Writers is the group that writes in the folder of the tenant.
	Writers string
	// Quota is the quota of its own, -1 for none.
	Quota int64
	// Limit is the quota that holds: its own, else the default of its role, 0 for none.
	Limit int64
	// Used is what its files take, every version and every running upload counted.
	Used int64
}

// FileInfo is a file as a list shows it: the object and its current version.
type FileInfo struct {
	Object
	Size        int64
	ContentType string
	Versions    int
	Blob        string
	ChangedBy   string
}

// FileVersion is one version of a file.
type FileVersion struct {
	Number      int
	Blob        string
	Size        int64
	Name        string
	ContentType string
	Author      string
	AuthorName  string
	At          time.Time
	// Wider marks a version an agent uploaded with the content of a file it read, to where more may read it (T-40),
	// until a person checks it.
	Wider bool
}

// CleanFileName checks a name a file is given and returns it trimmed. It is a label only: no name ever becomes a path in
// the store (package store), but it does become one on a share and in an export, so what no file system takes is refused.
func CleanFileName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := len([]rune(name)); n < 1 || n > 200 || name == "." || name == ".." {
		return "", ErrFileName
	}
	for _, r := range name {
		if r == '/' || r == '\\' || r == 0 || unicode.IsControl(r) {
			return "", ErrFileName
		}
	}
	return name, nil
}

// --- Roots

// rootOf returns the object at the top an object belongs to, seen by anyone: for quotas, not for showing.
func rootOf(ctx context.Context, q execer, objectID string) (string, error) {
	var root string
	err := q.QueryRow(ctx, `WITH RECURSIVE up AS (
			SELECT id, parent, 0 AS depth FROM objects WHERE id = $1
			UNION ALL SELECT p.id, p.parent, up.depth + 1 FROM objects p JOIN up ON p.id = up.parent WHERE up.depth < 100
		) SELECT id FROM up WHERE parent IS NULL`, objectID).Scan(&root)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return root, err
}

// EnsureRoots makes the folder of the user, and the folder of the tenant when an administrator comes first: its owner
// may change everything in it, so it must not be someone else. adminGroup becomes the group that writes there.
func (db *DB) EnsureRoots(ctx context.Context, user account.User, admin bool, adminGroup string) error {
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		// One at a time, so two first requests do not make two folders.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockRoots); err != nil {
			return err
		}
		var mine bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM file_roots WHERE role = 'user' AND account = $1)", user.ID).Scan(&mine); err != nil {
			return err
		}
		if !mine {
			o, err := insertObject(ctx, tx, Object{Kind: KindCollection, Title: MyFiles, Owner: user.ID, Private: true, Area: AreaFiles})
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "INSERT INTO file_roots (object, role, account) VALUES ($1, 'user', $2)", o.ID, user.ID); err != nil {
				return err
			}
		}
		if !admin {
			return nil
		}
		var tenant bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM file_roots WHERE role = 'tenant')").Scan(&tenant); err != nil {
			return err
		}
		if tenant {
			return nil
		}
		o, err := insertObject(ctx, tx, Object{Kind: KindCollection, Title: TenantFolder, Owner: user.ID, Access: RoleRead, Area: AreaFiles})
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO file_roots (object, role) VALUES ($1, 'tenant')", o.ID); err != nil {
			return err
		}
		return setWriters(ctx, tx, o.ID, adminGroup, user.ID)
	})
}

// Locks taken with pg_advisory_xact_lock: any numbers, the same for every instance.
const (
	lockRoots = 7272823
	lockQuota = 7272824
	// lockBlobs is taken shared by whoever adds a reference to a blob, and alone by the cleaning of the store, so a blob
	// is never removed between being found in the store and being referred to.
	lockBlobs = 7272825
	// lockAdmins serializes taking back administrators, so the check that one remains sees what the other did.
	lockAdmins = 7272826
)

const rootColumns = `, r.role, ` + writersOf + `, coalesce(r.quota, -1)`

// writersOf names the groups that edit in a root, for the folder of the tenant.
const writersOf = `coalesce((SELECT string_agg(gr.name, ', ' ORDER BY gr.name) FROM grants g JOIN groups gr ON gr.id = g.who
	WHERE g.object = r.object AND g.kind = 'group' AND g.action = 'write' AND g.value = 'allow'), '')`

func (db *DB) scanRoot(row pgx.Row) (Root, error) {
	var r Root
	o := &r.Object
	err := row.Scan(append(fields(o), &r.Role, &r.Writers, &r.Quota)...)
	return r, err
}

// limitOf is the quota that holds for a root: its own, else the default of its role.
func (db *DB) limitOf(role string, quota int64) int64 {
	if quota >= 0 {
		return quota
	}
	switch role {
	case RootUser:
		return db.limits.User
	case RootCollection:
		return db.limits.Collection
	}
	return 0
}

// FileRoots returns the roots of the view Files the viewer sees: the folder of the tenant, their own folder, then the
// collections, each with what it uses.
func (db *DB) FileRoots(ctx context.Context, viewer string) ([]Root, error) {
	return db.fileRoots(ctx, viewer, notArchived)
}

// ArchivedFileRoots returns the archived collections of the view Files the viewer sees (T-34), for when the archive is
// shown.
func (db *DB) ArchivedFileRoots(ctx context.Context, viewer string) ([]Root, error) {
	return db.fileRoots(ctx, viewer, `o.archived IS NOT NULL`)
}

func (db *DB) fileRoots(ctx context.Context, viewer, archive string) ([]Root, error) {
	rows, err := db.pool.Query(ctx, `SELECT `+columns+rootColumns+` FROM objects o JOIN file_roots r ON r.object = o.id
		WHERE `+alive+` AND `+archive+` AND `+visible+`
		ORDER BY CASE r.role WHEN 'tenant' THEN 0 WHEN 'user' THEN 1 ELSE 2 END, o.position, o.created`, viewer)
	if err != nil {
		return nil, err
	}
	roots, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Root, error) { return db.scanRoot(row) })
	if err != nil {
		return nil, err
	}
	for i := range roots {
		roots[i].Limit = db.limitOf(roots[i].Role, roots[i].Quota)
		if roots[i].Used, err = used(ctx, db.pool, roots[i].ID); err != nil {
			return nil, err
		}
	}
	return roots, nil
}

// FileRoot returns a root the viewer sees.
func (db *DB) FileRoot(ctx context.Context, rootID, viewer string) (Root, error) {
	r, err := db.scanRoot(db.pool.QueryRow(ctx, `SELECT `+columns+rootColumns+` FROM objects o JOIN file_roots r ON r.object = o.id
		WHERE o.id = $2 AND `+alive+` AND `+visible, viewer, rootID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Root{}, ErrNotFound
	}
	if err != nil {
		return Root{}, err
	}
	r.Limit = db.limitOf(r.Role, r.Quota)
	r.Used, err = used(ctx, db.pool, r.ID)
	return r, err
}

// CreateFileCollection makes a collection among the roots of the view Files, owned by whoever makes it and theirs alone
// until they share it, as a new collection of the documents is (ADR-29, 2026-11-19). Like one there, only an
// administrator or a holder of the role to create spaces makes it.
func (db *DB) CreateFileCollection(ctx context.Context, owner account.User, title string) (Object, error) {
	// A collection among the roots stands at the top: a space (B-3).
	if err := maySpace(ctx, owner.ID); err != nil {
		return Object{}, err
	}
	var made Object
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		var err error
		made, err = insertObject(ctx, tx, Object{Kind: KindCollection, Title: title, Owner: owner.ID, Area: AreaFiles})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO file_roots (object, role) VALUES ($1, 'collection')", made.ID)
		return err
	})
	return made, err
}

// SetQuota sets the quota of a root in bytes, -1 for none of its own. Only administrators set quotas; the caller checks.
func (db *DB) SetQuota(ctx context.Context, rootID string, quota int64) error {
	if quota < -1 {
		return ErrQuota
	}
	tag, err := db.pool.Exec(ctx, "UPDATE file_roots SET quota = CASE WHEN $2::bigint < 0 THEN NULL ELSE $2::bigint END WHERE object = $1", rootID, quota)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return err
}

// SetWriters names the group that writes in the folder of the tenant: it gets the role edit there, and the groups that
// had it before lose it. A name that is no group yet becomes a group taken over from the sign-in. Only administrators
// do; the caller checks.
func (db *DB) SetWriters(ctx context.Context, group string) error {
	group = strings.TrimSpace(group)
	if len(group) > 200 {
		return ErrPlace
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		var root string
		err := tx.QueryRow(ctx, "SELECT object FROM file_roots WHERE role = 'tenant'").Scan(&root)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return setWriters(ctx, tx, root, group, "")
	})
}

// setWriters makes one group the writers of a root, or none with an empty name.
func setWriters(ctx context.Context, tx pgx.Tx, root, group, by string) error {
	if _, err := tx.Exec(ctx, "DELETE FROM grants g WHERE g.object = $1 AND g.kind = 'group' AND entries_preset(g.object, 'group', g.who) = 'edit'", root); err != nil {
		return err
	}
	if group == "" {
		return nil
	}
	groupID, err := groupNamed(ctx, tx, group)
	if err != nil {
		return err
	}
	return setGrant(ctx, tx, root, ToGroup, groupID, RoleEdit, by)
}

// isFileRoot tells whether an object is a root of the view Files.
func isFileRoot(ctx context.Context, q execer, objectID string) (bool, error) {
	var root bool
	err := q.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM file_roots WHERE object = $1)", objectID).Scan(&root)
	return root, err
}

// isFixedRoot tells whether an object is the folder of the tenant or of a user: those are never deleted or moved.
func isFixedRoot(ctx context.Context, q execer, objectID string) (bool, error) {
	var fixed bool
	err := q.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM file_roots WHERE object = $1 AND role IN ('tenant', 'user'))", objectID).Scan(&fixed)
	return fixed, err
}

// --- Spaces and their files

// LinkSpaceFiles names a root of the view Files as the files of a collection of the documents ("files of this space"),
// or takes the link away with rootID empty. The viewer must own the collection and see the root.
func (db *DB) LinkSpaceFiles(ctx context.Context, spaceID, viewer, rootID string) error {
	space, err := db.Object(ctx, spaceID, viewer)
	if err != nil {
		return err
	}
	if space.Kind != KindCollection || space.Area != AreaDocs {
		return ErrPlace
	}
	if space.Owner != viewer {
		return ErrNotAllowed
	}
	if rootID != "" {
		if _, err := db.FileRoot(ctx, rootID, viewer); err != nil {
			return err
		}
	}
	// The files of a reviewed space hold its mode: an agent may not change which they are (the database refuses it too),
	// and a person changes it under the lock of the mode, as a switch of it.
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockReviewed); err != nil {
			return err
		}
		if requestAgent(ctx) {
			var held bool
			if err := tx.QueryRow(ctx, `SELECT object_reviewed($1) OR EXISTS (
					SELECT 1 FROM space_files WHERE space = $1 AND object_reviewed(root))`, spaceID).Scan(&held); err != nil {
				return err
			}
			if held {
				return ErrReviewed
			}
		}
		if rootID == "" {
			_, err := tx.Exec(ctx, "DELETE FROM space_files WHERE space = $1", spaceID)
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO space_files (space, root) VALUES ($1, $2)
			ON CONFLICT (tenant, space) DO UPDATE SET root = EXCLUDED.root`, spaceID, rootID)
		return err
	})
}

// SpaceFiles returns the root linked to a collection of the documents: ErrNotFound if the viewer does not see the
// collection, ErrNoLink if it names no root the viewer sees.
func (db *DB) SpaceFiles(ctx context.Context, spaceID, viewer string) (Root, error) {
	if _, err := db.Object(ctx, spaceID, viewer); err != nil {
		return Root{}, err
	}
	var rootID string
	err := db.pool.QueryRow(ctx, "SELECT root FROM space_files WHERE space = $1", spaceID).Scan(&rootID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Root{}, ErrNoLink
	}
	if err != nil {
		return Root{}, err
	}
	r, err := db.FileRoot(ctx, rootID, viewer)
	if errors.Is(err, ErrNotFound) {
		return Root{}, ErrNoLink
	}
	return r, err
}

// --- Quotas

// used is what the files below a root take: every version of every file, the trash included, the declared size of
// every upload into it that runs, and the bytes of every file or version an agent proposed there while it waits (M13,
// T-124): an upload that ends as a proposal leaves uploads and enters proposals in one transaction, so the count never
// loses it. One statement reads them all, so it sees the bytes on one side or the other, never on neither.
func used(ctx context.Context, q execer, rootID string) (int64, error) {
	var n int64
	err := q.QueryRow(ctx, `WITH RECURSIVE down AS (
			SELECT id FROM objects WHERE id = $1
			UNION ALL SELECT c.id FROM objects c JOIN down ON c.parent = down.id
		) SELECT coalesce((SELECT sum(v.size) FROM file_versions v WHERE v.file IN (SELECT id FROM down)), 0)
			+ coalesce((SELECT sum(u.size) FROM uploads u WHERE u.root = $1), 0)
			+ coalesce((SELECT sum(p.size) FROM proposals p WHERE p.object IN (SELECT id FROM down)), 0)`, rootID).Scan(&n)
	return n, err
}

// filesBelow is what used counts of an object and everything below it, the uploads aside, which count for their root:
// what a move takes into another root (T-172).
func filesBelow(ctx context.Context, q execer, objectID string) (int64, error) {
	var n int64
	err := q.QueryRow(ctx, `WITH RECURSIVE down AS (
			SELECT id FROM objects WHERE id = $1
			UNION ALL SELECT c.id FROM objects c JOIN down ON c.parent = down.id
		) SELECT coalesce((SELECT sum(v.size) FROM file_versions v WHERE v.file IN (SELECT id FROM down)), 0)
			+ coalesce((SELECT sum(p.size) FROM proposals p WHERE p.object IN (SELECT id FROM down)), 0)`, objectID).Scan(&n)
	return n, err
}

// Room is what a root of the view Files still takes: by its own quota, the limit of the tenant and the storage its
// hoster allows, whichever leaves the least, with Total the limit that binds; versions count, as they do for an upload.
// Limited is false when nothing limits it (ADR-30, 2026-11-20: told to the client of Samba).
type Room struct {
	Free, Total int64
	Limited     bool
}

// RootRoom returns the room of a root of the view Files, for the companion of Samba: no viewer, the caller is the share.
func (db *DB) RootRoom(ctx context.Context, rootID string) (Room, error) {
	var room Room
	consider := func(limit, used int64) {
		free := max(0, limit-used)
		if !room.Limited || free < room.Free {
			room = Room{Free: free, Total: max(limit, free), Limited: true}
		}
	}
	var role string
	var quota int64
	err := db.pool.QueryRow(ctx, "SELECT role, coalesce(quota, -1) FROM file_roots WHERE object = $1", rootID).Scan(&role, &quota)
	if errors.Is(err, pgx.ErrNoRows) {
		return Room{}, ErrNotFound
	}
	if err != nil {
		return Room{}, err
	}
	if limit := db.limitOf(role, quota); limit > 0 {
		n, err := used(ctx, db.pool, rootID)
		if err != nil {
			return Room{}, err
		}
		consider(limit, n)
	}
	if db.limits.Tenant > 0 {
		n, err := tenantUsed(ctx, db.pool)
		if err != nil {
			return Room{}, err
		}
		consider(db.limits.Tenant, n)
	}
	var allowed *int64
	var storage int64
	if err := db.pool.QueryRow(ctx, `SELECT (SELECT max_storage FROM tenants WHERE id = current_setting('underdoc.tenant', true)), `+storageUsed).
		Scan(&allowed, &storage); err != nil {
		return Room{}, err
	}
	if allowed != nil {
		consider(*allowed, storage)
	}
	return room, nil
}

// tenantUsed is what all files, versions, attachments, running uploads, versions of web tools and the proposed files,
// versions and attachments that wait (M13, T-124) of the tenant take.
func tenantUsed(ctx context.Context, q execer) (int64, error) {
	var n int64
	err := q.QueryRow(ctx, `SELECT coalesce((SELECT sum(size) FROM file_versions), 0) + coalesce((SELECT sum(size) FROM attachments), 0)
		+ coalesce((SELECT sum(size) FROM uploads), 0) + coalesce((SELECT sum(size) FROM web_tool_versions), 0)
		+ coalesce((SELECT sum(size) FROM proposals), 0)`).Scan(&n)
	return n, err
}

// checkRoom tells whether size more bytes fit below a root (empty for an attachment) and into the tenant. It must run in
// a transaction holding lockQuota, so two checks never both see the same room.
func (db *DB) checkRoom(ctx context.Context, tx pgx.Tx, rootID string, size int64) error {
	if db.limits.MaxFile > 0 && size > db.limits.MaxFile {
		return ErrTooLarge
	}
	if err := db.checkRootRoom(ctx, tx, rootID, size); err != nil {
		return err
	}
	// The storage limit the hoster set for the tenant counts pages and files together (ADR-23).
	if err := roomForBytes(ctx, tx, size); err != nil {
		return err
	}
	if db.limits.Tenant > 0 {
		n, err := tenantUsed(ctx, tx)
		if err != nil {
			return err
		}
		if n+size > db.limits.Tenant {
			return ErrQuota
		}
	}
	return nil
}

// withinQuota fails with ErrQuota when what stands in the tenant, as written so far in a transaction, passes the limit
// of its hoster or of the instance: the check of the web tools, which lie in no root of the files. It must run in a
// transaction holding lockQuota.
func (db *DB) withinQuota(ctx context.Context, tx pgx.Tx) error {
	if err := withinStorage(ctx, tx); err != nil {
		return err
	}
	if db.limits.Tenant > 0 {
		n, err := tenantUsed(ctx, tx)
		if err != nil {
			return err
		}
		if n > db.limits.Tenant {
			return ErrQuota
		}
	}
	return nil
}

// checkRootRoom tells whether size more bytes fit below a root; an empty root has room for anything.
func (db *DB) checkRootRoom(ctx context.Context, tx pgx.Tx, rootID string, size int64) error {
	if rootID == "" {
		return nil
	}
	var role string
	var quota int64
	err := tx.QueryRow(ctx, "SELECT role, coalesce(quota, -1) FROM file_roots WHERE object = $1", rootID).Scan(&role, &quota)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	limit := db.limitOf(role, quota)
	if limit <= 0 {
		return nil
	}
	n, err := used(ctx, tx, rootID)
	if err != nil {
		return err
	}
	if n+size > limit {
		return ErrQuota
	}
	return nil
}

// --- Uploads

// Upload is an upload in chunks.
type Upload struct {
	ID       string
	Owner    string
	Parent   string
	File     string
	Page     string
	Root     string
	Name     string
	Size     int64
	Received int64
	Touched  time.Time
	// ViaLink tells that the upload goes through a one-time link an agent asked for (ADR-34).
	ViaLink bool
}

// UploadTarget says where an upload goes: a new file into a folder or collection of the view Files (Parent), a new
// version of a file (File), or an attachment of a page (Page). Exactly one is set.
type UploadTarget struct {
	Parent, File, Page string
}

func newUploadID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("db: no randomness: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// StartUpload begins an upload of size bytes under name. The viewer must be allowed to change where it goes, and the
// declared size must fit the limits now: it counts against them until the upload ends. An agent's upload into a reviewed
// place begins as any other and ends as a proposal (FinishUpload, T-124). A new version of a file needs no name: the
// file keeps its own, and the upload takes that (B-59).
func (db *DB) StartUpload(ctx context.Context, viewer string, target UploadTarget, name string, size int64) (Upload, error) {
	may := db.mayDo
	if requestAgent(ctx) {
		may = db.mayDecide
	}
	ownName := target.File != "" && strings.TrimSpace(name) == ""
	var err error
	if !ownName {
		if name, err = CleanFileName(name); err != nil {
			return Upload{}, err
		}
	}
	if size < 0 {
		return Upload{}, ErrUpload
	}
	set := 0
	for _, s := range []string{target.Parent, target.File, target.Page} {
		if s != "" {
			set++
		}
	}
	if set != 1 {
		return Upload{}, ErrPlace
	}
	u := Upload{Owner: viewer, Parent: target.Parent, File: target.File, Page: target.Page, Size: size}
	switch {
	case target.Parent != "":
		p, err := db.Object(ctx, target.Parent, viewer)
		if err != nil {
			return Upload{}, err
		}
		if p.Area != AreaFiles || (p.Kind != KindCollection && p.Kind != KindFolder) {
			return Upload{}, ErrPlace
		}
		if err := may(ctx, p, viewer, ActCreate); err != nil {
			return Upload{}, err
		}
	case target.File != "":
		f, err := db.Object(ctx, target.File, viewer)
		if err != nil {
			return Upload{}, err
		}
		if f.Kind != KindFile {
			return Upload{}, ErrNotFile
		}
		if err := may(ctx, f, viewer, ActWrite); err != nil {
			return Upload{}, err
		}
		if ownName {
			// The name the file has: it was checked when the file got it.
			name = f.Title
		}
	default:
		p, err := db.page(ctx, target.Page, viewer)
		if err != nil {
			return Upload{}, err
		}
		if err := may(ctx, p, viewer, ActWrite); err != nil {
			return Upload{}, err
		}
	}
	u.Name = name
	if target.Page == "" {
		if u.Root, err = rootOf(ctx, db.pool, target.Parent+target.File); err != nil {
			return Upload{}, err
		}
	}
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockQuota); err != nil {
			return err
		}
		if err := db.checkRoom(ctx, tx, u.Root, size); err != nil {
			return err
		}
		u.ID = newUploadID()
		return tx.QueryRow(ctx, `INSERT INTO uploads (id, owner, parent, file, page, root, name, size)
			VALUES ($1, $2, nullif($3, ''), nullif($4, ''), nullif($5, ''), nullif($6, ''), $7, $8) RETURNING touched`,
			u.ID, viewer, u.Parent, u.File, u.Page, u.Root, name, size).Scan(&u.Touched)
	})
	return u, err
}

// GetUpload returns an upload of the viewer; the uploads of others are not found.
func (db *DB) GetUpload(ctx context.Context, uploadID, viewer string) (Upload, error) {
	var u Upload
	err := db.pool.QueryRow(ctx, `SELECT id, owner, coalesce(parent, ''), coalesce(file, ''), coalesce(page, ''), coalesce(root, ''),
			name, size, received, touched, link_hash IS NOT NULL FROM uploads WHERE id = $1 AND owner = $2`, uploadID, viewer).
		Scan(&u.ID, &u.Owner, &u.Parent, &u.File, &u.Page, &u.Root, &u.Name, &u.Size, &u.Received, &u.Touched, &u.ViaLink)
	if errors.Is(err, pgx.ErrNoRows) {
		return Upload{}, ErrNotFound
	}
	return u, err
}

// Received records that an upload has its first n bytes. It only grows from the offset the caller wrote at.
func (db *DB) Received(ctx context.Context, uploadID, viewer string, from, n int64) error {
	tag, err := db.pool.Exec(ctx, "UPDATE uploads SET received = $4, touched = now() WHERE id = $1 AND owner = $2 AND received = $3 AND $4 <= size",
		uploadID, viewer, from, n)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrUpload
	}
	return err
}

// CancelUpload ends an upload without a file; the caller removes its data from the store.
func (db *DB) CancelUpload(ctx context.Context, uploadID, viewer string) error {
	tag, err := db.pool.Exec(ctx, "DELETE FROM uploads WHERE id = $1 AND owner = $2", uploadID, viewer)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return err
}

// ExpireUploads ends uploads that got nothing since before, and calls remove for each so its data leaves the store.
func (db *DB) ExpireUploads(ctx context.Context, before time.Time, remove func(id string) error) (int, error) {
	rows, err := db.pool.Query(ctx, "DELETE FROM uploads WHERE touched < $1 RETURNING id", before)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := remove(id); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

// Finished is what a finished upload became: a file, with the version it now has, or an attachment of a page.
type Finished struct {
	File       Object
	Version    int
	Page       string
	Attachment string
	// Unmarked is why an upload of an agent could not be compared with what it read (T-40): it went unmarked, as the
	// mark is a hint, not a guard. For the log.
	Unmarked error
}

// FinishUpload turns a complete upload into a file, a new version or an attachment, in one transaction. sha and size are
// those of the data received, contentType what the content shows itself to be; adopt moves the data into the store and
// runs inside the transaction, so the cleaning of the store never sees the blob without its reference. A new file with
// the name of a file already in its folder, ignoring case, becomes a new version of that file.
func (db *DB) FinishUpload(ctx context.Context, uploadID, viewer, sha string, size int64, contentType string, adopt func() error) (Finished, error) {
	return db.finishUpload(ctx, uploadID, viewer, sha, size, contentType, adopt, false)
}

// FinishUploadAsNew is FinishUpload for an upload that only adds, such as one through a link to upload only (ADR-29): it
// never becomes a version of what is there. The new file takes the name of the upload, or with " (2)" and up before its
// extension, whichever nothing in the folder has at that moment; the folder is locked while the name is chosen and the
// file made, so no other upload into it takes the same name in between.
func (db *DB) FinishUploadAsNew(ctx context.Context, uploadID, viewer, sha string, size int64, contentType string, adopt func() error) (Finished, error) {
	return db.finishUpload(ctx, uploadID, viewer, sha, size, contentType, adopt, true)
}

// finishUpload goes again where a file of the name came up while the share was asked (B-80): nothing of the upload was
// taken then.
func (db *DB) finishUpload(ctx context.Context, uploadID, viewer, sha string, size int64, contentType string, adopt func() error, asNew bool) (Finished, error) {
	for range 3 {
		done, err := db.finishOnce(ctx, uploadID, viewer, sha, size, contentType, adopt, asNew)
		if !errors.Is(err, errNotAsked) {
			return done, err
		}
	}
	return Finished{}, ErrTryAgain
}

func (db *DB) finishOnce(ctx context.Context, uploadID, viewer, sha string, size int64, contentType string, adopt func() error, asNew bool) (Finished, error) {
	u, err := db.GetUpload(ctx, uploadID, viewer)
	if err != nil {
		return Finished{}, err
	}
	if u.Received != u.Size || size != u.Size {
		return Finished{}, ErrUpload
	}
	// An upload by an agent: through its request, or through a one-time link it asked for (ADR-34).
	byAgent := requestAgent(ctx) || u.ViaLink
	// Rights are checked again: they may have changed while the data came. For an agent only its rights: whether the
	// upload waits as a proposal in a reviewed place is decided below (T-124).
	may := db.mayDo
	if byAgent {
		may = db.mayDecide
	}
	var target Object
	switch {
	case u.Parent != "":
		if target, err = db.Object(ctx, u.Parent, viewer); err == nil {
			err = may(ctx, target, viewer, ActCreate)
		}
	case u.File != "":
		if target, err = db.Object(ctx, u.File, viewer); err == nil {
			err = may(ctx, target, viewer, ActWrite)
		}
		if err == nil {
			err = db.guardFile(ctx, target)
		}
	default:
		if target, err = db.page(ctx, u.Page, viewer); err == nil {
			err = may(ctx, target, viewer, ActWrite)
		}
	}
	if err != nil {
		return Finished{}, err
	}
	var done Finished
	var proposed *Proposed
	var checks uploadChecks
	if u.Parent != "" && !asNew {
		if checks, err = db.askShare(ctx, u.Parent, u.Name); err != nil {
			return Finished{}, err
		}
	}
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockBlobs); err != nil {
			return err
		}
		// An upload of an agent into a reviewed place waits as a proposal (T-124). Through a one-time link it is the
		// agent's too: the handler of the link carries the agent as the one who signed in (u.ViaLink says so as well). It
		// is decided here, in the transaction and under the lock of the mode, so a place switched to reviewed since the
		// upload began, or while it ends, takes it as a proposal.
		if byAgent {
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockReviewed); err != nil {
				return err
			}
			var err error
			if proposed, err = db.proposeUpload(ctx, tx, u, target, viewer, sha, size, contentType, asNew, &checks, adopt); err != nil || proposed != nil {
				return err
			}
		}
		// The page of an attachment is locked before the upload's row goes (B-25), as every writer of a page locks it: the
		// row of uploads takes the counter of the tenant's storage (migration 021), and a person writing the page held it and
		// waited for the counter while this waited for the page to number the attachment, a deadlock. FOR NO KEY UPDATE, as
		// numbering it does: a new upload into the page holds it for key share while it counts its bytes. The folder of a
		// new file likewise (B-32): a file over Samba locks the folder and then counts its first version. A new version of
		// a file keeps the order of every writer of versions, the counter before the file (addVersion).
		place := u.Page
		if u.File == "" && place == "" {
			place = u.Parent
		}
		if place != "" {
			if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE", place); err != nil {
				return err
			}
		}
		// A file of the name that came since the share was asked: try again, before the bytes are taken.
		if u.Parent != "" && !asNew && db.guard != nil {
			switch existing, err := fileNamed(ctx, tx, u.Parent, u.Name); {
			case errors.Is(err, pgx.ErrNoRows):
			case err != nil:
				return err
			case existing.Kind == KindFile:
				if err := db.asked(ctx, &checks, existing); err != nil {
					return err
				}
			}
		}
		tag, err := tx.Exec(ctx, "DELETE FROM uploads WHERE id = $1 AND owner = $2 AND received = size", uploadID, viewer)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrUpload
		}
		if _, err := tx.Exec(ctx, "INSERT INTO blobs (sha256, size) VALUES ($1, $2) ON CONFLICT (tenant, sha256) DO NOTHING", sha, size); err != nil {
			return err
		}
		if err := adopt(); err != nil {
			return err
		}
		switch {
		case u.Page != "":
			done.Page = u.Page
			done.Attachment, err = addAttachment(ctx, tx, u.Page, viewer, sha, size, u.Name, contentType)
			return err
		case u.File != "":
			done.File = target
			done.Version, err = addVersion(ctx, tx, u.File, viewer, sha, size, target.Title, contentType)
			return err
		}
		// The folder is locked: two uploads into it choose their name one after the other. FOR NO KEY UPDATE (B-7): a
		// new upload into the folder holds it for key share while it counts its bytes, which this upload counted
		// already above; FOR UPDATE waited for that key share and the new upload for the count, a deadlock.
		if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE", u.Parent); err != nil {
			return err
		}
		if asNew {
			name, err := freeName(ctx, tx, u.Parent, u.Name)
			if err != nil {
				return err
			}
			if done.File, err = insertObject(ctx, tx, Object{Kind: KindFile, Title: name, Owner: viewer, Parent: u.Parent}); err != nil {
				return err
			}
			done.Version, err = addVersion(ctx, tx, done.File.ID, viewer, sha, size, name, contentType)
			return err
		}
		var existing Object
		existing, err = scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM objects o WHERE parent = $1 AND lower(title) = lower($2) AND `+alive+`
			ORDER BY kind = 'file' DESC LIMIT 1 FOR NO KEY UPDATE`, u.Parent, u.Name))
		switch {
		case err == nil && existing.Kind != KindFile:
			return fmt.Errorf("%w: a %s has this name", ErrPlace, existing.Kind)
		case err == nil:
			if checks.refused, err = decide(ctx, tx, existing, viewer, ActWrite); err != nil {
				return err
			}
			if err := reviewedGuard(ctx, tx, existing, ActWrite); err != nil {
				return err
			}
			if err := db.openInShare(ctx, &checks, existing); err != nil {
				return err
			}
			done.File = existing
			done.Version, err = addVersion(ctx, tx, existing.ID, viewer, sha, size, existing.Title, contentType)
			return err
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		if done.File, err = insertObject(ctx, tx, Object{Kind: KindFile, Title: u.Name, Owner: viewer, Parent: u.Parent}); err != nil {
			return err
		}
		done.Version, err = addVersion(ctx, tx, done.File.ID, viewer, sha, size, u.Name, contentType)
		return err
	})
	if checks.refused != nil {
		db.logRefused(ctx, checks.refused)
	}
	if err == nil && proposed != nil {
		// The mark is a hint, not a guard (T-38): what cannot be told leaves the proposal unmarked, and says why.
		done.Unmarked = db.markProposedUpload(ctx, viewer, sha, proposed)
		return done, proposed
	}
	if err == nil && byAgent {
		// The mark is a hint, not a guard (T-38): what cannot be told leaves the upload unmarked, and says why.
		done.Unmarked = db.markReupload(ctx, viewer, sha, done)
	}
	return done, err
}

// markReupload marks what an agent uploaded (T-40, path 11 of T-38) when it holds the content of a file the agent read
// within its window and more may read where it went than read that file: download and upload again is not refused (a
// changed byte or another format would get around it, and a refusal would tell that the content exists elsewhere), but
// it carries the mark of a write after reading narrower content until a person checks it. Only files the agent read
// count, never any other file of the tenant.
func (db *DB) markReupload(ctx context.Context, viewer, sha string, done Finished) error {
	read, err := db.ReadBlob(ctx, viewer, sha)
	if err != nil || !read {
		return err
	}
	target := done.Page
	if target == "" {
		target = done.File.ID
	}
	readers, err := db.ReadersOf(ctx, target)
	if err != nil {
		return err
	}
	wider, err := db.ReadsAgainstBlob(ctx, viewer, readers, sha)
	if err != nil || !wider {
		return err
	}
	if on, err := db.AgentMarkOn(ctx, target); err != nil || !on {
		return err
	}
	if done.Page != "" {
		_, err = db.pool.Exec(ctx, "UPDATE attachments SET wider = true WHERE page = $1 AND id = $2", done.Page, done.Attachment)
		return err
	}
	_, err = db.pool.Exec(ctx, "UPDATE file_versions SET wider = true WHERE file = $1 AND number = $2", done.File.ID, done.Version)
	return err
}

// CheckFileVersion takes the mark of an agent's upload off a version of a file (T-40): a person who may edit the file,
// in the browser.
func (db *DB) CheckFileVersion(ctx context.Context, fileID, viewer string, number int) error {
	if err := browserSession(ctx, viewer); err != nil {
		return err
	}
	// People check in every mode of a place (T-187).
	ctx = reviewing(ctx)
	f, err := db.File(ctx, fileID, viewer)
	if err != nil {
		return err
	}
	if err := db.mayDo(ctx, f.Object, viewer, ActWrite); err != nil {
		return err
	}
	tag, err := db.pool.Exec(ctx, "UPDATE file_versions SET wider = false WHERE file = $1 AND number = $2 AND wider", fileID, number)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func addVersion(ctx context.Context, tx pgx.Tx, fileID, author, sha string, size int64, name, contentType string) (int, error) {
	if err := holdSpace(ctx, tx, fileID); err != nil {
		return 0, err
	}
	var number int
	err := tx.QueryRow(ctx, `INSERT INTO file_versions (file, number, blob, size, name, content_type, author)
		VALUES ($1, (SELECT coalesce(max(number), 0) + 1 FROM file_versions WHERE file = $1), $2, $3, $4, $5, $6) RETURNING number`,
		fileID, sha, size, name, contentType, author).Scan(&number)
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, "UPDATE objects SET changed = now() WHERE id = $1", fileID)
	return number, err
}

func addAttachment(ctx context.Context, tx pgx.Tx, pageID, author, sha string, size int64, name, contentType string) (string, error) {
	if err := holdSpace(ctx, tx, pageID); err != nil {
		return "", err
	}
	var number int
	if err := tx.QueryRow(ctx, "UPDATE objects SET next_attachment = next_attachment + 1 WHERE id = $1 RETURNING next_attachment - 1", pageID).Scan(&number); err != nil {
		return "", err
	}
	attachmentID := fmt.Sprintf("a%d", number)
	_, err := tx.Exec(ctx, `INSERT INTO attachments (page, id, blob, size, name, content_type, author) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		pageID, attachmentID, sha, size, name, contentType, author)
	return attachmentID, err
}

// --- Files and versions

const fileInfoColumns = `, v_size, v_type, v_number, v_blob, coalesce((SELECT a.name FROM accounts a WHERE a.id = v_author), v_author)`

// fileInfoJoin adds the current version of each file under names of their own, so the columns of the object stay
// unambiguous.
const fileInfoJoin = ` LEFT JOIN LATERAL (SELECT size AS v_size, content_type AS v_type, number AS v_number, blob AS v_blob, author AS v_author
	FROM file_versions WHERE file = o.id ORDER BY number DESC LIMIT 1) v ON true`

func scanFileInfo(row pgx.Row) (FileInfo, error) {
	var f FileInfo
	o := &f.Object
	var size *int64
	var contentType, blob, by *string
	var versions *int
	err := row.Scan(append(fields(o), &size, &contentType, &versions, &blob, &by)...)
	if size != nil {
		f.Size, f.ContentType, f.Versions, f.Blob, f.ChangedBy = *size, *contentType, *versions, *blob, *by
	}
	return f, err
}

// FilesIn returns what lies directly in a folder or collection of the view Files, with the current version of each file.
func (db *DB) FilesIn(ctx context.Context, parentID, viewer string) ([]FileInfo, error) {
	p, err := db.Object(ctx, parentID, viewer)
	if err != nil {
		return nil, err
	}
	if p.Area != AreaFiles {
		return nil, ErrNotFound
	}
	rows, err := db.pool.Query(ctx, `SELECT `+columns+fileInfoColumns+` FROM objects o`+fileInfoJoin+`
		WHERE parent = $2 AND `+alive+` AND `+visible+` ORDER BY kind = 'file', lower(title), created`, viewer, parentID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (FileInfo, error) { return scanFileInfo(row) })
}

// File returns a file the viewer sees, with its current version.
func (db *DB) File(ctx context.Context, fileID, viewer string) (FileInfo, error) {
	f, err := scanFileInfo(db.pool.QueryRow(ctx, `SELECT `+columns+fileInfoColumns+` FROM objects o`+fileInfoJoin+`
		WHERE id = $2 AND kind = 'file' AND `+alive+` AND `+visible, viewer, fileID))
	if errors.Is(err, pgx.ErrNoRows) {
		return FileInfo{}, ErrNotFound
	}
	return f, err
}

const fileVersionColumns = `v.number, v.blob, v.size, v.name, v.content_type, v.author,
	coalesce((SELECT a.name FROM accounts a WHERE a.id = v.author), v.author), v.at, v.wider`

func scanFileVersion(row pgx.Row) (FileVersion, error) {
	var v FileVersion
	err := row.Scan(&v.Number, &v.Blob, &v.Size, &v.Name, &v.ContentType, &v.Author, &v.AuthorName, &v.At, &v.Wider)
	return v, err
}

// FileVersions returns the versions of a file, newest first. Like the versions of a page, they are for whoever may edit
// the file (ADR-29); whoever only reads it gets the current one through FileVersion.
func (db *DB) FileVersions(ctx context.Context, fileID, viewer string) ([]FileVersion, error) {
	f, err := db.File(ctx, fileID, viewer)
	if err != nil {
		return nil, err
	}
	if err := db.mayDo(ctx, f.Object, viewer, ActWrite); err != nil {
		return nil, err
	}
	// Versions from before the file was opened up to more readers are for its owner and its managers (T-40); the current
	// one is everyone's who reads the file.
	horizon, err := db.Horizon(ctx, fileID, viewer)
	if err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `SELECT `+fileVersionColumns+` FROM file_versions v WHERE v.file = $1
		AND (v.at >= $2 OR v.number = (SELECT max(number) FROM file_versions WHERE file = $1)) ORDER BY v.number DESC`, fileID, horizon)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (FileVersion, error) { return scanFileVersion(row) })
}

// FileVersion returns one version of a file the viewer sees. Number 0 is the current one, for everyone who reads the
// file; an older one only for whoever may edit it, as FileVersions.
func (db *DB) FileVersion(ctx context.Context, fileID, viewer string, number int) (FileVersion, error) {
	if number == 0 {
		if _, err := db.File(ctx, fileID, viewer); err != nil {
			return FileVersion{}, err
		}
		v, err := scanFileVersion(db.pool.QueryRow(ctx, `SELECT `+fileVersionColumns+` FROM file_versions v WHERE v.file = $1
			ORDER BY v.number DESC LIMIT 1`, fileID))
		if errors.Is(err, pgx.ErrNoRows) {
			return FileVersion{}, ErrNotFound
		}
		return v, err
	}
	versions, err := db.FileVersions(ctx, fileID, viewer)
	if err != nil {
		return FileVersion{}, err
	}
	for _, v := range versions {
		if v.Number == number {
			return v, nil
		}
	}
	return FileVersion{}, ErrNotFound
}

// RestoreVersion makes an older version of a file the current one, as a new version: nothing is lost (ADR-11). It is
// how a person takes back what an agent uploaded, so it runs as reviewing (T-187): a place of agents only does not
// refuse it, since it brings back bytes the file had and adds none of a person's. A place of people only still keeps
// an agent out of it.
func (db *DB) RestoreVersion(ctx context.Context, fileID, viewer string, number int) (int, error) {
	if !requestAgent(ctx) {
		ctx = reviewing(ctx)
	}
	f, err := db.File(ctx, fileID, viewer)
	if err != nil {
		return 0, err
	}
	if err := db.mayDo(ctx, f.Object, viewer, ActWrite); err != nil {
		return 0, err
	}
	if err := db.guardFile(ctx, f.Object); err != nil {
		return 0, err
	}
	v, err := db.FileVersion(ctx, fileID, viewer, number)
	if err != nil || number == 0 {
		return 0, ErrNotFound
	}
	root, err := rootOf(ctx, db.pool, fileID)
	if err != nil {
		return 0, err
	}
	var made int
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockQuota); err != nil {
			return err
		}
		if err := db.checkRoom(ctx, tx, root, v.Size); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockBlobs); err != nil {
			return err
		}
		made, err = addVersion(ctx, tx, fileID, viewer, v.Blob, v.Size, f.Title, v.ContentType)
		return err
	})
	return made, err
}

// --- Attachments of pages

// Attachment is a file that belongs to a page, such as a pasted image (ADR-28).
type Attachment struct {
	Page        string
	ID          string
	Blob        string
	Size        int64
	Name        string
	ContentType string
	Author      string
	At          time.Time
	// Wider marks an attachment an agent uploaded with the content of a file it read, to where more may read it (T-40).
	Wider bool
}

const attachmentColumns = `page, id, blob, size, name, content_type, author, at, wider`

func scanAttachment(row pgx.Row) (Attachment, error) {
	var a Attachment
	err := row.Scan(&a.Page, &a.ID, &a.Blob, &a.Size, &a.Name, &a.ContentType, &a.Author, &a.At, &a.Wider)
	if errors.Is(err, pgx.ErrNoRows) {
		return Attachment{}, ErrNotFound
	}
	return a, err
}

// attachmentSeen2 is the condition that the account sees the attachment a of a page it reads
// (T-67, migration 136):
// one that only versions of the page from before it began to read showed is history, for the owner and the managers.
// Every way to an attachment holds to it: the list, opening it, its text, the MCP access, the AI, a copy and the findings
// of the page. Which versions show which attachment is kept as they are written (attachment_shows, migration 139), so
// asking it reads no history (M15 of review round 11a). It is for a query of the one page $1 and the account $2: the
// horizon is found once for the query (a subquery of its own), not for every attachment. It holds the attachments to
// the page $1 itself, so a query whose $1 is not the page finds none instead of taking the horizon of another object.
// A query over attachments of several pages finds the horizon once per page instead (seenNamesQuery, aiFilesQuery).
const attachmentSeen2 = `a.page = $1 AND attachment_seen(a.page, a.id, a.at, (SELECT version_horizon($1, $2)))`

// attachmentNow is the condition that the attachment a is of what stands now (T-67): today's text shows it, or no
// version ever did. Every reader of the page sees it, which is what the one index of the search holds and what a copy
// takes along, as neither carries the versions it would be history in.
const attachmentNow = `attachment_seen(a.page, a.id, a.at, 'infinity')`

// Attachments returns the attachments of a page the viewer sees, in the order they came: not those only versions from
// before its horizon showed (T-67).
func (db *DB) Attachments(ctx context.Context, pageID, viewer string) ([]Attachment, error) {
	if _, err := db.page(ctx, pageID, viewer); err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, attachmentsQuery, pageID, viewer)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Attachment, error) { return scanAttachment(row) })
}

// attachmentsQuery is the list of Attachments, of the page $1 for the account $2.
const attachmentsQuery = `SELECT ` + attachmentColumns + ` FROM attachments a WHERE page = $1 AND ` + attachmentSeen2 + `
	ORDER BY length(id), id`

// GetAttachment returns one attachment of a page the viewer sees; one from before its horizon is not found (T-67).
func (db *DB) GetAttachment(ctx context.Context, pageID, attachmentID, viewer string) (Attachment, error) {
	if _, err := db.page(ctx, pageID, viewer); err != nil {
		return Attachment{}, err
	}
	return scanAttachment(db.pool.QueryRow(ctx, `SELECT `+attachmentColumns+` FROM attachments a WHERE page = $1 AND id = $3 AND `+attachmentSeen2,
		pageID, viewer, attachmentID))
}

// SeenAttachmentNames returns, for each of the objects that is a page, the names of the attachments of it the viewer
// sees (attachment_seen), in one query for all (B-14); an object that is no page is not in it. The search checks its
// hits in attachments by it, as its one index may hold one a later reader does not see for a moment (T-67).
func (db *DB) SeenAttachmentNames(ctx context.Context, objectIDs []string, viewer string) (map[string][]string, error) {
	rows, err := db.pool.Query(ctx, seenNamesQuery, nonNil(objectIDs), viewer)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	err = forEach(rows, func(row pgx.CollectableRow) error {
		var id string
		var names []string
		if err := row.Scan(&id, &names); err != nil {
			return err
		}
		out[id] = names
		return nil
	})
	return out, err
}

// seenNamesQuery is the query of SeenAttachmentNames, for the objects $1 and the account $2: the horizon once per page
// (materialized, so that it is not asked again for every attachment, M15), every page in it with no attachment too.
const seenNamesQuery = `WITH h AS MATERIALIZED (SELECT o.id, version_horizon(o.id, $2) AS horizon FROM objects o
		WHERE o.id = ANY($1) AND o.kind = 'page')
	SELECT h.id, coalesce(array_agg(a.name) FILTER (WHERE a.id IS NOT NULL), '{}')
	FROM h LEFT JOIN attachments a ON a.page = h.id AND attachment_seen(a.page, a.id, a.at, h.horizon)
	GROUP BY h.id`

// CheckAttachment takes the mark of an agent's upload off an attachment (review of T-40 by the team server): a person who
// may edit its page, in the browser, as CheckFileVersion for a version of a file.
func (db *DB) CheckAttachment(ctx context.Context, pageID, attachmentID, viewer string) error {
	if err := browserSession(ctx, viewer); err != nil {
		return err
	}
	p, err := db.page(ctx, pageID, viewer)
	if err != nil {
		return err
	}
	if err := db.mayDo(ctx, p, viewer, ActWrite); err != nil {
		return err
	}
	tag, err := db.pool.Exec(ctx, "UPDATE attachments a SET wider = false WHERE page = $1 AND id = $3 AND wider AND "+attachmentSeen2,
		pageID, viewer, attachmentID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AttachmentPath is the address an attachment is shown at inside its page.
func AttachmentPath(pageID, attachmentID string) string {
	return "/api/pages/" + pageID + "/attachments/" + attachmentID
}

// FilePath is the address the current content of a file is shown at.
func FilePath(fileID string) string { return "/api/files/" + fileID + "/content" }

// MoveAttachment makes an attachment of a page a file in a folder or collection of the view Files ("move to the files"):
// the file keeps the content, the attachment goes, and every block of the page that showed it shows the file instead, as a
// new version of the block. The viewer must be allowed to change the page and the folder, and the file must fit there.
func (db *DB) MoveAttachment(ctx context.Context, pageID, attachmentID, viewer, parentID string) (Object, error) {
	a, err := db.GetAttachment(ctx, pageID, attachmentID, viewer)
	if err != nil {
		return Object{}, err
	}
	p, err := db.Object(ctx, parentID, viewer)
	if err != nil {
		return Object{}, err
	}
	if p.Area != AreaFiles || (p.Kind != KindCollection && p.Kind != KindFolder) {
		return Object{}, ErrPlace
	}
	if err := db.mayDo(ctx, p, viewer, ActCreate); err != nil {
		return Object{}, err
	}
	root, err := rootOf(ctx, db.pool, parentID)
	if err != nil {
		return Object{}, err
	}
	var file Object
	// The quota before the page, as an upload takes them (T-175).
	err = db.changeQuota(ctx, pageID, viewer, true, func(tx pgx.Tx) error {
		// The attachment leaves the count of the tenant as the file comes in, so only the root has to have room.
		if err := db.checkRootRoom(ctx, tx, root, a.Size); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockBlobs); err != nil {
			return err
		}
		name, err := freeName(ctx, tx, parentID, a.Name)
		if err != nil {
			return err
		}
		if file, err = insertObject(ctx, tx, Object{Kind: KindFile, Title: name, Owner: viewer, Parent: parentID}); err != nil {
			return err
		}
		number, err := addVersion(ctx, tx, file.ID, viewer, a.Blob, a.Size, name, a.ContentType)
		if err != nil {
			return err
		}
		// Moving is no check (T-127): the mark of an agent's upload goes with the content to the version it becomes.
		if a.Wider {
			if _, err := tx.Exec(ctx, "UPDATE file_versions SET wider = true WHERE file = $1 AND number = $2", file.ID, number); err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, "DELETE FROM attachments WHERE page = $1 AND id = $2", pageID, attachmentID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return relinkBlocks(ctx, tx, pageID, viewer, AttachmentPath(pageID, attachmentID), FilePath(file.ID))
	})
	return file, err
}

// attachmentRef finds the attachments of one page in a text: the page ID is its first group, the attachment its second.
// The ID ends where its digits end, so a1 is never found in a10.
var attachmentRef = regexp.MustCompile(`/api/pages/([0-9a-hjkmnp-tv-z]{10})/attachments/(a[1-9][0-9]*)`)

// holdsAttachments tells whether one of the texts shows an attachment of the page.
func holdsAttachments(pageID string, bodies ...string) bool {
	for _, body := range bodies {
		for _, m := range attachmentRef.FindAllStringSubmatch(body, -1) {
			if m[1] == pageID {
				return true
			}
		}
	}
	return false
}

// showsAttachments tells whether the block, or with below any block of the page from it on, shows an attachment of the
// page, read before the transaction of a move: it then takes lockQuota first (changeQuota), before a page or the counter
// of the storage, as an upload does (T-175).
func (db *DB) showsAttachments(ctx context.Context, pageID, blockID string, below bool) (bool, error) {
	rows, err := db.pool.Query(ctx, `SELECT body FROM blocks b WHERE page = $1 AND (id = $2
		OR $3 AND position >= (SELECT position FROM blocks WHERE page = $1 AND id = $2))`, pageID, blockID, below)
	if err != nil {
		return false, err
	}
	bodies, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return holdsAttachments(pageID, bodies...), err
}

// quotaTaken fails with ErrTryAgain when one of the texts of a move shows an attachment of the page but the move did not
// take the quota first: a text changed between the look before the move and the lock (showsAttachments).
func quotaTaken(quota bool, pageID string, bodies ...string) error {
	if !quota && holdsAttachments(pageID, bodies...) {
		return ErrTryAgain
	}
	return nil
}

// takeAttachments copies the attachments of the page from that body shows, as they stand now, to the page to under new
// IDs, and returns body with their addresses there (T-175). Who reads the page a block moved to sees its pictures from
// then on; the attachments stay with the first page as its history, where the old versions of the block show them. A
// copy shares the bytes of its blob and counts against the quota of the tenant as an upload does: no room, no move.
func (db *DB) takeAttachments(ctx context.Context, tx pgx.Tx, from, to, body string) (string, error) {
	if !holdsAttachments(from, body) {
		return body, nil
	}
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockQuota); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockBlobs); err != nil {
		return "", err
	}
	if err := holdSpace(ctx, tx, to); err != nil {
		return "", err
	}
	moved := map[string]string{}
	for _, m := range attachmentRef.FindAllStringSubmatch(body, -1) {
		if m[1] != from || moved[m[2]] != "" {
			continue
		}
		a, err := scanAttachment(tx.QueryRow(ctx, "SELECT "+attachmentColumns+" FROM attachments a WHERE page = $1 AND id = $2 AND "+attachmentNow, from, m[2]))
		if errors.Is(err, ErrNotFound) {
			// Gone, or no longer what the page shows: the address stays as it was written.
			moved[m[2]] = m[0]
			continue
		}
		if err != nil {
			return "", err
		}
		var number int
		if err := tx.QueryRow(ctx, "UPDATE objects SET next_attachment = next_attachment + 1 WHERE id = $1 RETURNING next_attachment - 1", to).Scan(&number); err != nil {
			return "", err
		}
		id := fmt.Sprintf("a%d", number)
		if _, err := tx.Exec(ctx, `INSERT INTO attachments (page, id, blob, size, name, content_type, author, wider) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			to, id, a.Blob, a.Size, a.Name, a.ContentType, a.Author, a.Wider); err != nil {
			return "", err
		}
		moved[m[2]] = AttachmentPath(to, id)
	}
	if err := db.withinQuota(ctx, tx); err != nil {
		return "", err
	}
	return attachmentRef.ReplaceAllStringFunc(body, func(s string) string {
		m := attachmentRef.FindStringSubmatch(s)
		if m[1] != from {
			return s
		}
		return moved[m[2]]
	}), nil
}

// freeName returns name, or name with " (2)", " (3)" … before its extension, whichever no entry of the folder has yet.
func freeName(ctx context.Context, tx pgx.Tx, parentID, name string) (string, error) {
	base, ext := name, ""
	if i := strings.LastIndex(name, "."); i > 0 {
		base, ext = name[:i], name[i:]
	}
	for n := 1; n < 1000; n++ {
		candidate := name
		if n > 1 {
			candidate = fmt.Sprintf("%s (%d)%s", base, n, ext)
		}
		var taken bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM objects WHERE parent = $1 AND lower(title) = lower($2) AND deleted_at IS NULL)",
			parentID, candidate).Scan(&taken); err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}
	return "", ErrPlace
}

// relinkBlocks replaces one address by another in every block of a page, each change kept as a version of its block.
func relinkBlocks(ctx context.Context, tx pgx.Tx, pageID, author, from, to string) error {
	rows, err := tx.Query(ctx, "SELECT id, body FROM blocks WHERE page = $1 AND strpos(body, $2) > 0", pageID, from)
	if err != nil {
		return err
	}
	type change struct{ id, body string }
	changes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (change, error) {
		var c change
		err := row.Scan(&c.id, &c.body)
		return c, err
	})
	if err != nil {
		return err
	}
	for _, c := range changes {
		body := strings.ReplaceAll(c.body, from, to)
		if _, err := tx.Exec(ctx, "UPDATE blocks SET body = $3 WHERE page = $1 AND id = $2", pageID, c.id, body); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author) VALUES ($1, $2, $3, $4)", pageID, c.id, body, author); err != nil {
			return err
		}
	}
	return nil
}

// --- Keeping the store clean

// Retention says how long versions are kept in full and how they are thinned after that (ADR-28): every version for
// KeepAll, then the last of each day until KeepDaily, then the last of each week until KeepWeekly, older ones not at all;
// a KeepWeekly of 0 keeps a version a week for good. The current version of a file is always kept. Days count in UTC.
type Retention struct {
	KeepAll, KeepDaily, KeepWeekly time.Duration
}

// ThinVersions drops the versions the retention does not keep, as of now, and returns how many went. Their blobs stay
// until CollectBlobs finds them unused.
func (db *DB) ThinVersions(ctx context.Context, now time.Time, r Retention) (int64, error) {
	seconds := func(d time.Duration) float64 { return d.Seconds() }
	tag, err := db.pool.Exec(ctx, `WITH ranked AS (
			SELECT v.id, v.number = max(v.number) OVER (PARTITION BY v.file) AS current,
				row_number() OVER (PARTITION BY v.file, date_trunc('day', v.at AT TIME ZONE 'UTC') ORDER BY v.number DESC) AS in_day,
				row_number() OVER (PARTITION BY v.file, date_trunc('week', v.at AT TIME ZONE 'UTC') ORDER BY v.number DESC) AS in_week
			FROM file_versions v
		) DELETE FROM file_versions v USING ranked r
		WHERE v.id = r.id AND NOT r.current AND v.at < $1::timestamptz - $2 * interval '1 second' AND (
			(v.at >= $1::timestamptz - $3 * interval '1 second' AND r.in_day > 1)
			OR (v.at < $1::timestamptz - $3 * interval '1 second' AND r.in_week > 1)
			OR ($4 > 0 AND v.at < $1::timestamptz - greatest($4, $3) * interval '1 second'))`,
		now, seconds(r.KeepAll), seconds(max(r.KeepDaily, r.KeepAll)), seconds(r.KeepWeekly))
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// CollectBlobs takes away every blob nothing refers to any more: remove takes it out of the store, and only then its
// row goes, in one transaction that no new reference can pass. It returns how many went.
func (db *DB) CollectBlobs(ctx context.Context, remove func(sha string) error) (int, error) {
	gone := 0
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockBlobs); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `DELETE FROM blobs b WHERE NOT EXISTS (SELECT 1 FROM (`+keptBlobs()+`) k WHERE k.sha256 = b.sha256) RETURNING sha256`)
		if err != nil {
			return err
		}
		shas, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, sha := range shas {
			if err := remove(sha); err != nil {
				return err
			}
		}
		gone = len(shas)
		return nil
	})
	return gone, err
}

// SweepStore calls each with every blob of the store and removes those the database neither knows nor names (blobRefs),
// as long as they are older than grace: a blob whose transaction failed after it came into the store, or one of a version
// of a web tool no longer kept. It returns how many went.
func (db *DB) SweepStore(ctx context.Context, each func(fn func(sha string, modified time.Time) error) error, remove func(sha string) error, grace time.Duration) (int, error) {
	gone := 0
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockBlobs); err != nil {
			return err
		}
		// What the database names, read once: no new reference passes the lock.
		rows, err := tx.Query(ctx, keptBlobs())
		if err != nil {
			return err
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		named := make(map[string]bool, len(names))
		for _, sha := range names {
			named[sha] = true
		}
		return each(func(sha string, modified time.Time) error {
			if time.Since(modified) < grace || named[sha] {
				return nil
			}
			var known bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM blobs WHERE sha256 = $1)", sha).Scan(&known); err != nil {
				return err
			}
			if known {
				return nil
			}
			gone++
			return remove(sha)
		})
	})
	return gone, err
}
