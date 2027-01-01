// SPDX-License-Identifier: MIT

package db

import (
	"cmp"
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
)

// The notices of one change of blocks or of the tree (B-77). They are written last, after everything the change itself
// writes, and in a fixed order: a notice takes an entry of the unique index of unread notices (migration 186), and one
// written early, while the change still had to take the counter of the tenant's storage (migration 021) or a block, met
// another deletion that told the same owner in a deadlock.

type pendingNotice struct {
	account, kind, page, block, ref, by string
	agent                               bool
}

// noticeTx is the transaction of a change that keeps its notices back until the change is done.
type noticeTx struct {
	pgx.Tx
	pending []pendingNotice
}

// beginNoticing is pgx.BeginFunc for a change that may tell people: do runs, then the notices it queued are written. A
// transaction PostgreSQL gave up for a deadlock kept nothing, and answers ErrTryAgain.
func (db *DB) beginNoticing(ctx context.Context, do func(tx pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		t := &noticeTx{Tx: tx}
		if err := do(t); err != nil {
			return err
		}
		return t.flush(ctx)
	})
	if isDeadlock(err) {
		return ErrTryAgain
	}
	return err
}

// merged tells whether one unread notice of the kind stands per person and page (T-217, T-223).
func merged(kind string) bool { return kind == "removed" || kind == "moved" }

// queueNotice keeps a notice for the end of the change of tx; outside one it is written at once.
func queueNotice(ctx context.Context, tx pgx.Tx, n pendingNotice) error {
	t, ok := tx.(*noticeTx)
	if !ok {
		return writeNotice(ctx, tx, n)
	}
	if merged(n.kind) {
		// One change counts once for a page, and an address the owner may know stands over one they may not.
		i := slices.IndexFunc(t.pending, func(p pendingNotice) bool {
			return p.account == n.account && p.kind == n.kind && p.page == n.page
		})
		if i >= 0 {
			if t.pending[i].ref == "" {
				t.pending[i] = n
			}
			return nil
		}
	}
	t.pending = append(t.pending, n)
	return nil
}

func (t *noticeTx) flush(ctx context.Context) error {
	slices.SortStableFunc(t.pending, func(a, b pendingNotice) int {
		return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.page, b.page), cmp.Compare(a.account, b.account))
	})
	for _, n := range t.pending {
		if err := writeNotice(ctx, t.Tx, n); err != nil {
			return err
		}
	}
	t.pending = nil
	return nil
}

// writeNotice keeps a notice. One of a merged kind counts into the unread one of that person and page.
func writeNotice(ctx context.Context, tx pgx.Tx, n pendingNotice) error {
	_, err := tx.Exec(ctx, `INSERT INTO notices (account, kind, page, block, ref, by, agent) VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (tenant, account, kind, page) WHERE read_at IS NULL AND kind IN ('reply', 'mention', 'removed', 'moved')
		DO UPDATE SET times = notices.times + 1, at = now(), block = excluded.block, ref = excluded.ref, by = excluded.by,
			agent = excluded.agent`, n.account, n.kind, n.page, n.block, n.ref, n.by, n.agent)
	return err
}
