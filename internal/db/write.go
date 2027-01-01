// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/markdown"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// Writing a page, or a section of it, as a whole against the version it was read at (ADR-34, T-21): the way agents
// write. The blocks are compared with what stands there, by the IDs of their markers: a block with the ID of one in the
// part written keeps it and gets its new text as a version, one without, or with an ID from elsewhere, is made new, and
// a block of the part that is left out is deleted. Every change goes through the same steps as a write in the editor
// (versions, references, the hints of AI changes, the ways of what is in use), in one transaction.

// ErrChanged is a write against a version the page has left: someone wrote it since it was read.
type ErrChanged struct{ Base, Now int64 }

func (e *ErrChanged) Error() string {
	return fmt.Sprintf("page changed since you read it: you read version %d, it is at %d now; read it again and write your change into that", e.Base, e.Now)
}

// errDryRun ends the transaction of a dry run, so nothing of it is kept.
var errDryRun = errors.New("dry run")

// BlockChange is what a write did, or would do, to one block.
type BlockChange struct {
	// Block is the ID of the block; a block made anew in a dry run has the ID it would get.
	Block string
	// Kind is added, changed, deleted or kept.
	Kind string
	// Before and After are its text before and after.
	Before, After string
}

// Changes of a block in a write.
const (
	ChangeAdded   = "added"
	ChangeChanged = "changed"
	ChangeDeleted = "deleted"
	ChangeKept    = "kept"
)

// Written is the result of a write: what changed, the version the page is at after it, its blocks, and what the check
// finds.
type Written struct {
	Changes  []BlockChange
	Version  int64
	Blocks   []Block
	Findings []pagekind.Finding
	DryRun   bool
	// Waits tells that the write waits as proposals, in a reviewed place (T-35): nothing of the page changed, Version
	// is the one written against, and Proposed names the proposals kept (none in a dry run).
	Waits    bool
	Proposed []int64
}

// WriteBlocks replaces the blocks of a page, or of the section that opens at block from (its block alone if it opens no
// section), by blocks, against the version base the writer read (PageVersion). The writer must see the page and may
// change it. A page changed since gives *ErrChanged; a block taken out that something embeds gives *InUse, as in the
// editor. With dryRun the whole write runs and is undone: the answer says what would change and what the check would
// find, and nothing is kept.
func (db *DB) WriteBlocks(ctx context.Context, pageID, viewer string, base int64, from string, blocks []Block, dryRun bool) (Written, error) {
	blocks = normalizeBlocks(blocks)
	for _, b := range blocks {
		if err := checkBody(b.Body); err != nil {
			return Written{}, err
		}
		if !ValidAlign(b.Align) {
			return Written{}, ErrAlign
		}
		if err := refuse(b.ID, b.Body); err != nil {
			return Written{}, err
		}
	}
	o, err := db.page(ctx, pageID, viewer)
	if err != nil {
		return Written{}, err
	}
	if err := db.mayDecide(ctx, o, viewer, ActWrite); err != nil {
		return Written{}, err
	}
	var out Written
	var proposed error
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", pageID); err != nil {
			return err
		}
		if err := holdSpace(ctx, tx, pageID); err != nil {
			return err
		}
		wait, err := proposesIn(ctx, tx, o)
		if err != nil {
			return err
		}
		if !wait {
			if err := reviewedGuard(ctx, tx, o, ActWrite); err != nil {
				return err
			}
			if out, _, err = db.writeTx(ctx, tx, pageID, viewer, base, from, blocks); err != nil {
				return err
			}
			if dryRun {
				return errDryRun
			}
			return nil
		}
		// In a reviewed place the write of an agent waits as proposals (T-35): it runs as a trial, with every check of a
		// write, and is undone; what it would change is kept as proposals of its blocks.
		trial, err := tx.Begin(ctx)
		if err != nil {
			return err
		}
		var part trialPart
		out, part, err = db.writeTx(ctx, trial, pageID, viewer, base, from, blocks)
		if rollback := trial.Rollback(ctx); err == nil {
			err = rollback
		}
		if err != nil {
			return err
		}
		out.Waits = true
		if dryRun {
			return errDryRun
		}
		if err := proposeWrite(ctx, tx, pageID, viewer, part, out); IsProposed(err) {
			proposed = err
		} else if err != nil {
			return err
		}
		return nil
	})
	if err == nil && proposed != nil {
		out.Version = base
		var p *Proposed
		errors.As(proposed, &p)
		out.Proposed = p.IDs
	}
	if dryRun && errors.Is(err, errDryRun) {
		err = nil
		out.DryRun = true
		out.Version = base
	}
	if err != nil {
		return Written{}, err
	}
	if o.Kind == KindPage {
		var values []pagekind.Value
		if o.PageKind == pagekind.HowTo || o.PageKind == pagekind.Explanation {
			if values, err = db.values(ctx, viewer); err != nil {
				return Written{}, err
			}
		}
		out.Findings = db.findingsOf(ctx, o, out.Blocks, values, viewer, ownTarget(o, out.Blocks))
	}
	return out, nil
}

