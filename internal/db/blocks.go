// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// MaxBlock is the longest a block may be, in characters.
const MaxBlock = 100000

// ErrBlock is a block that is too long.
var ErrBlock = errors.New("a block has at most 100000 characters")

// Block is one piece of Markdown in a page, with an ID that stays with it (ADR-18, ADR-19).
type Block struct {
	ID   string
	Body string
	// Align is center or right, or empty for the left (ADR-16).
	Align string
}

// Version is one change of a block: its new text, or its deletion.
type Version struct {
	Number  int64
	Block   string
	Body    string
	Deleted bool
	// Author is the name of the account that wrote it, or for a version from the history of an imported wiki the name
	// of its author there with " (imported)" (T-109).
	Author string
	At     time.Time
	// Origin says where a copy came from or where moved text went (ADR-22).
	Origin string
	// Agent tells that an agent wrote it (ADR-33): the sign-in of its request was no session.
	Agent bool
}

// CreatePage makes an empty page inside parent, which the owner must see and may change.
func (db *DB) CreatePage(ctx context.Context, owner account.User, title, parent string) (Object, error) {
	p, err := db.Object(ctx, parent, owner.ID)
	if err != nil {
		return Object{}, err
	}
	// In a reviewed place a new page by an agent waits as a proposal (T-35).
	if err := db.proposePage(ctx, p, owner.ID, title, "", nil); err != nil {
		return Object{}, err
	}
	if err := db.mayDo(ctx, p, owner.ID, ActCreate); err != nil {
		return Object{}, err
	}
	return insertObject(ctx, db.pool, Object{Kind: KindPage, Title: title, Owner: owner.ID, Parent: parent})
}

// Blocks returns the blocks of a page the viewer may see, in their order.
func (db *DB) Blocks(ctx context.Context, pageID, viewer string) ([]Block, error) {
	if _, err := db.page(ctx, pageID, viewer); err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, "SELECT id, body, coalesce(align, '') FROM blocks WHERE page = $1 ORDER BY position", pageID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Block, error) {
		var b Block
		err := row.Scan(&b.ID, &b.Body, &b.Align)
		return b, err
	})
}

// HasBlocks tells whether an object of this kind is a list of blocks: a page, or a board of quick notes.
func HasBlocks(kind string) bool { return kind == KindPage || kind == KindNotes }

// page returns an object only if it is a list of blocks the viewer may see: a page, or a board of quick notes.
func (db *DB) page(ctx context.Context, pageID, viewer string) (Object, error) {
	o, err := db.Object(ctx, pageID, viewer)
	if err == nil && !HasBlocks(o.Kind) {
		err = ErrNotFound
	}
	return o, err
}

// change runs a change of the blocks of a page in one transaction, with the page locked, after checking that the viewer
// sees the page and may change it.
func (db *DB) change(ctx context.Context, pageID, viewer string, do func(tx pgx.Tx) error) error {
	return db.changeQuota(ctx, pageID, viewer, false, do)
}

// changeQuota is change; with quota it takes lockQuota before it locks the page (T-175). Every write of bytes takes the
// quota before it holds a page, as an upload does (its row in uploads holds its page for key share), so a change that
// writes bytes and took the page first met an upload into that page in a deadlock.
func (db *DB) changeQuota(ctx context.Context, pageID, viewer string, quota bool, do func(tx pgx.Tx) error) error {
	return db.changePages(ctx, pageID, viewer, quota, "", do)
}

// changePages is changeQuota that also locks the page other, for a move into it. Both pages are locked in the order of
// their IDs, in one statement (B-33): the page of the change first and the other after met a move the other way round
// in a deadlock. One that still meets a deadlock answers ErrTryAgain and changed nothing.
func (db *DB) changePages(ctx context.Context, pageID, viewer string, quota bool, other string, do func(tx pgx.Tx) error) error {
	o, err := db.page(ctx, pageID, viewer)
	if err != nil {
		return err
	}
	if err := db.mayDo(ctx, o, viewer, ActWrite); err != nil {
		return err
	}
	pages := []string{pageID}
	if other != "" && other != pageID {
		pages = append(pages, other)
	}
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if quota {
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockQuota); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = ANY ($1) ORDER BY id FOR UPDATE", pages); err != nil {
			return err
		}
		if err := holdSpace(ctx, tx, pageID); err != nil {
			return err
		}
		if err := do(tx); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE objects SET changed = now() WHERE id = $1", pageID)
		return err
	})
	if len(pages) > 1 && isDeadlock(err) {
		return ErrTryAgain
	}
	return err
}

func checkBody(body string) error {
	if len([]rune(body)) > MaxBlock {
		return ErrBlock
	}
	return nil
}

