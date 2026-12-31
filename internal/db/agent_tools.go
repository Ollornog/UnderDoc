// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/markdown"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// What the second round of MCP tools needs of the database (T-37, ADR-34): the page as it stood at a version, for the
// diff of a conflict; moving a whole section; the pages of a kind, for a filter of the search; the text of an attachment.
// Every function decides with the one check of rights, as the browser does.

// BlocksAt returns the blocks of a page as they stood at version (PageVersion), in the order of the page today, blocks
// deleted since after them. A conflict answers with the diff between that and now (T-37), so the agent does not read
// again. Old versions hold what was taken out, so only whoever may change the page reads them, as Versions (ADR-29), and
// those from before the horizon only its owner and its managers (T-40): a block whose version then is older is left out.
func (db *DB) BlocksAt(ctx context.Context, pageID, viewer string, version int64) ([]Block, error) {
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
	rows, err := db.pool.Query(ctx, `SELECT v.block, v.body FROM (
			SELECT DISTINCT ON (block) block, body, version, at FROM block_versions
			WHERE page = $1 AND version <= $2 ORDER BY block, version DESC) v
		LEFT JOIN blocks b ON b.page = $1 AND b.id = v.block
		WHERE v.body IS NOT NULL AND v.at >= $3 ORDER BY b.position NULLS LAST, v.version`, pageID, version, horizon)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Block, error) {
		var b Block
		err := row.Scan(&b.ID, &b.Body)
		return b, err
	})
}

// ChangesSince compares the blocks of a page at a version with its blocks now: what was added, changed and deleted
// since, by block, in the order of the page now.
func ChangesSince(then, now []Block) []BlockChange {
	before := map[string]string{}
	for _, b := range then {
		before[b.ID] = b.Body
	}
	var out []BlockChange
	seen := map[string]bool{}
	for _, b := range now {
		seen[b.ID] = true
		old, ok := before[b.ID]
		switch {
		case !ok:
			out = append(out, BlockChange{Block: b.ID, Kind: ChangeAdded, After: b.Body})
		case old != b.Body:
			out = append(out, BlockChange{Block: b.ID, Kind: ChangeChanged, Before: old, After: b.Body})
		}
	}
	for _, b := range then {
		if !seen[b.ID] {
			out = append(out, BlockChange{Block: b.ID, Kind: ChangeDeleted, Before: b.Body})
		}
	}
	return out
}

// ErrSectionHere is a section moved into its own page: that is an order within the page, done in the browser.
var ErrSectionHere = errors.New("a section is moved inside its page in the browser; name another page")

// MoveSectionTo moves the section a block opens, the block with every block below its heading up to the next heading of
// the same or a higher level, into another page, after the block named by after or first (T-37). It is one move of each
// block in one transaction, as MoveBlockTo moves one: their texts, parts and passwords go with them, every reference is
// rewritten and the old addresses redirect (ADR-22). A block that opens no section moves alone. It returns the new IDs in
// their order. The viewer must be able to change both pages, and an agent publishes nothing by it (B-5).
func (db *DB) MoveSectionTo(ctx context.Context, pageID, blockID, viewer, toPage, after string) ([]string, error) {
	if toPage == pageID {
		return nil, ErrSectionHere
	}
	// Between pages of which one is human documentation of a reviewed place, the move of an agent waits (T-124).
	if err := db.proposeBlockMove(ctx, pageID, blockID, viewer, toPage, after, true); err != nil {
		return nil, err
	}
	return db.moveSectionTo(ctx, pageID, blockID, viewer, toPage, after, nil)
}

// moveSectionTo is MoveSectionTo; seen, when given, is what a proposal of the move saw (T-124), checked with the page
// locked.
func (db *DB) moveSectionTo(ctx context.Context, pageID, blockID, viewer, toPage, after string, seen []sectionBlock) ([]string, error) {
	to, err := db.page(ctx, toPage, viewer)
	if err != nil {
		return nil, err
	}
	if err := db.mayDo(ctx, to, viewer, ActWrite); err != nil {
		return nil, err
	}
	if err := db.agentNoWider(ctx, []string{pageID}, toPage, false); err != nil {
		return nil, err
	}
	// With a picture in the section the quota comes first (T-175).
	quota, err := db.showsAttachments(ctx, pageID, blockID, true)
	if err != nil {
		return nil, err
	}
	var ids []string
	err = db.changeQuota(ctx, pageID, viewer, quota, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", toPage); err != nil {
			return err
		}
		if err := sameBlocks(ctx, tx, pageID, blockID, true, seen); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT id, body FROM blocks WHERE page = $1 ORDER BY position, id", pageID)
		if err != nil {
			return err
		}
		current, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Block, error) {
			var b Block
			err := row.Scan(&b.ID, &b.Body)
			return b, err
		})
		if err != nil {
			return err
		}
		start := slices.IndexFunc(current, func(b Block) bool { return b.ID == blockID })
		if start < 0 {
			return ErrNotFound
		}
		bodies := make([]string, 0, len(current)-start)
		for _, b := range current[start:] {
			bodies = append(bodies, b.Body)
		}
		end := start + max(markdown.SectionEnd(bodies), 1)
		// The pages that embed any of them, before the first moves (T-183, lockEmbedders).
		var section []string
		for _, b := range current[start:end] {
			section = append(section, b.ID)
		}
		if err := lockEmbedders(ctx, tx, pageID, section); err != nil {
			return err
		}
		if err := quotaTaken(quota, pageID, bodies[:end-start]...); err != nil {
			return err
		}
		at := after
		for _, b := range current[start:end] {
			id, err := db.moveBlockTx(ctx, tx, pageID, b.ID, viewer, toPage, at)
			if err != nil {
				return err
			}
			ids, at = append(ids, id), id
		}
		return nil
	})
	return ids, err
}

// maxOfKind is how many pages a filter by kind names at most, those changed last first.
const maxOfKind = 1000

// PagesOfKind returns the pages of a kind the viewer sees, those changed last first, at most maxOfKind: the filter of a
// search by the kind of a page (T-37), which the index does not hold. It reports whether there are more.
func (db *DB) PagesOfKind(ctx context.Context, viewer, kind string) ([]string, bool, error) {
	if !pagekind.Valid(kind) {
		return nil, false, ErrKind
	}
	rows, err := db.pool.Query(ctx, `SELECT o.id FROM objects o
		WHERE o.kind = 'page' AND o.page_kind = $2 AND `+alive+` AND `+visible+`
		ORDER BY o.changed DESC, o.id LIMIT $3`, viewer, kind, maxOfKind+1)
	if err != nil {
		return nil, false, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, false, err
	}
	if len(ids) > maxOfKind {
		return ids[:maxOfKind], true, nil
	}
	return ids, false, nil
}

// AttachmentTexts returns an attachment of a page the viewer sees and the texts of its content, the best first, as
// FileTexts does for a file: what the content says itself before what was recognised in pixels (T-37). An attachment
// has the texts the server read of its bytes alone: a text a browser gave a file with the same bytes is that file's
// (M14).
func (db *DB) AttachmentTexts(ctx context.Context, pageID, attachmentID, viewer string) (Attachment, []FileText, error) {
	a, err := db.GetAttachment(ctx, pageID, attachmentID, viewer)
	if err != nil {
		return Attachment{}, nil, err
	}
	texts, err := db.textsOf(ctx, a.Blob, "", a.ContentType)
	return a, texts, err
}
