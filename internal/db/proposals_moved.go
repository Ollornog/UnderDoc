// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/markdown"
)

// Proposals of what moves in and out of reviewed places (T-124, docs/page-kinds.md#reviewed-folders): a page or folder
// an agent moves across the border of a reviewed place, and a block or a section it moves between pages of which one is
// human documentation of a reviewed place. Since T-35 each was refused; each waits now as a proposal, which a person
// accepts through the same door, as themselves. Restores from the trash still refuse an agent there (ops restore and
// removed are known, none is kept yet).

// blockMovePayload is where a proposal of a block or a section moves it: the page and the block it comes after there.
type blockMovePayload struct {
	To    string `json:"to"`
	After string `json:"after"`
}

// movedWas is what a proposal of a move into a reviewed place remembers: where the object lay, and a digest of it and
// everything below it, since it lies free until the move and the agent may change it meanwhile.
type movedWas struct {
	Parent string `json:"parent"`
	Tree   string `json:"tree"`
}

// sectionBlock is a block a proposal moves, with its latest version.
type sectionBlock struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
}

// rowsQueryer is what runs a query of many rows: the pool or a transaction.
type rowsQueryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// treeDigest is a digest of an object and everything below it: each row of the object, its blocks, its latest version,
// its attachments, its file versions and notes. Any change of any of them changes it.
func treeDigest(ctx context.Context, q execer, objectID string) (string, error) {
	var digest string
	err := q.QueryRow(ctx, `WITH RECURSIVE down AS (
			SELECT id, 0 AS depth FROM objects WHERE id = $1
			UNION ALL SELECT c.id, down.depth + 1 FROM objects c JOIN down ON c.parent = down.id WHERE down.depth < 1000
		) SELECT md5(coalesce(string_agg(concat_ws('|', to_jsonb(o)::text,
				(SELECT string_agg(md5(to_jsonb(b)::text), ',' ORDER BY b.id) FROM blocks b WHERE b.page = o.id),
				(SELECT max(v.version)::text FROM block_versions v WHERE v.page = o.id),
				(SELECT string_agg(md5(to_jsonb(a)::text), ',' ORDER BY a.id) FROM attachments a WHERE a.page = o.id),
				(SELECT max(f.number)::text FROM file_versions f WHERE f.file = o.id),
				(SELECT md5(to_jsonb(n)::text) FROM file_notes n WHERE n.file = o.id)), ',' ORDER BY o.id), ''))
		FROM objects o JOIN down ON down.id = o.id`, objectID).Scan(&digest)
	return digest, err
}

// movedFrom reads what a proposal of a move saw: a parent alone (it lay in a reviewed place), or the parent with the
// digest of what it moves into one. It reports false for what it cannot read.
func movedFrom(was []byte) (movedWas, bool) {
	var w movedWas
	if json.Unmarshal(was, &w.Parent) == nil {
		return w, true
	}
	return w, json.Unmarshal(was, &w) == nil && w.Tree != ""
}

// wasOfMove is wasOf for a move: where the object lies, and for one outside every reviewed place (a move into one) the
// digest of what it holds as well.
func wasOfMove(ctx context.Context, q execer, o Object) (any, error) {
	in, err := inReviewed(ctx, q, o.ID)
	if err != nil || in {
		return o.Parent, err
	}
	digest, err := treeDigest(ctx, q, o.ID)
	return movedWas{Parent: o.Parent, Tree: digest}, err
}

// crossingMove turns the move of an agent across the border of a reviewed place (crossesReview: human documentation
// into it, or a folder holding some into or out of it) into a proposal of what moves (T-124), with the rights the move
// needs; to or from the top stays refused.
func (db *DB) crossingMove(ctx context.Context, o Object, viewer, parent, after string) error {
	if parent == "" || o.Parent == "" {
		return ErrReviewed
	}
	p, err := db.Object(ctx, parent, viewer)
	if err != nil {
		return err
	}
	if err := db.mayDecide(ctx, o, viewer, ActDelete); err != nil {
		return err
	}
	if err := db.mayDecide(ctx, p, viewer, ActCreate); err != nil {
		return err
	}
	if IsDivider(p.Kind) || p.Area != o.Area || p.Kind == KindFile {
		return ErrPlace
	}
	if err := db.agentNoWider(ctx, []string{o.ID}, parent, true); err != nil {
		return err
	}
	return db.keepProposal(ctx, o, viewer, ProposeMove, movePayload{Parent: parent, After: after})
}