// AddBlock puts a new block after the block named by after, or first if after is empty. The block has its ID at once. A
// text that breaks a blocking writing rule is refused with a *RuleError (T-20).
func (db *DB) AddBlock(ctx context.Context, pageID, viewer, after, body string) (Block, error) {
	return db.AddBlockFrom(ctx, pageID, viewer, after, body, "")
}

// AddBlockFrom is AddBlock with the origin its version notes, such as where a pasted text was copied from (T-41).
func (db *DB) AddBlockFrom(ctx context.Context, pageID, viewer, after, body, origin string) (Block, error) {
	if err := checkBody(body); err != nil {
		return Block{}, err
	}
	if err := refuse("", body); err != nil {
		return Block{}, err
	}
	var b Block
	err := db.changeOrPropose(ctx, pageID, viewer, func(tx pgx.Tx) error {
		if err := roomForBytes(ctx, tx, int64(len(body))); err != nil {
			return err
		}
		position := 0
		if after != "" {
			if err := tx.QueryRow(ctx, "SELECT position + 1 FROM blocks WHERE page = $1 AND id = $2", pageID, after).Scan(&position); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
		}
		var next int
		if err := tx.QueryRow(ctx, "UPDATE objects SET next_block = next_block + 1 WHERE id = $1 RETURNING next_block - 1", pageID).Scan(&next); err != nil {
			return err
		}
		b = Block{ID: "b" + strconv.Itoa(next), Body: body}
		if _, err := tx.Exec(ctx, "UPDATE blocks SET position = position + 1 WHERE page = $1 AND position >= $2", pageID, position); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO blocks (page, id, position, body) VALUES ($1, $2, $3, $4)", pageID, b.ID, position, body); err != nil {
			return err
		}
		if err := syncRefs(ctx, tx, pageID, b.ID, body); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author, origin) VALUES ($1, $2, $3, $4, $5)", pageID, b.ID, body, viewer, origin); err != nil {
			return err
		}
		if err := mentionBlock(ctx, tx, pageID, b.ID, viewer, "", body); err != nil {
			return err
		}
		return noteChange(ctx, tx, pageID, b.ID, [2]string{})
	}, func(tx pgx.Tx) error {
		// In a reviewed place the new block waits as a proposal, with the ID it will get (T-35).
		if after != "" {
			if err := tx.QueryRow(ctx, "SELECT 1 FROM blocks WHERE page = $1 AND id = $2", pageID, after).Scan(new(int)); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
		}
		id, err := newBlockID(ctx, tx, pageID)
		if err != nil {
			return err
		}
		b = Block{ID: id, Body: body}
		return storeBlockPlans(ctx, tx, pageID, viewer, []blockPlan{{Block: id, Body: &body, After: &after}})
	})
	return b, err
}

// maxCopiedFrom is how many places the origin of one pasted change names at most.
const maxCopiedFrom = 20

// CopiedFrom is the origin of a version whose text was pasted from blocks of pages (T-41): "copy of <page>#b3, version
// 4", the places separated by "; ", each with the number of versions its block has now. Only blocks the viewer sees are
// named, so an origin claims nothing the viewer could not have copied; any other address, of a block that is not there
// or of anything else, is left out, and nothing left is no origin. The copy stays a copy (ADR-22): nothing else ties it
// to its source.
func (db *DB) CopiedFrom(ctx context.Context, viewer string, refs []string) string {
	var out []string
	seen := map[string]bool{}
	for _, ref := range refs {
		if len(out) == maxCopiedFrom {
			break
		}
		a, ok := ParseAddress(ref)
		if !ok || a.Block == "" || a.Sub != "" || IsTableID(a.Block) || seen[a.String()] {
			continue
		}
		seen[a.String()] = true
		if _, err := db.page(ctx, a.Object, viewer); err != nil {
			continue
		}
		var n int
		err := db.pool.QueryRow(ctx, `SELECT count(*) FROM block_versions
			WHERE page = $1 AND block = $2 AND EXISTS (SELECT 1 FROM blocks WHERE page = $1 AND id = $2)`, a.Object, a.Block).Scan(&n)
		if err != nil || n == 0 {
			continue
		}
		out = append(out, a.String()+", version "+strconv.Itoa(n))
	}
	if len(out) == 0 {
		return ""
	}
	return "copy of " + strings.Join(out, "; ")
}

