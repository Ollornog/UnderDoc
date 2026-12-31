// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The files in a backup (ADR-28: the database and the content store together). The database hands out every root of the
// view Files with its tree and every version, and the attachments of pages; package transfer writes them with the
// content from the store, and reads them back.

// FileNode is a root, folder or file of the view Files with everything below it. Logins stand for accounts, so a backup
// can come back into another database.
type FileNode struct {
	Object
	// OwnerLogin is the login of the owner.
	OwnerLogin string
	// Role, Writers, Quota and Login are set on a root: Login is the user of a user's folder, Quota -1 for none.
	Role    string
	Writers string
	Quota   int64
	Login   string
	// Versions of a file, oldest first; Author holds the login.
	Versions []FileVersion
	// Tables of a spreadsheet that have an ID (ADR-31).
	Tables []FileTable
	// Entries are the entries of rights on it beyond the role of the tenant (T-15).
	Entries []RightsEntry
	Kids    []*FileNode
	// Source is where it came from (T-28), as db.Node.Source.
	Source []byte
	// Space is, on a root, the collection of the documents whose files it is (space_files); an import links the two
	// again where that collection is there (T-56).
	Space string
	// Notes are the notes and the summary of a file (T-59), nil where it has none; ChangedBy holds the login.
	Notes *FileNotes
	// Reviewed marks a reviewed folder of files (T-35): an import makes it reviewed again once its files are in (T-122).
	Reviewed bool
	// Writing is who writes a root or folder, where a mode is set on it (T-187): an import sets it again where the
	// importer may (importWriting).
	Writing string
	// Waiting is how many proposals of agents wait on it (T-124: a new file, a version, notes): no backup carries them,
	// so an export names them.
	Waiting int
	// Trashed marks a file in the trash (B-23): an import puts it there, deleted by the owner of its root, and
	// AllFilesWithTrash reads it so.
	Trashed bool
}

// AttachmentRecord is an attachment of a page with the login of its author.
type AttachmentRecord struct {
	Attachment
	AuthorLogin string
}

// AllFiles reads every root of the view Files with its tree and versions, and every attachment of a page, all that is
// not in the trash, as a full backup on the server needs it.
func (db *DB) AllFiles(ctx context.Context) ([]*FileNode, []AttachmentRecord, error) {
	return db.allFiles(ctx, false)
}

// AllFilesWithTrash is AllFiles with the files in the trash whose folder is not (B-23), each marked Trashed: the export
// of a wiki writes them back to the archive of its store, where the wiki keeps what it deleted.
func (db *DB) AllFilesWithTrash(ctx context.Context) ([]*FileNode, []AttachmentRecord, error) {
	return db.allFiles(ctx, true)
}