// proposeBlockMove turns the move of a block, or of the section it opens, by an agent between two pages of which one is
// human documentation of a reviewed place into a proposal of the page it leaves (T-124): there whoever may change it
// sees the text it takes. The agent must be allowed to change both pages and publish nothing by it (B-5). It answers nil
// where nothing waits, and the caller moves.
func (db *DB) proposeBlockMove(ctx context.Context, pageID, blockID, viewer, toPage, after string, section bool) error {
	if !requestAgent(ctx) {
		return nil
	}
	from, err := db.page(ctx, pageID, viewer)
	if err != nil {
		return err
	}
	to, err := db.page(ctx, toPage, viewer)
	if err != nil {
		return err
	}
	waitFrom, err := proposes(ctx, db.pool, from)
	if err != nil {
		return err
	}
	waitTo, err := proposes(ctx, db.pool, to)
	if err != nil || (!waitFrom && !waitTo) {
		return err
	}
	for _, o := range []Object{from, to} {
		if err := db.mayDecide(ctx, o, viewer, ActWrite); err != nil {
			return err
		}
	}
	if err := db.agentNoWider(ctx, []string{pageID}, toPage, false); err != nil {
		return err
	}
	if after != "" {
		var there bool
		if err := db.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM blocks WHERE page = $1 AND id = $2)", toPage, after).Scan(&there); err != nil {
			return err
		}
		if !there {
			return ErrNotFound
		}
	}
	op := ProposeBlockMove
	if section {
		op = ProposeSection
	}
	raw, err := json.Marshal(blockMovePayload{To: toPage, After: after})
	if err != nil {
		return err
	}
	var id int64
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockReviewed); err != nil {
			return err
		}
		blocks, err := movedBlocks(ctx, tx, pageID, blockID, section)
		if err != nil {
			return err
		}
		was, err := json.Marshal(blocks)
		if err != nil {
			return err
		}
		if err := roomForProposals(ctx, tx, pageID, viewer); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM proposals WHERE object = $1 AND op = $2 AND block = $3 AND author = $4", pageID, op, blockID, viewer); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO proposals (object, op, block, base, payload, author, wider, was)
			VALUES ($1, $2, $3, nullif($4, 0), $5, $6, $7, $8) RETURNING id`,
			pageID, op, blockID, blocks[0].Version, raw, viewer, requestWider(ctx), was).Scan(&id); err != nil {
			return err
		}
		return withinStorage(ctx, tx)
	})
	if err != nil {
		return err
	}
	return &Proposed{Object: pageID, IDs: []int64{id}}
}

// movedBlocks are the blocks a move of a block takes, or of the section it opens, with their latest versions, in their
// order; ErrNotFound when the block is gone.
func movedBlocks(ctx context.Context, q rowsQueryer, pageID, blockID string, section bool) ([]sectionBlock, error) {
	rows, err := q.Query(ctx, `SELECT b.id, b.body, coalesce((SELECT max(version) FROM block_versions v WHERE v.page = b.page AND v.block = b.id), 0)
		FROM blocks b WHERE b.page = $1 ORDER BY b.position, b.id`, pageID)
	if err != nil {
		return nil, err
	}
	type row struct {
		id, body string
		version  int64
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		err := r.Scan(&x.id, &x.body, &x.version)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	start := slices.IndexFunc(all, func(x row) bool { return x.id == blockID })
	if start < 0 {
		return nil, ErrNotFound
	}
	end := start + 1
	if section {
		bodies := make([]string, 0, len(all)-start)
		for _, x := range all[start:] {
			bodies = append(bodies, x.body)
		}
		end = start + max(markdown.SectionEnd(bodies), 1)
	}
	out := make([]sectionBlock, 0, end-start)
	for _, x := range all[start:end] {
		out = append(out, sectionBlock{ID: x.id, Version: x.version})
	}
	return out, nil
}

// sameBlocks checks, in the transaction of a move with the page locked, that what it moves is what the agent proposed to
// move (T-124): the same blocks in their latest versions.
func sameBlocks(ctx context.Context, tx pgx.Tx, pageID, blockID string, section bool, seen []sectionBlock) error {
	if seen == nil {
		return nil
	}
	now, err := movedBlocks(ctx, tx, pageID, blockID, section)
	if errors.Is(err, ErrNotFound) || err == nil && !slices.Equal(now, seen) {
		return ErrProposalStale
	}
	return err
}

// describeMoved says what a proposal of a move of blocks brings, and whether it is stale; a restore is not proposed yet
// and is hidden.
func (db *DB) describeMoved(ctx context.Context, o Object, viewer, op, item string, payload, was []byte, s shown) (shown, error) {
	if op != ProposeBlockMove && op != ProposeSection {
		s.hidden = true
		return s, nil
	}
	var v blockMovePayload
	if err := json.Unmarshal(payload, &v); err != nil {
		return s, err
	}
	s.value = db.placeTitle(ctx, v.To, viewer)
	var seen []sectionBlock
	if err := json.Unmarshal(was, &seen); err != nil {
		return s, err
	}
	now, err := movedBlocks(ctx, db.pool, o.ID, item, op == ProposeSection)
	if errors.Is(err, ErrNotFound) {
		s.stale = true
		return s, nil
	}
	if err != nil {
		return s, err
	}
	s.stale = !slices.Equal(now, seen)
	var there bool
	if err := db.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM objects WHERE id = $1 AND deleted_at IS NULL) AND ($2 = '' OR EXISTS (SELECT 1 FROM blocks WHERE page = $1 AND id = $2))",
		v.To, v.After).Scan(&there); err != nil {
		return s, err
	}
	s.stale = s.stale || !there
	ids := make([]string, len(now))
	for i, b := range now {
		ids[i] = b.ID
	}
	rows, err := db.pool.Query(ctx, "SELECT id, body FROM blocks WHERE page = $1 AND id = ANY ($2) ORDER BY position, id", o.ID, ids)
	if err != nil {
		return s, err
	}
	s.blocks, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Block, error) {
		var b Block
		err := r.Scan(&b.ID, &b.Body)
		return b, err
	})
	return s, err
}

// applyMoved makes the move a proposal holds, as the viewer, through the door a person uses, with the check that it
// moves what the agent saw inside its transaction.
func (db *DB) applyMoved(ctx context.Context, p proposalRow, o Object, viewer string, _ map[string]Way, _ *string) error {
	if p.op != ProposeBlockMove && p.op != ProposeSection {
		return ErrNotFound
	}
	var v blockMovePayload
	if err := json.Unmarshal(p.payload, &v); err != nil {
		return err
	}
	var seen []sectionBlock
	if err := json.Unmarshal(p.was, &seen); err != nil || len(seen) == 0 {
		return ErrProposalStale
	}
	if p.op == ProposeSection {
		_, err := db.moveSectionTo(ctx, o.ID, p.block, viewer, v.To, v.After, seen)
		return err
	}
	_, err := db.moveBlockTo(ctx, o.ID, p.block, viewer, v.To, v.After, seen)
	return err
}
