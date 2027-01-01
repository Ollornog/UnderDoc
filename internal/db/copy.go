// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// MaxCopy is how many objects one copy makes at most, so copying a large tree stays a deliberate act.
const MaxCopy = 500

// copyLimit is MaxCopy, lowered by a test.
var copyLimit = MaxCopy

// MaxAgentCopy is how many objects one copy by an agent makes at most (B-8): each copy is checked against its original
// for every account that reads where it goes, so an agent copies a chapter, not a whole space.
const MaxAgentCopy = 100

// ErrTooMany is a copy of more than MaxCopy objects, or by an agent of more than MaxAgentCopy.
var ErrTooMany = errors.New("too much to copy at once")

// copyTitle is the title of the top copy: the original's, marked as a copy, within the length a title may have.
func copyTitle(title string) string {
	const mark = " (copy)"
	r := []rune(title)
	if len(r)+len([]rune(mark)) > 200 {
		r = r[:200-len([]rune(mark))]
	}
	return string(r) + mark
}

// fileCopyTitle marks a file as a copy before its extension, so it keeps its type: "plan (copy).pdf".
func fileCopyTitle(name string) string {
	base, ext := name, ""
	if i := strings.LastIndex(name, "."); i > 0 && len([]rune(name[i:])) <= 16 {
		base, ext = name[:i], name[i:]
	}
	return copyTitle(base) + ext
}