// MoveBlock puts a block after the block named by after, or first if after is empty. Its text and ID stay, so no version is
// made; the order is written anew as 0, 1, 2, ...
func (db *DB) MoveBlock(ctx context.Context, pageID, blockID, viewer, after string) error {
	if after == blockID {
		return ErrPlace
	}
	return db.changeOrPropose(ctx, pageID, viewer, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT id FROM blocks WHERE page = $1 ORDER BY position, id", pageID)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		from := slices.Index(ids, blockID)
		if from < 0 || (after != "" && !slices.Contains(ids, after)) {
			return ErrNotFound
		}
		ids = slices.Delete(ids, from, from+1)
		to := 0
		if after != "" {
			to = slices.Index(ids, after) + 1
		}
		ids = slices.Insert(ids, to, blockID)
		_, err = tx.Exec(ctx, "UPDATE blocks b SET position = o.n - 1 FROM unnest($2::text[]) WITH ORDINALITY o(id, n) WHERE b.page = $1 AND b.id = o.id", pageID, ids)
		return err
	}, func(tx pgx.Tx) error {
		// In a reviewed place the new place waits as a proposal (T-35).
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM blocks WHERE page = $1 AND id = ANY ($2::text[])", pageID, []string{blockID, after}).Scan(&n); err != nil {
			return err
		}
		want := 1
		if after != "" {
			want = 2
		}
		if n != want {
			return ErrNotFound
		}
		head, err := headOf(ctx, tx, pageID, blockID)
		if err != nil {
			return err
		}
		return storeBlockPlans(ctx, tx, pageID, viewer, []blockPlan{{Block: blockID, Base: head, Keep: true, After: &after}})
	})
}

// EditBlock gives a block new text and keeps the change as a version. The same text again makes no version. A part in
// use that the new text takes away needs a way (ADR-22): without one the change answers *InUse.
func (db *DB) EditBlock(ctx context.Context, pageID, blockID, viewer, body string) (Block, error) {
	return db.EditBlockWays(ctx, pageID, blockID, viewer, body, nil)
}

// EditBlockWays is EditBlock with the ways chosen for parts in use that the new text takes away, by target ("b3.t2") or
// for all ("*").
func (db *DB) EditBlockWays(ctx context.Context, pageID, blockID, viewer, body string, ways map[string]Way) (Block, error) {
	return db.EditBlockFrom(ctx, pageID, blockID, viewer, body, ways, "")
}

// EditBlockFrom is EditBlockWays with the origin the new version notes, such as where a pasted text was copied from
// (T-41).
func (db *DB) EditBlockFrom(ctx context.Context, pageID, blockID, viewer, body string, ways map[string]Way, origin string) (Block, error) {
	if err := checkBody(body); err != nil {
		return Block{}, err
	}
	if err := refuse(blockID, body); err != nil {
		return Block{}, err
	}
	err := db.changeOrPropose(ctx, pageID, viewer, func(tx pgx.Tx) error {
		return db.editBlock(ctx, tx, pageID, blockID, viewer, body, ways, origin)
	}, func(tx pgx.Tx) error {
		// In a reviewed place the new text waits as a proposal (T-35); the same text again proposes nothing.
		var old string
		if err := tx.QueryRow(ctx, "SELECT body FROM blocks WHERE page = $1 AND id = $2", pageID, blockID).Scan(&old); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if old == body {
			return nil
		}
		head, err := headOf(ctx, tx, pageID, blockID)
		if err != nil {
			return err
		}
		return storeBlockPlans(ctx, tx, pageID, viewer, []blockPlan{{Block: blockID, Base: head, Body: &body}})
	})
	return Block{ID: blockID, Body: body}, err
}

// editBlock is the change of EditBlockWays inside the transaction of a change of the page.
func (db *DB) editBlock(ctx context.Context, tx pgx.Tx, pageID, blockID, viewer, body string, ways map[string]Way, origin string) error {
	var old string
	if err := tx.QueryRow(ctx, "SELECT body FROM blocks WHERE page = $1 AND id = $2", pageID, blockID).Scan(&old); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if old == body {
		return nil
	}
	if err := roomForBytes(ctx, tx, int64(len(body)-len(old))); err != nil {
		return err
	}
	gone, err := lostByEdit(ctx, tx, pageID, blockID, old, body)
	if err != nil {
		return err
	}
	if err := db.settle(ctx, tx, pageID, viewer, gone, ways, false); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE blocks SET body = $3 WHERE page = $1 AND id = $2", pageID, blockID, body); err != nil {
		return err
	}
	if err := syncRefs(ctx, tx, pageID, blockID, body); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author, origin) VALUES ($1, $2, $3, $4, $5)", pageID, blockID, body, viewer, origin); err != nil {
		return err
	}
	if err := mentionBlock(ctx, tx, pageID, blockID, viewer, old, body); err != nil {
		return err
	}
	return noteChange(ctx, tx, pageID, blockID, [2]string{})
}

// DeleteBlock takes a block out of its page. Its versions stay, and its ID is not given out again. A block that something
// embeds, or a part or the section of it, needs a way (ADR-22): without one it answers *InUse.
func (db *DB) DeleteBlock(ctx context.Context, pageID, blockID, viewer string) error {
	return db.DeleteBlockWays(ctx, pageID, blockID, viewer, nil)
}