func (db *DB) allFiles(ctx context.Context, trash bool) ([]*FileNode, []AttachmentRecord, error) {
	logins, err := db.logins(ctx)
	if err != nil {
		return nil, nil, err
	}
	rows, err := db.pool.Query(ctx, `SELECT `+columns+`, coalesce(r.role, ''), CASE WHEN r.object IS NULL THEN '' ELSE `+writersOf+` END, coalesce(r.quota, -1), coalesce(r.account, ''),
		o.deleted_at IS NOT NULL
		FROM objects o LEFT JOIN file_roots r ON r.object = o.id
		WHERE (`+alive+` OR $1 AND o.kind = 'file' AND EXISTS (SELECT 1 FROM objects p WHERE p.id = o.parent AND p.deleted_at IS NULL))
			AND area = 'files' AND kind <> 'line' AND kind <> 'space'
		ORDER BY position, created, id`, trash)
	if err != nil {
		return nil, nil, err
	}
	nodes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*FileNode, error) {
		n := &FileNode{}
		o := &n.Object
		var account string
		err := row.Scan(append(fields(o), &n.Role, &n.Writers, &n.Quota, &account, &n.Trashed)...)
		n.OwnerLogin, n.Login = logins[o.Owner], logins[account]
		return n, err
	})
	if err != nil {
		return nil, nil, err
	}
	byID := map[string]*FileNode{}
	for _, n := range nodes {
		byID[n.ID] = n
		// A root that grants the tenant nothing says so (B-11), as a collection of the documents does: an import reads a
		// root without a level as an export from before ADR-29, which means edit, and would open it to everyone.
		if n.Parent == "" && !n.Private && n.Access == "" {
			n.Access = AccessNone
		}
	}
	// The spaces whose files a root is, so a backup keeps the link (T-56).
	links, err := db.pool.Query(ctx, "SELECT space, root FROM space_files")
	if err != nil {
		return nil, nil, err
	}
	if err := forEach(links, func(row pgx.CollectableRow) error {
		var space, root string
		err := row.Scan(&space, &root)
		if n := byID[root]; n != nil {
			n.Space = space
		}
		return err
	}); err != nil {
		return nil, nil, err
	}
	// Who writes the roots and folders (T-187).
	writing, err := db.pool.Query(ctx, "SELECT id, writing FROM objects WHERE writing <> '' AND area = 'files'")
	if err != nil {
		return nil, nil, err
	}
	if err := forEach(writing, func(row pgx.CollectableRow) error {
		var object, mode string
		err := row.Scan(&object, &mode)
		if n := byID[object]; n != nil && n.Kind != KindFile {
			n.Writing = mode
		}
		return err
	}); err != nil {
		return nil, nil, err
	}
	// The reviewed folders (T-35, T-122).
	reviewed, err := db.pool.Query(ctx, "SELECT id FROM objects WHERE reviewed AND area = 'files'")
	if err != nil {
		return nil, nil, err
	}
	if err := forEach(reviewed, func(row pgx.CollectableRow) error {
		var object string
		err := row.Scan(&object)
		if n := byID[object]; n != nil && n.Kind != KindFile {
			n.Reviewed = true
		}
		return err
	}); err != nil {
		return nil, nil, err
	}
	// What waits on them (T-124), for the export to name.
	waiting, err := db.pool.Query(ctx, "SELECT p.object, count(*)::int FROM proposals p JOIN objects o ON o.id = p.object WHERE o.area = 'files' GROUP BY p.object")
	if err != nil {
		return nil, nil, err
	}
	if err := forEach(waiting, func(row pgx.CollectableRow) error {
		var object string
		var n int
		err := row.Scan(&object, &n)
		if node := byID[object]; node != nil {
			node.Waiting = n
		}
		return err
	}); err != nil {
		return nil, nil, err
	}
	// Where a file came from (T-28), for the export of a wiki.
	sources, err := db.pool.Query(ctx, "SELECT object, source FROM import_sources")
	if err != nil {
		return nil, nil, err
	}
	if err := forEach(sources, func(row pgx.CollectableRow) error {
		var object string
		var source []byte
		err := row.Scan(&object, &source)
		if n := byID[object]; n != nil {
			n.Source = source
		}
		return err
	}); err != nil {
		return nil, nil, err
	}
	// The notes and summaries of files (T-59).
	// With the marks of agents' changes (T-88): the backup keeps them until a person checks the field (T-122).
	notes, err := db.pool.Query(ctx, "SELECT n.file, "+fileNotesMarked+" FROM file_notes n")
	if err != nil {
		return nil, nil, err
	}
	if err := forEach(notes, func(row pgx.CollectableRow) error {
		var file string
		var x FileNotes
		err := row.Scan(&file, &x.Notes, &x.Summary, &x.SummaryAI, &x.SummaryFor, &x.NotesKept, &x.SummaryKept, &x.ChangedBy, &x.Changed,
			&x.NotesWider, &x.SummaryWider)
		if n := byID[file]; n != nil && n.Kind == KindFile {
			x.ChangedBy = logins[x.ChangedBy]
			n.Notes = &x
		}
		return err
	}); err != nil {
		return nil, nil, err
	}
	tables, err := db.tablesForExport(ctx)
	if err != nil {
		return nil, nil, err
	}
	// The entries of rights, as for the documents (T-15).
	asNodes := make(map[string]*Node, len(byID))
	for id, n := range byID {
		asNodes[id] = &Node{Object: n.Object}
	}
	if err := db.fillEntries(ctx, asNodes); err != nil {
		return nil, nil, err
	}
	for id, n := range asNodes {
		byID[id].Entries, byID[id].Access = n.Entries, n.Access
	}
	for file, list := range tables {
		if n := byID[file]; n != nil {
			n.Tables = list
		}
	}
	versions, err := db.pool.Query(ctx, `SELECT file, number, blob, size, name, content_type, author, at, wider FROM file_versions ORDER BY file, number`)
	if err != nil {
		return nil, nil, err
	}
	err = forEach(versions, func(row pgx.CollectableRow) error {
		var file string
		var v FileVersion
		if err := row.Scan(&file, &v.Number, &v.Blob, &v.Size, &v.Name, &v.ContentType, &v.Author, &v.At, &v.Wider); err != nil {
			return err
		}
		if n := byID[file]; n != nil {
			v.Author = logins[v.Author]
			n.Versions = append(n.Versions, v)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	var roots []*FileNode
	for _, n := range nodes {
		if n.Parent == "" {
			roots = append(roots, n)
		} else if p := byID[n.Parent]; p != nil {
			p.Kids = append(p.Kids, n)
		}
	}
	rows, err = db.pool.Query(ctx, `SELECT `+attachmentColumns+` FROM attachments a
		WHERE EXISTS (SELECT 1 FROM objects o WHERE o.id = a.page AND `+alive+`) ORDER BY page, length(id), id`)
	if err != nil {
		return nil, nil, err
	}
	attachments, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (AttachmentRecord, error) {
		a, err := scanAttachment(row)
		return AttachmentRecord{Attachment: a, AuthorLogin: logins[a.Author]}, err
	})
	return roots, attachments, err
}

func forEach(rows pgx.Rows, fn func(row pgx.CollectableRow) error) error {
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// AllSpaceFiles reads every link of a collection of the documents to its root of the files, space to root, as a full
// export on the server needs it (T-28: the store of a space of a wiki).
func (db *DB) AllSpaceFiles(ctx context.Context) (map[string]string, error) {
	rows, err := db.pool.Query(ctx, "SELECT space, root FROM space_files")
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	err = forEach(rows, func(row pgx.CollectableRow) error {
		var space, root string
		err := row.Scan(&space, &root)
		out[space] = root
		return err
	})
	return out, err
}

// FilesImported says what an import of files did.
type FilesImported struct {
	Roots, Objects, Versions, Attachments int
	// Trashed is how many of the files came in the trash (B-23).
	Trashed int
	// Renamed maps each ID that was taken or not valid to the new one it got instead.
	Renamed  map[string]string
	Warnings []string
}

// ImportFiles brings roots of the view Files with their trees and versions, and attachments of pages, into the database
// in one transaction; every blob they name must be in the store already (have tells). Logins become accounts where an
// account has that login, the account of ownerLogin otherwise. Objects keep their IDs where those are free. A folder of a
// user comes back as that user's folder if the user has none yet, the folder of the tenant if there is none yet; else
// each becomes a collection, and the warnings say so. An attachment whose page is not there is left out with a warning.
func (db *DB) ImportFiles(ctx context.Context, ownerLogin string, roots []*FileNode, attachments []AttachmentRecord, have func(sha string) bool) (FilesImported, error) {
	result := FilesImported{Renamed: map[string]string{}}
	accounts, err := accountsByLogin(ctx, db.pool)
	if err != nil {
		return result, err
	}
	owner, ok := accounts[ownerLogin]
	if !ok {
		return result, ErrNoAccount
	}
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		return importFilesIn(ctx, tx, accounts, owner, roots, attachments, have, &result)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return result, err
}

// AccountRef is an account as UnderDoc's own backup names it (T-75): its login, and the lasting ID of its person in the
// gate where it has one, which is who it is (ADR-35).
type AccountRef struct {
	Login    string `json:"login"`
	RemoteID string `json:"remote_id,omitempty"`
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// accountsByLogin reads every account by its login, where one account alone has it: two accounts of the gate may share
// a login, and then it names neither.
func accountsByLogin(ctx context.Context, q querier) (map[string]string, error) {
	accounts, _, err := resolveLogins(ctx, q, nil)
	return accounts, err
}

// AccountsOfBackup finds the accounts here that the logins of a backup name, by resolveLogins; refs nil for a backup
// that does not list its accounts.
func (db *DB) AccountsOfBackup(ctx context.Context, refs []AccountRef) (map[string]string, []string, error) {
	return resolveLogins(ctx, db.pool, refs)
}

// resolveLogins is the one way an import finds the accounts its logins name (review of T-75), for owners, groups,
// private notes, versions and horizons alike. Without refs it is every login here that one account alone has. With refs
// (the accounts of a backup) it is each of their logins: by the lasting ID of the gate where the backup gives one, and
// only where the account of that ID has the same login here; else by the login, where one account alone has it here.
// A login that names several accounts, here or in the backup, or whose ID has another login here, names none, and the
// warnings say so: what it owned goes to whoever imports, it goes into no group, and its private notes stay out.
func resolveLogins(ctx context.Context, q querier, refs []AccountRef) (map[string]string, []string, error) {
	rows, err := q.Query(ctx, "SELECT id, login, coalesce(remote_id, '') FROM accounts")
	if err != nil {
		return nil, nil, err
	}
	byLogin := map[string][]string{}
	type here struct{ id, login string }
	byRemote := map[string]here{}
	if err := forEach(rows, func(row pgx.CollectableRow) error {
		var id, login, remote string
		if err := row.Scan(&id, &login, &remote); err != nil {
			return err
		}
		byLogin[login] = append(byLogin[login], id)
		if remote != "" {
			byRemote[remote] = here{id, login}
		}
		return nil
	}); err != nil {
		return nil, nil, err
	}
	out := map[string]string{}
	if refs == nil {
		for login, ids := range byLogin {
			if login != "" && len(ids) == 1 {
				out[login] = ids[0]
			}
		}
		return out, nil, nil
	}
	named := map[string][]AccountRef{}
	for _, r := range refs {
		if r.Login != "" {
			named[r.Login] = append(named[r.Login], r)
		}
	}
	var warnings []string
	for _, login := range slices.Sorted(maps.Keys(named)) {
		switch r := named[login]; {
		case len(r) > 1:
			warnings = append(warnings, fmt.Sprintf("the backup has %d accounts with the login %s: it gives none of them to an account here", len(r), login))
		case r[0].RemoteID != "":
			a, ok := byRemote[r[0].RemoteID]
			if !ok {
				continue
			}
			if a.login != login {
				warnings = append(warnings, fmt.Sprintf("the account %s of the backup has the login %s here: it gives it nothing", login, a.login))
				continue
			}
			out[login] = a.id
		case len(byLogin[login]) > 1:
			warnings = append(warnings, fmt.Sprintf("the login %s names %d accounts here: the backup gives none of them anything", login, len(byLogin[login])))
		case len(byLogin[login]) == 1:
			out[login] = byLogin[login][0]
		}
	}
	return out, warnings, nil
}

// importFilesIn is ImportFiles in the transaction of its caller, so that an import of documents brings files along in
// the same one (T-28). The records of where a file came from go with it (import_sources).
func importFilesIn(ctx context.Context, tx pgx.Tx, accounts map[string]string, owner string, roots []*FileNode, attachments []AttachmentRecord,
	have func(sha string) bool, result *FilesImported) error {
	account := func(login string) string {
		if id, ok := accounts[login]; ok && login != "" {
			return id
		}
		return owner
	}
	var reviewed []string
	// Who writes the roots and folders made, parents first (T-187).
	type madeMode struct{ id, kind, mode, title string }
	var modes []madeMode
	{
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockRoots); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockBlobs); err != nil {
			return err
		}
		type madeNode struct {
			id string
			n  *FileNode
		}
		var withEntries []madeNode
		// The owner of the root each object lies below: a file that comes in the trash is deleted by them (B-23), so
		// the owner of the space sees it there and brings it back, not whoever made its last version.
		rootOwner := map[string]string{}
		var write func(n *FileNode, parent string, position int) error
		write = func(n *FileNode, parent string, position int) error {
			o := n.Object
			o.Owner, o.Parent, o.Position, o.Area = account(n.OwnerLogin), parent, position, AreaFiles
			if o.Kind != KindCollection && o.Kind != KindFolder && o.Kind != KindFile {
				return fmt.Errorf("%s: a kind the files do not have: %q", o.ID, o.Kind)
			}
			if clean, err := CleanTags(o.Tags); err == nil {
				o.Tags = clean
			} else {
				o.Tags = nil
			}
			if o.Kind == KindFile {
				name, err := CleanFileName(o.Title)
				if err != nil {
					return fmt.Errorf("%s: %w", o.ID, err)
				}
				o.Title = name
			}
			made, err := insertWithID(ctx, tx, o)
			if err != nil {
				return err
			}
			if made.ID != o.ID && o.ID != "" {
				result.Renamed[o.ID] = made.ID
			}
			if parent == "" {
				rootOwner[made.ID] = o.Owner
			} else {
				rootOwner[made.ID] = rootOwner[parent]
			}
			if n.Reviewed && o.Kind != KindFile {
				reviewed = append(reviewed, made.ID)
			}
			if n.Writing != "" {
				modes = append(modes, madeMode{made.ID, o.Kind, n.Writing, o.Title})
			}
			if len(n.Source) > 0 {
				if len(n.Source) > MaxSource {
					return fmt.Errorf("%s: the record of its source is larger than %d MiB", o.Title, MaxSource>>20)
				}
				if _, err := tx.Exec(ctx, "INSERT INTO import_sources (object, source) VALUES ($1, $2)", made.ID, n.Source); err != nil {
					return err
				}
			}
			if n.Notes != nil && o.Kind == KindFile && !n.Notes.Empty() {
				x := n.Notes
				changed := x.Changed
				if changed.IsZero() {
					changed = time.Now()
				}
				by := ""
				if x.ChangedBy != "" {
					by = account(x.ChangedBy)
				}
				// The marks of agents' changes come back (T-122): a mark only ever adds a hint, so no file can take one away.
				if _, err := tx.Exec(ctx, `INSERT INTO file_notes (file, notes, summary, summary_ai, summary_for, notes_kept, summary_kept, changed_by, changed,
						notes_wider, summary_wider)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`, made.ID, x.Notes, x.Summary, x.SummaryAI, x.SummaryFor, x.NotesKept, x.SummaryKept, by, changed,
					x.NotesWider, x.SummaryWider); err != nil {
					return fmt.Errorf("%s: its notes: %w", o.Title, err)
				}
			}
			if len(n.Entries) > 0 {
				withEntries = append(withEntries, madeNode{made.ID, n})
			}
			result.Objects++
			for _, v := range n.Versions {
				if !have(v.Blob) {
					return fmt.Errorf("%s: version %d: blob %s is not in the store", o.ID, v.Number, v.Blob)
				}
				if _, err := tx.Exec(ctx, "INSERT INTO blobs (sha256, size) VALUES ($1, $2) ON CONFLICT (tenant, sha256) DO NOTHING", v.Blob, v.Size); err != nil {
					return err
				}
				at := v.At
				if at.IsZero() {
					at = time.Now()
				}
				if _, err := tx.Exec(ctx, `INSERT INTO file_versions (file, number, blob, size, name, content_type, author, at, wider)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, made.ID, v.Number, v.Blob, v.Size, v.Name, v.ContentType, account(v.Author), at, v.Wider); err != nil {
					return err
				}
				result.Versions++
			}
			// A file that came in the trash (B-23: deleted in a wiki, where deleting keeps it) goes there alone, as the
			// deletion of one file does, from now on, so the time of the trash runs from the import, not from its old day.
			if n.Trashed {
				if o.Kind != KindFile || parent == "" {
					return fmt.Errorf("%s: only a file in a folder comes in the trash", o.Title)
				}
				if _, err := tx.Exec(ctx, "UPDATE objects SET deleted_at = now(), deleted_by = $2 WHERE id = $1", made.ID, rootOwner[parent]); err != nil {
					return err
				}
				result.Trashed++
			}
			for _, t := range n.Tables {
				if err := importTable(ctx, tx, made.ID, o.Owner, t); err != nil {
					return err
				}
			}
			for i, k := range n.Kids {
				if err := write(k, made.ID, i); err != nil {
					return err
				}
			}
			if parent != "" {
				return nil
			}
			role, user := n.Role, ""
			switch role {
			case RootTenant:
				var taken bool
				if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM file_roots WHERE role = 'tenant')").Scan(&taken); err != nil {
					return err
				}
				if taken {
					role = RootCollection
					result.Warnings = append(result.Warnings, fmt.Sprintf("%q: there is a folder of the tenant already, it came back as a collection", o.Title))
				}
			case RootUser:
				id, known := accounts[n.Login]
				var taken bool
				if known {
					if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM file_roots WHERE role = 'user' AND account = $1)", id).Scan(&taken); err != nil {
						return err
					}
				}
				if !known || taken {
					role = RootCollection
					result.Warnings = append(result.Warnings, fmt.Sprintf("%q of %s: no account without a folder of its own, it came back as a collection", o.Title, n.Login))
				} else {
					user = id
					if _, err := tx.Exec(ctx, "UPDATE objects SET owner = $2, private = true WHERE id = $1", made.ID, id); err != nil {
						return err
					}
				}
			default:
				role = RootCollection
			}
			quota := &n.Quota
			if n.Quota < 0 {
				quota = nil
			}
			result.Roots++
			if _, err = tx.Exec(ctx, "INSERT INTO file_roots (object, role, account, quota) VALUES ($1, $2, nullif($3, ''), $4)",
				made.ID, role, user, quota); err != nil {
				return err
			}
			// The files of a space find their space again, where it is here with the ID it had and has none yet (T-56).
			if n.Space != "" {
				tag, err := tx.Exec(ctx, `INSERT INTO space_files (space, root) SELECT id, $2 FROM objects
					WHERE id = $1 AND parent IS NULL AND kind = 'collection' AND area = 'docs' AND deleted_at IS NULL AND NOT private
					ON CONFLICT DO NOTHING`, n.Space, made.ID)
				if err != nil {
					return err
				}
				if tag.RowsAffected() == 0 {
					result.Warnings = append(result.Warnings, fmt.Sprintf("%q: the files of the space %s, which is not here or has files already; link them in the space",
						o.Title, n.Space))
				}
			}
			// The writers of a root come back as groups with the role edit (ADR-29).
			for _, group := range strings.Split(n.Writers, ",") {
				if group = strings.TrimSpace(group); group == "" {
					continue
				}
				groupID, err := groupNamed(ctx, tx, group)
				if err != nil {
					return err
				}
				if err := setGrant(ctx, tx, made.ID, ToGroup, groupID, RoleEdit, ""); err != nil {
					return err
				}
			}
			return nil
		}
		var position int
		if err := tx.QueryRow(ctx, "SELECT coalesce(max(position) + 1, 0) FROM objects WHERE parent IS NULL").Scan(&position); err != nil {
			return err
		}
		for i, root := range roots {
			if root.Kind != KindCollection {
				return fmt.Errorf("%s: a root is a collection", root.ID)
			}
			if err := write(root, "", position+i); err != nil {
				return err
			}
		}
		// The entries of rights once every root is what it becomes: nothing private, such as a folder of a user, gets any
		// (T-15).
		for _, m := range withEntries {
			private, err := isPrivate(ctx, tx, m.id)
			if err != nil {
				return err
			}
			if private {
				result.Warnings = append(result.Warnings, fmt.Sprintf("%s: its entries of rights were left out, as nothing private has any", m.n.Title))
				continue
			}
			for _, e := range m.n.Entries {
				if why := importEntry(ctx, tx, m.id, owner, e); why != "" {
					result.Warnings = append(result.Warnings, fmt.Sprintf("%s: the entry of %s was left out: %s", m.n.Title, holderName(e), why))
				}
			}
		}
		for _, a := range attachments {
			var page bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM objects WHERE id = $1 AND kind = 'page')", a.Page).Scan(&page); err != nil {
				return err
			}
			if !page {
				result.Warnings = append(result.Warnings, fmt.Sprintf("attachment %s of page %s: the page is not there, left out", a.ID, a.Page))
				continue
			}
			if !have(a.Blob) {
				return fmt.Errorf("attachment %s of page %s: blob %s is not in the store", a.ID, a.Page, a.Blob)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO blobs (sha256, size) VALUES ($1, $2) ON CONFLICT (tenant, sha256) DO NOTHING", a.Blob, a.Size); err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, `INSERT INTO attachments (page, id, blob, size, name, content_type, author, at, wider) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				ON CONFLICT (tenant, page, id) DO NOTHING`, a.Page, a.ID, a.Blob, a.Size, a.Name, a.ContentType, account(a.AuthorLogin), a.At, a.Wider)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				result.Warnings = append(result.Warnings, fmt.Sprintf("attachment %s of page %s: the page has one with this ID, left out", a.ID, a.Page))
				continue
			}
			var number int
			_, _ = fmt.Sscanf(a.ID, "a%d", &number)
			if _, err := tx.Exec(ctx, "UPDATE objects SET next_attachment = greatest(next_attachment, $2) WHERE id = $1", a.Page, number+1); err != nil {
				return err
			}
			result.Attachments++
		}
		// The reviewed folders last, once their files are in (T-122).
		if _, err := tx.Exec(ctx, "UPDATE objects SET reviewed = true WHERE id = ANY($1)", reviewed); err != nil {
			return err
		}
		return importWriting(ctx, tx, owner, modes, func(m madeMode) (string, string, string, string) {
			return m.id, m.kind, m.mode, m.title
		}, &result.Warnings)
	}
}