// Copy duplicates an object with everything below it that the viewer sees into parent, after the entry named by after
// or first. The viewer must be allowed to change the parent (ADR-20); the copies belong to the viewer, pages keep their
// blocks with their IDs, and the top copy is marked as a copy in its title. Only a collection stands at the top, and
// nothing is copied into itself.
func (db *DB) Copy(ctx context.Context, objectID, viewer, parent, after string) (Object, error) {
	o, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return Object{}, err
	}
	if parent == "" && (o.Kind != KindCollection || o.Area == AreaFiles) {
		return Object{}, ErrPlace
	}
	// A copy at the top is a new space (B-3).
	if parent == "" {
		if err := maySpace(ctx, viewer); err != nil {
			return Object{}, err
		}
	}
	if parent != "" {
		p, err := db.Object(ctx, parent, viewer)
		if err != nil {
			return Object{}, err
		}
		if err := db.mayDo(ctx, p, viewer, ActCreate); err != nil {
			return Object{}, err
		}
		if holdsNothing(p.Kind) || p.Area != o.Area {
			return Object{}, ErrPlace
		}
		for x := p; ; {
			if x.ID == objectID {
				return Object{}, ErrPlace
			}
			if x.Parent == "" {
				break
			}
			if x, err = db.Object(ctx, x.Parent, viewer); err != nil {
				return Object{}, err
			}
		}
	}
	// What is copied is read first, as the viewer sees it, so the copy is finite and leaves out what they may not see.
	type node struct {
		o    Object
		kids []*node
		// tools tells that the web tools of this place go with it (T-89); an agent copies none.
		tools bool
	}
	count := 0
	// size is what the copies of files and attachments add to the store's count, checked against the quotas.
	var size int64
	// toolSize is what the versions of web tools the copy brings add to the tenant.
	var toolSize int64
	var read func(o Object) (*node, error)
	read = func(o Object) (*node, error) {
		if count++; count > copyLimit || requestAgent(ctx) && count > MaxAgentCopy {
			return nil, ErrTooMany
		}
		n := &node{o: o}
		var more int64
		if err := db.pool.QueryRow(ctx, `SELECT coalesce((SELECT size FROM file_versions WHERE file = $1 ORDER BY number DESC LIMIT 1), 0)
			+ coalesce((SELECT sum(size) FROM attachments a WHERE page = $1 AND `+attachmentNow+`), 0)`, o.ID).Scan(&more); err != nil {
			return nil, err
		}
		size += more
		if (o.Kind == KindCollection || o.Kind == KindFolder) && o.Area == AreaDocs && !requestAgent(ctx) {
			var tools int
			var bytes int64
			if err := db.pool.QueryRow(ctx, `SELECT count(*), coalesce(sum(v.size), 0) FROM web_tools t CROSS JOIN LATERAL
				(SELECT size FROM web_tool_versions WHERE tool = t.id ORDER BY number DESC LIMIT 1) v WHERE t.place = $1`, o.ID).Scan(&tools, &bytes); err != nil {
				return nil, err
			}
			toolSize += bytes
			// A tool counts as much as an object.
			if count += tools; count > copyLimit {
				return nil, ErrTooMany
			}
			n.tools = tools > 0
		}
		kids, err := db.Children(ctx, o.ID, viewer)
		if err != nil {
			return nil, err
		}
		for _, k := range kids {
			c, err := read(k)
			if err != nil {
				return nil, err
			}
			n.kids = append(n.kids, c)
		}
		return n, nil
	}
	tree, err := read(o)
	if err != nil {
		return Object{}, err
	}
	var top Object
	root := ""
	if o.Area == AreaFiles {
		if root, err = rootOf(ctx, db.pool, parent); err != nil {
			return Object{}, err
		}
	}
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if size > 0 || toolSize > 0 {
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockQuota); err != nil {
				return err
			}
		}
		if size > 0 {
			if err := db.checkRoom(ctx, tx, root, size); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockBlobs); err != nil {
				return err
			}
		}
		position, err := place(ctx, tx, parent, after)
		if err != nil {
			return err
		}
		// Each original with its copy, for the check of an agent's copy below.
		var originals, copies []string
		var write func(n *node, parent, title string) (Object, error)
		write = func(n *node, parent, title string) (Object, error) {
			// A copy at the top is a new collection of the viewer, theirs alone until they share it (ADR-29, 2026-11-19);
			// below it, each copy keeps the role its original grants the whole tenant.
			access := n.o.Access
			if parent == "" {
				access = ""
			}
			made, err := insertObject(ctx, tx, Object{Kind: n.o.Kind, Title: title, Description: n.o.Description, Tags: n.o.Tags, Owner: viewer,
				Parent: parent, Access: access, Private: n.o.Private && parent == "", Width: n.o.Width, Contents: n.o.Contents, PageKind: n.o.PageKind})
			if err != nil {
				return Object{}, err
			}
			originals, copies = append(originals, n.o.ID), append(copies, made.ID)
			// The counters of blocks and attachments and the fields of a page (T-65, T-79) go with the copy; a network plan
			// names its files by address, so the copy shows the same files to whoever may read them.
			if _, err := tx.Exec(ctx, `UPDATE objects SET (next_block, next_attachment, fields) =
				(SELECT next_block, next_attachment, fields FROM objects WHERE id = $2) WHERE id = $1`, made.ID, n.o.ID); err != nil {
				return Object{}, err
			}
			// Attachments go with their page, and its blocks show the copies (ADR-28): those of what stands now, today's
			// text or no version (attachmentNow). One only old versions showed would be in no history in the copy, which
			// takes no versions along, so every reader of the copy would see it (T-67).
			if _, err := tx.Exec(ctx, `INSERT INTO blocks (page, id, position, body, align)
				SELECT $1, id, position, replace(body, $3, $4), align FROM blocks WHERE page = $2`,
				made.ID, n.o.ID, AttachmentPath(n.o.ID, ""), AttachmentPath(made.ID, "")); err != nil {
				return Object{}, err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO attachments (page, id, blob, size, name, content_type, author, wider)
				SELECT $1, id, blob, size, name, content_type, $3, wider FROM attachments a WHERE page = $2 AND `+attachmentNow,
				made.ID, n.o.ID, viewer); err != nil {
				return Object{}, err
			}
			// A list goes with its fields and the rows as they stand (T-107).
			if n.o.Kind == KindList {
				if err := copyList(ctx, tx, n.o.ID, made.ID, viewer); err != nil {
					return Object{}, err
				}
			}
			// A saved search goes with its query (T-207); a hit is never kept, so there is nothing else.
			if _, err := tx.Exec(ctx, "INSERT INTO saved_searches (object, query) SELECT $1, query FROM saved_searches WHERE object = $2", made.ID, n.o.ID); err != nil {
				return Object{}, err
			}
			// A bookmark goes with its address, what was said of it and when it was made (B-49).
			if _, err := tx.Exec(ctx, "INSERT INTO bookmarks (object, url, description, added) SELECT $1, url, description, added FROM bookmarks WHERE object = $2", made.ID, n.o.ID); err != nil {
				return Object{}, err
			}
			// A copy of a file starts with the content it has now; its history stays with the original.
			if _, err := tx.Exec(ctx, `INSERT INTO file_versions (file, number, blob, size, name, content_type, author, wider)
				SELECT $1, 1, blob, size, $3, content_type, $4, wider FROM file_versions WHERE file = $2 ORDER BY number DESC LIMIT 1`,
				made.ID, n.o.ID, title, viewer); err != nil {
				return Object{}, err
			}
			// The text the browser read of that content goes with it (M14): it was given by someone who may change the
			// original, as its notes were.
			if _, err := tx.Exec(ctx, `INSERT INTO file_browser_texts (file, blob, text, author, at)
				SELECT $1, t.blob, t.text, t.author, t.at FROM file_browser_texts t
				WHERE t.file = $2 AND t.blob = (SELECT blob FROM file_versions WHERE file = $2 ORDER BY number DESC LIMIT 1)`,
				made.ID, n.o.ID); err != nil {
				return Object{}, err
			}
			// The notes and the summary of a file go with it (T-86); the summary stays for the version it was written for.
			// What an import kept in its record for a field that looked like a password is not copied: the copy has no record.
			// Copying is no check: the marks of agents' writes go with them (T-88).
			if _, err := tx.Exec(ctx, `INSERT INTO file_notes (file, notes, summary, summary_ai, summary_for, changed_by, notes_wider, summary_wider)
				SELECT $1, notes, summary, summary_ai, summary_for, $3, notes_wider, summary_wider FROM file_notes WHERE file = $2 AND (notes <> '' OR summary <> '')`,
				made.ID, n.o.ID, viewer); err != nil {
				return Object{}, err
			}
			if _, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author) SELECT page, id, body, $2 FROM blocks WHERE page = $1 ORDER BY position", made.ID, viewer); err != nil {
				return Object{}, err
			}
			// Copying is no check (T-110): the hints of changes by agents go with their blocks. In the copy the block is new,
			// without a text before; the hint keeps for whom the agent worked and when. Blocks an agent took out are not in the
			// copy, so neither are their hints.
			if _, err := tx.Exec(ctx, `INSERT INTO ai_changes (page, block, head, wider, at, author)
				SELECT $1, c.block, v.version, c.wider, c.at, coalesce(nullif(c.author, ''), h.author)
				FROM ai_changes c JOIN block_versions h ON h.version = c.head
				JOIN block_versions v ON v.page = $1 AND v.block = c.block
				WHERE c.page = $2`, made.ID, n.o.ID); err != nil {
				return Object{}, err
			}
			// A copy an agent makes is a write of an agent (T-128): every block of the copy carries the hint, as a block the
			// agent made, where a change of an agent would (human documentation, or after reading narrower content). A hint
			// the original had keeps for whom and when (T-110).
			if requestAgent(ctx) {
				if _, err := tx.Exec(ctx, `INSERT INTO ai_changes (page, block, head, wider)
					SELECT $1, v.block, v.version, $3 FROM block_versions v JOIN objects o ON o.id = v.page
					WHERE v.page = $1 AND ($3 OR o.kind = 'page' AND o.page_kind = ANY($2))
					ON CONFLICT (tenant, page, block) DO UPDATE SET wider = ai_changes.wider OR EXCLUDED.wider`,
					made.ID, pagekind.PeopleKinds, requestWider(ctx)); err != nil {
					return Object{}, err
				}
			}
			if _, err := tx.Exec(ctx, "INSERT INTO refs (page, block, target, target_block) SELECT $1, block, target, target_block FROM refs WHERE page = $2", made.ID, n.o.ID); err != nil {
				return Object{}, err
			}
			if n.tools {
				if err := copyTools(ctx, tx, n.o.ID, made.ID, viewer); err != nil {
					return Object{}, err
				}
			}
			for _, k := range n.kids {
				if _, err := write(k, made.ID, k.o.Title); err != nil {
					return Object{}, err
				}
			}
			return made, nil
		}
		title := copyTitle(o.Title)
		if o.Kind == KindFile {
			title = fileCopyTitle(o.Title)
		}
		if top, err = write(tree, parent, title); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE objects SET position = $2 WHERE id = $1", top.ID, position); err != nil {
			return err
		}
		top.Position = position
		// An agent publishes nothing by copying it either (B-5). A copy keeps of its original only the role it grants the
		// whole tenant, not its entries for persons or groups, its denies or a break of its inheritance (B-6), so the
		// copies are compared with their originals as they stand in this transaction, each with its own (B-7).
		if err := agentCopiesNoWider(ctx, tx, originals, copies, parent, viewer); err != nil {
			return err
		}
		if toolSize > 0 {
			return db.withinQuota(ctx, tx)
		}
		return withinStorage(ctx, tx)
	})
	return top, err
}