// trialPart is what a write found before it changed anything: the blocks of the page and the part it wrote.
type trialPart struct {
	current    []Block
	start, end int
}

// writeTx is the change of WriteBlocks inside its transaction, after the page is locked.
func (db *DB) writeTx(ctx context.Context, tx pgx.Tx, pageID, viewer string, base int64, from string, blocks []Block) (Written, trialPart, error) {
	var out Written
	var part trialPart
	err := func() error {
		var now int64
		if err := tx.QueryRow(ctx, "SELECT coalesce(max(version), 0) FROM block_versions WHERE page = $1", pageID).Scan(&now); err != nil {
			return err
		}
		if now != base {
			return &ErrChanged{Base: base, Now: now}
		}
		rows, err := tx.Query(ctx, "SELECT id, body, coalesce(align, '') FROM blocks WHERE page = $1 ORDER BY position, id", pageID)
		if err != nil {
			return err
		}
		current, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Block, error) {
			var b Block
			err := row.Scan(&b.ID, &b.Body, &b.Align)
			return b, err
		})
		if err != nil {
			return err
		}
		// The part written: the whole page, or the section at from.
		start, end := 0, len(current)
		if from != "" {
			start = slices.IndexFunc(current, func(b Block) bool { return b.ID == from })
			if start < 0 {
				return ErrNotFound
			}
			bodies := make([]string, 0, len(current)-start)
			for _, b := range current[start:] {
				bodies = append(bodies, b.Body)
			}
			end = start + max(markdown.SectionEnd(bodies), 1)
		}
		inPart := map[string]Block{}
		for _, b := range current[start:end] {
			inPart[b.ID] = b
		}
		var order []string
		kept := map[string]bool{}
		// The mentions of all blocks are told at once (gatherMentions).
		ctx, tellMentions := gatherMentions(ctx, pageID)
		for _, b := range blocks {
			old, ok := inPart[b.ID]
			if ok && !kept[b.ID] {
				kept[b.ID] = true
				order = append(order, b.ID)
				switch {
				case old.Body != b.Body:
					if err := db.editBlock(ctx, tx, pageID, b.ID, viewer, b.Body, nil, ""); err != nil {
						return err
					}
					out.Changes = append(out.Changes, BlockChange{Block: b.ID, Kind: ChangeChanged, Before: old.Body, After: b.Body})
				default:
					out.Changes = append(out.Changes, BlockChange{Block: b.ID, Kind: ChangeKept, Before: old.Body, After: b.Body})
				}
				if old.Align != b.Align {
					if _, err := tx.Exec(ctx, "UPDATE blocks SET align = nullif($3, '') WHERE page = $1 AND id = $2", pageID, b.ID, b.Align); err != nil {
						return err
					}
				}
				continue
			}
			made, err := db.addBlockTx(ctx, tx, pageID, viewer, b.Body, b.Align)
			if err != nil {
				return err
			}
			order = append(order, made)
			out.Changes = append(out.Changes, BlockChange{Block: made, Kind: ChangeAdded, After: b.Body})
		}
		for _, b := range current[start:end] {
			if kept[b.ID] {
				continue
			}
			if err := db.deleteBlock(ctx, tx, pageID, b.ID, viewer, nil); err != nil {
				return err
			}
			out.Changes = append(out.Changes, BlockChange{Block: b.ID, Kind: ChangeDeleted, Before: b.Body})
		}
		if err := tellMentions(tx, viewer); err != nil {
			return err
		}
		var ids []string
		for _, b := range current[:start] {
			ids = append(ids, b.ID)
		}
		ids = append(ids, order...)
		for _, b := range current[end:] {
			ids = append(ids, b.ID)
		}
		if _, err := tx.Exec(ctx, "UPDATE blocks b SET position = o.n - 1 FROM unnest($2::text[]) WITH ORDINALITY o(id, n) WHERE b.page = $1 AND b.id = o.id", pageID, ids); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE objects SET changed = now() WHERE id = $1", pageID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT coalesce(max(version), 0) FROM block_versions WHERE page = $1", pageID).Scan(&out.Version); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, "SELECT id, body, coalesce(align, '') FROM blocks WHERE page = $1 ORDER BY position, id", pageID)
		if err != nil {
			return err
		}
		if out.Blocks, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Block, error) {
			var b Block
			err := row.Scan(&b.ID, &b.Body, &b.Align)
			return b, err
		}); err != nil {
			return err
		}
		part = trialPart{current: current, start: start, end: end}
		return nil
	}()
	return out, part, err
}