// DeleteBlockWays is DeleteBlock with the way chosen for the block in use, its parts and its section ("*").
func (db *DB) DeleteBlockWays(ctx context.Context, pageID, blockID, viewer string, ways map[string]Way) error {
	return db.changeOrPropose(ctx, pageID, viewer, func(tx pgx.Tx) error {
		return db.deleteBlock(ctx, tx, pageID, blockID, viewer, ways)
	}, func(tx pgx.Tx) error {
		// In a reviewed place the deletion waits as a proposal (T-35); what becomes of its uses the person decides then.
		head, err := headOf(ctx, tx, pageID, blockID)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT 1 FROM blocks WHERE page = $1 AND id = $2", pageID, blockID).Scan(new(int)); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		return storeBlockPlans(ctx, tx, pageID, viewer, []blockPlan{{Block: blockID, Base: head}})
	})
}

// deleteBlock is the change of DeleteBlockWays inside the transaction of a change of the page.
func (db *DB) deleteBlock(ctx context.Context, tx pgx.Tx, pageID, blockID, viewer string, ways map[string]Way) error {
	gone, err := lostByDelete(ctx, tx, pageID, blockID)
	if err != nil {
		return err
	}
	if err := db.settle(ctx, tx, pageID, viewer, gone, ways, false); err != nil {
		return err
	}
	near, err := neighbours(ctx, tx, pageID, blockID)
	if err != nil {
		return err
	}
	var old string
	if err := tx.QueryRow(ctx, "DELETE FROM blocks WHERE page = $1 AND id = $2 RETURNING body", pageID, blockID).Scan(&old); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author) VALUES ($1, $2, NULL, $3)", pageID, blockID, viewer); err != nil {
		return err
	}
	if err := mentionBlock(ctx, tx, pageID, blockID, viewer, old, ""); err != nil {
		return err
	}
	return noteChange(ctx, tx, pageID, blockID, near)
}

// neighbours are the blocks that stand before and after a block of a page, empty at the start and the end.
func neighbours(ctx context.Context, tx pgx.Tx, pageID, blockID string) ([2]string, error) {
	var near [2]string
	err := tx.QueryRow(ctx, `SELECT
		coalesce((SELECT b.id FROM blocks b WHERE b.page = $1 AND b.position < x.position ORDER BY b.position DESC LIMIT 1), ''),
		coalesce((SELECT b.id FROM blocks b WHERE b.page = $1 AND b.position > x.position ORDER BY b.position LIMIT 1), '')
		FROM blocks x WHERE x.page = $1 AND x.id = $2`, pageID, blockID).Scan(&near[0], &near[1])
	if errors.Is(err, pgx.ErrNoRows) {
		return near, nil
	}
	return near, err
}

// Versions returns the latest changes of a page, newest first. They hold what was taken out, so only whoever may edit
// the page reads them (ADR-29), and those from before it was opened up to more readers only its owner and its managers
// (T-40).
func (db *DB) Versions(ctx context.Context, pageID, viewer string, limit int) ([]Version, error) {
	// The versions are part of the review, which people do in every mode of a place (T-187).
	ctx = reviewing(ctx)
	p, err := db.page(ctx, pageID, viewer)
	if err != nil {
		return nil, err
	}
	if err := db.mayDo(ctx, p, viewer, ActWrite); err != nil {
		return nil, err
	}
	horizon, err := db.Horizon(ctx, pageID, viewer)
	if err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `
		SELECT v.version, v.block, coalesce(v.body, ''), v.body IS NULL,
			CASE WHEN v.origin_author <> '' THEN v.origin_author || ' (imported)' ELSE coalesce(a.name, v.author) END, v.at, v.origin, v.agent
		FROM block_versions v LEFT JOIN accounts a ON a.id = v.author
		WHERE v.page = $1 AND v.at >= $3 ORDER BY v.version DESC LIMIT $2`, pageID, limit, horizon)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Version, error) {
		var v Version
		err := row.Scan(&v.Number, &v.Block, &v.Body, &v.Deleted, &v.Author, &v.At, &v.Origin, &v.Agent)
		return v, err
	})
}

// MayReview tells whether the viewer may check and take back what agents changed on an object, for showing the means to
// do so: the right to write, also where only agents write (T-187). Each check and taking back checks again.
func (db *DB) MayReview(ctx context.Context, o Object, viewer string) bool {
	if requestAgent(ctx) {
		return false
	}
	return db.MayEdit(reviewing(ctx), o, viewer)
}

// MayEdit tells whether the viewer may change an object, for showing the means to do so. Each change checks again.
func (db *DB) MayEdit(ctx context.Context, o Object, viewer string) bool {
	ok, err := db.May(ctx, o.ID, viewer, ActWrite)
	return err == nil && ok
}
