// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"
)

// Notices that something a page embeds is gone or lives elsewhere (T-223, M-16, ADR-22): the kinds removed (deleted
// everywhere, also with its page) and moved (the references were rewritten in a page the mover may not change). The owner
// of the page is told, not whoever did it. The address of what went is kept only where that owner could read it at that
// moment; without it the notice says that something was deleted or moved, and no more: not where, what or by whom. One
// unread notice of a kind stands per person and page, as with replies and mentions (T-217).

// toldPages are the pages whose owners one deletion or move tells, by their IDs.
type toldPages struct {
	pages map[string]*toldPage
	// reads keeps whether an account (second) reads a page (first), as many uses ask the same.
	reads map[[2]string]bool
}

type toldPage struct{ owner, block, ref string }

func newToldPages() toldPages {
	return toldPages{pages: map[string]*toldPage{}, reads: map[[2]string]bool{}}
}

// add notes a use of something for the notice of its page. source is the page that decides whether the owner may be told
// the address ref.
func (t toldPages) add(ctx context.Context, tx pgx.Tx, u use, source, ref string) error {
	known := t.pages[u.page]
	if known != nil && known.ref != "" {
		return nil
	}
	key := [2]string{source, u.owner}
	reads, asked := t.reads[key]
	if !asked {
		readers, err := peopleWhoRead(ctx, tx, source, []string{u.owner})
		if err != nil {
			return err
		}
		reads = len(readers) > 0
		t.reads[key] = reads
	}
	if known == nil {
		known = &toldPage{owner: u.owner, block: u.block}
		t.pages[u.page] = known
	}
	if reads {
		known.block, known.ref = u.block, ref
	}
	return nil
}

// send keeps the notices, in the order of the pages, so that two changes at once do not wait for each other's notices.
func (t toldPages) send(ctx context.Context, tx pgx.Tx, kind, by string) error {
	for _, page := range slices.Sorted(maps.Keys(t.pages)) {
		p := t.pages[page]
		if p.owner == by {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO notices (account, kind, page, block, ref, by, agent) VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (tenant, account, kind, page) WHERE read_at IS NULL AND kind IN ('reply', 'mention', 'removed', 'moved')
			DO UPDATE SET times = notices.times + 1, at = now(), block = excluded.block, ref = excluded.ref, by = excluded.by,
				agent = excluded.agent`, p.owner, kind, page, p.block, p.ref, by, requestAgent(ctx)); err != nil {
			return err
		}
	}
	return nil
}

// gone notes the pages that embed something about to be deleted everywhere: target in page, "" for the page itself. The
// embeddings in blocks of own, which go with it, and in the pages of trashed, which go to the trash with it, count for
// nothing. It runs before the deletion, so that who may read page is decided while it is there.
func (t toldPages) gone(ctx context.Context, tx pgx.Tx, page, target string, own, trashed []string) error {
	rows, err := tx.Query(ctx, `SELECT DISTINCT r.page, r.block, o.owner FROM refs r JOIN objects o ON o.id = r.page
		WHERE r.target = $1 AND r.target_block = $2 AND o.deleted_at IS NULL AND NOT (r.page = $1 AND r.block = ANY ($3))
			AND NOT r.page = ANY ($4) ORDER BY 1, 2`, page, target, append([]string{}, own...), append([]string{}, trashed...))
	if err != nil {
		return err
	}
	uses, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (use, error) {
		var u use
		err := row.Scan(&u.page, &u.block, &u.owner)
		return u, err
	})
	if err != nil {
		return err
	}
	ref := Address{Object: page, Block: BlockOf(target), Sub: subOf(target)}.String()
	for _, u := range uses {
		if err := t.add(ctx, tx, u, page, ref); err != nil {
			return err
		}
	}
	return nil
}

// tellTrashed tells the owners of the pages outside the tree of objectID that embed one of things (a page and a target
// in it), which goes to the trash with that tree. nil things are all that is embedded from outside.
func tellTrashed(ctx context.Context, tx pgx.Tx, objectID, viewer string, things [][2]string) error {
	rows, err := tx.Query(ctx, `WITH RECURSIVE down AS (
			SELECT id FROM objects WHERE id = $1
			UNION ALL SELECT c.id FROM objects c JOIN down ON c.parent = down.id WHERE c.deleted_at IS NULL
		) SELECT id FROM down`, objectID)
	if err != nil {
		return err
	}
	down, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	if things == nil {
		rows, err = tx.Query(ctx, `SELECT DISTINCT target, target_block FROM refs WHERE target = ANY ($1) AND NOT page = ANY ($1)
			ORDER BY 1, 2`, down)
		if err != nil {
			return err
		}
		things, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) ([2]string, error) {
			var x [2]string
			err := row.Scan(&x[0], &x[1])
			return x, err
		})
		if err != nil {
			return err
		}
	}
	told := newToldPages()
	for _, u := range things {
		if err := told.gone(ctx, tx, u[0], u[1], nil, down); err != nil {
			return err
		}
	}
	return told.send(ctx, tx, "removed", viewer)
}

// tellMoved tells the owners of the pages the mover may not change that embed something of page which moves: redirectAll
// rewrites their references all the same. It runs before they are rewritten.
func (db *DB) tellMoved(ctx context.Context, tx pgx.Tx, page, viewer string, targets []string, moved map[string]Address) error {
	rows, err := tx.Query(ctx, `SELECT DISTINCT r.page, r.block, o.owner, r.target_block FROM refs r JOIN objects o ON o.id = r.page
		WHERE r.target = $1 AND r.target_block = ANY ($2) AND o.deleted_at IS NULL AND o.owner <> $3
			AND NOT object_archived(r.page) AND r.page IS DISTINCT FROM (SELECT rules_page FROM agent_settings) ORDER BY 1, 2, 4`,
		page, targets, viewer)
	if err != nil {
		return err
	}
	type place struct {
		use
		target string
	}
	places, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (place, error) {
		var p place
		err := row.Scan(&p.page, &p.block, &p.owner, &p.target)
		return p, err
	})
	if err != nil {
		return err
	}
	told := newToldPages()
	mayEdit := map[string]bool{}
	for _, p := range places {
		may, known := mayEdit[p.page]
		if !known {
			o, err := db.Object(ctx, p.page, viewer)
			may = err == nil && db.MayEdit(ctx, o, viewer)
			mayEdit[p.page] = may
		}
		if may {
			continue
		}
		to := moved[p.target]
		if err := told.add(ctx, tx, p.use, to.Object, to.String()); err != nil {
			return err
		}
	}
	return told.send(ctx, tx, "moved", viewer)
}
