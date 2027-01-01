// SPDX-License-Identifier: MIT

package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// What an account viewed recently (T-220, docs/log-and-co-determination.md). A list of its own: it holds only what the
// person opened in the workspace and is never derived from the log of access. Only the person in their own browser
// session reads and writes it, no agent, no administrator and no auditor. Switched off, nothing is kept.

// MaxRecents is how many entries the list holds; the oldest goes first.
const MaxRecents = 50

// Recents returns what the viewer opened, newest first, of what the viewer may read now and that is not in the trash, of
// kinds that are on (off names the others), and whether the list is switched off.
func (db *DB) Recents(ctx context.Context, viewer string, off ...string) ([]Favorite, bool, error) {
	if err := browserSession(ctx, viewer); err != nil {
		return nil, false, err
	}
	var switchedOff bool
	if err := db.pool.QueryRow(ctx, "SELECT recents_off FROM accounts WHERE id = $1", viewer).Scan(&switchedOff); err != nil {
		return nil, false, err
	}
	rows, err := db.pool.Query(ctx, `SELECT o.id, o.title, o.kind, o.area FROM recents r JOIN objects o ON o.id = r.object
		WHERE r.account = $1 AND `+alive+` AND `+visible+` AND `+favoriteKinds+` AND NOT o.kind = ANY($2)
		ORDER BY r.seen DESC, o.id`, viewer, append([]string{}, off...))
	if err != nil {
		return nil, false, err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Favorite, error) {
		var f Favorite
		err := row.Scan(&f.ID, &f.Title, &f.Kind, &f.Area)
		return f, err
	})
	return list, switchedOff, err
}

// Viewed puts an object at the top of the list of the viewer. Switched off, it does nothing. What the viewer may not
// read, what is in the trash and what does not exist answer the same.
func (db *DB) Viewed(ctx context.Context, viewer, objectID string) error {
	if err := browserSession(ctx, viewer); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		// The lock orders this with the switch, so nothing is kept after it was switched off.
		var switchedOff bool
		if err := tx.QueryRow(ctx, "SELECT recents_off FROM accounts WHERE id = $1 FOR NO KEY UPDATE", viewer).Scan(&switchedOff); err != nil {
			return err
		}
		if switchedOff {
			return nil
		}
		tag, err := tx.Exec(ctx, `INSERT INTO recents (account, object)
			SELECT $1, o.id FROM objects o WHERE o.id = $2 AND `+alive+` AND `+favoriteKinds+` AND `+visible+`
			ON CONFLICT (tenant, account, object) DO UPDATE SET seen = clock_timestamp()`, viewer, objectID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx, `DELETE FROM recents WHERE account = $1 AND object IN
			(SELECT object FROM recents WHERE account = $1 ORDER BY seen DESC, object OFFSET $2)`, viewer, MaxRecents)
		return err
	})
}

// ClearRecents empties the list.
func (db *DB) ClearRecents(ctx context.Context, viewer string) error {
	if err := browserSession(ctx, viewer); err != nil {
		return err
	}
	_, err := db.pool.Exec(ctx, "DELETE FROM recents WHERE account = $1", viewer)
	return err
}

// SwitchRecents switches the list off, which empties it, or on again.
func (db *DB) SwitchRecents(ctx context.Context, viewer string, off bool) error {
	if err := browserSession(ctx, viewer); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE accounts SET recents_off = $2 WHERE id = $1", viewer, off); err != nil {
			return err
		}
		if !off {
			return nil
		}
		_, err := tx.Exec(ctx, "DELETE FROM recents WHERE account = $1", viewer)
		return err
	})
}