// ownTarget is what the check finds of the page itself: the blocks as written, not as the database holds them, so a
// link or an embedding of a block the write makes is found also in a dry run, whose blocks are gone again (B-5).
func ownTarget(o Object, blocks []Block) map[string]*embedTarget {
	own := &embedTarget{ok: true, blocks: map[string]string{}}
	for _, b := range blocks {
		own.blocks[b.ID] = b.Body
	}
	return map[string]*embedTarget{o.ID: own}
}

// addBlockTx makes a block at the end of a page inside the transaction of a change, with the next free ID; the caller
// puts it in its place. It is AddBlock's change without the check of rights, which the caller made.
func (db *DB) addBlockTx(ctx context.Context, tx pgx.Tx, pageID, viewer, body, align string) (string, error) {
	if err := roomForBytes(ctx, tx, int64(len(body))); err != nil {
		return "", err
	}
	var next int
	if err := tx.QueryRow(ctx, "UPDATE objects SET next_block = next_block + 1 WHERE id = $1 RETURNING next_block - 1", pageID).Scan(&next); err != nil {
		return "", err
	}
	id := "b" + strconv.Itoa(next)
	if _, err := tx.Exec(ctx, `INSERT INTO blocks (page, id, position, body, align)
		VALUES ($1, $2, (SELECT coalesce(max(position), -1) + 1 FROM blocks WHERE page = $1), $3, nullif($4, ''))`, pageID, id, body, align); err != nil {
		return "", err
	}
	if err := syncRefs(ctx, tx, pageID, id, body); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author) VALUES ($1, $2, $3, $4)", pageID, id, body, viewer); err != nil {
		return "", err
	}
	if err := mentionBlock(ctx, tx, pageID, id, viewer, "", body); err != nil {
		return "", err
	}
	return id, noteChange(ctx, tx, pageID, id, [2]string{})
}

// CreatePageWithBlocks makes a page with its text in one transaction (B-5): a text the checks refuse makes no page, and
// a retry makes no second one. The blocks are checked first, as WriteBlocks checks them; the IDs they bring are not
// taken, every block gets a new one. The viewer must be allowed to create in the parent.
func (db *DB) CreatePageWithBlocks(ctx context.Context, owner account.User, title, parent, kind string, blocks []Block) (Object, Written, error) {
	return db.createPage(ctx, owner, title, parent, kind, blocks, nil)
}

// NewSecret is a password made together with its page (ADR-7, ADR-37): its ID, whose reference the text already holds,
// and the seal of its value. The value itself never reaches the database.
type NewSecret struct {
	ID   string
	Seal Seal
}

// CreatePageWithSecrets is CreatePageWithBlocks with passwords of the new page in the same transaction, so its text
// never holds a password as text, not even in its first version: the import of a table keeps cells that look like
// passwords as passwords (ADR-37). The owner of the page makes them, and the log takes each down. It is the door of the
// imports: a name in the text that is brought in tells nobody (T-217).
func (db *DB) CreatePageWithSecrets(ctx context.Context, owner account.User, title, parent, kind string, blocks []Block, secrets []NewSecret) (Object, Written, error) {
	return db.createPage(carried(ctx), owner, title, parent, kind, blocks, secrets)
}

// createPage is the change of CreatePageWithBlocks and CreatePageWithSecrets.
func (db *DB) createPage(ctx context.Context, owner account.User, title, parent, kind string, blocks []Block, secrets []NewSecret) (Object, Written, error) {
	blocks = normalizeBlocks(blocks)
	for _, b := range blocks {
		if err := checkBody(b.Body); err != nil {
			return Object{}, Written{}, err
		}
		if !ValidAlign(b.Align) {
			return Object{}, Written{}, ErrAlign
		}
		if err := refuse("", b.Body); err != nil {
			return Object{}, Written{}, err
		}
	}
	kind, err := cleanKind(kind)
	if err != nil {
		return Object{}, Written{}, err
	}
	p, err := db.Object(ctx, parent, owner.ID)
	if err != nil {
		return Object{}, Written{}, err
	}
	// In a reviewed place a new page of human documentation by an agent waits as a proposal (T-35); passwords have no
	// proposal, and the page is not made.
	if len(secrets) == 0 {
		if err := db.proposePage(ctx, p, owner.ID, title, kind, blocks); err != nil {
			var proposed *Proposed
			if errors.As(err, &proposed) {
				return Object{}, Written{Waits: true, Proposed: proposed.IDs, Blocks: blocks}, err
			}
			return Object{}, Written{}, err
		}
	}
	if err := db.mayDo(ctx, p, owner.ID, ActCreate); err != nil {
		return Object{}, Written{}, err
	}
	var made Object
	var out Written
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		var err error
		if made, err = insertObject(ctx, tx, Object{Kind: KindPage, Title: title, Owner: owner.ID, Parent: parent, PageKind: kind}); err != nil {
			return err
		}
		for _, s := range secrets {
			if _, err := tx.Exec(ctx, "INSERT INTO page_secrets (id, page, created_by) VALUES ($1, $2, $3)", s.ID, made.ID, owner.ID); err != nil {
				return err
			}
			sealed, err := s.Seal(SecretSealName(s.ID, 1))
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "INSERT INTO page_secret_versions (secret, number, sealed, author) VALUES ($1, 1, $2, $3)", s.ID, sealed, owner.ID); err != nil {
				return err
			}
			if err := logIn(ctx, tx, owner.ID, LogSecretMade, made.ID, "secret "+s.ID); err != nil {
				return err
			}
		}
		ctx, tellMentions := gatherMentions(ctx, made.ID)
		for _, b := range blocks {
			id, err := db.addBlockTx(ctx, tx, made.ID, owner.ID, b.Body, b.Align)
			if err != nil {
				return err
			}
			out.Changes = append(out.Changes, BlockChange{Block: id, Kind: ChangeAdded, After: b.Body})
			out.Blocks = append(out.Blocks, Block{ID: id, Body: b.Body, Align: b.Align})
		}
		if err := tellMentions(tx, owner.ID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT coalesce(max(version), 0) FROM block_versions WHERE page = $1", made.ID).Scan(&out.Version)
	})
	if err != nil {
		return Object{}, Written{}, err
	}
	var values []pagekind.Value
	if made.PageKind == pagekind.HowTo || made.PageKind == pagekind.Explanation {
		if values, err = db.values(ctx, owner.ID); err != nil {
			return Object{}, Written{}, err
		}
	}
	out.Findings = db.findingsOf(ctx, made, out.Blocks, values, owner.ID, ownTarget(made, out.Blocks))
	return made, out, nil
}

// normalizeBlocks gives each block the line ends and the edges a block keeps (B-5): LF, not CRLF or CR, and no blank
// line at its start or end. So a page read and written back unchanged, by a client that sends CRLF or adds a blank line
// around a block, changes nothing and leaves no version of an agent.
func normalizeBlocks(blocks []Block) []Block {
	out := make([]Block, len(blocks))
	for i, b := range blocks {
		body := strings.ReplaceAll(strings.ReplaceAll(b.Body, "\r\n", "\n"), "\r", "\n")
		lines := strings.Split(body, "\n")
		for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
			lines = lines[1:]
		}
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		b.Body = strings.Join(lines, "\n")
		out[i] = b
	}
	return out
}
