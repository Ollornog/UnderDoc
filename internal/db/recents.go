// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// ErrRecentsOff is switching the list on where the instance keeps none.
var ErrRecentsOff = fmt.Errorf("%w: this instance keeps no list of what was viewed", ErrNotAllowed)

// What an account viewed recently (T-220, docs/log-and-co-determination.md). A list of its own: it holds only what the
// person opened in the workspace and is never derived from the log of access. Only the person in their own browser
// session reads and writes it, no agent, no administrator and no auditor. Switched off, nothing is kept.

// MaxRecents is how many entries the list holds; the oldest goes first.
const MaxRecents = 50

// RecentsMode is what the instance allows of the list (T-225). The switch of an account applies on top, and the
// stricter of the two holds.
type RecentsMode string

const (
	// RecentsOff keeps nothing for anyone.
	RecentsOff RecentsMode = "off"
	// RecentsOptIn keeps a list only for who switched it on. It is the default, also of the zero value.
	RecentsOptIn RecentsMode = "optin"
	// RecentsOn keeps a list for everyone who did not switch it off.
	RecentsOn RecentsMode = "on"
)

// SetRecents sets the mode of the instance; call it before serving, and DropRecents after it.
func (db *DB) SetRecents(mode RecentsMode) { db.recents = mode }

// RecentsMode is the mode of the instance.
func (db *DB) RecentsMode() RecentsMode {
	if db.recents == "" {
		return RecentsOptIn
	}
	return db.recents
}

// recentsKept tells whether a list is kept for an account with these two switches of its own.
func (db *DB) recentsKept(switchedOff, switchedOn bool) bool {
	switch db.RecentsMode() {
	case RecentsOn:
		return !switchedOff
	case RecentsOptIn:
		return switchedOn && !switchedOff
	default:
		return false
	}
}

// DropRecents deletes every list the mode of the instance does not allow: all of them when it is off, and with optin
// those of accounts that never switched it on. It goes through the archived tenants too. Row-level security shows a
// list only to its account, so it goes account by account.
func (db *DB) DropRecents(ctx context.Context) error {
	if db.RecentsMode() == RecentsOn {
		return nil
	}
	rows, err := db.pool.Query(ctx, "SELECT id FROM tenants ORDER BY id")
	if err != nil {
		return err
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, t := range tenants {
		inTenant := tenant.With(ctx, t)
		rows, err := db.pool.Query(inTenant, "SELECT id, recents_off, recents_on FROM accounts")
		if err != nil {
			return err
		}
		var id string
		var switchedOff, switchedOn bool
		var drop []string
		if _, err := pgx.ForEachRow(rows, []any{&id, &switchedOff, &switchedOn}, func() error {
			if !db.recentsKept(switchedOff, switchedOn) {
				drop = append(drop, id)
			}
			return nil
		}); err != nil {
			return err
		}
		for _, id := range drop {
			if _, err := db.pool.Exec(account.With(inTenant, account.User{ID: id}), "DELETE FROM recents WHERE account = $1", id); err != nil {
				return err
			}
		}
	}
	return nil
}

// Recents returns what the viewer opened, newest first, of what the viewer may read now and that is not in the trash, of
// kinds that are on (off names the others), and whether the list is switched off, by the account or the instance.
func (db *DB) Recents(ctx context.Context, viewer string, off ...string) ([]Favorite, bool, error) {
	if err := browserSession(ctx, viewer); err != nil {
		return nil, false, err
	}
	var switchedOff, switchedOn bool
	if err := db.pool.QueryRow(ctx, "SELECT recents_off, recents_on FROM accounts WHERE id = $1", viewer).Scan(&switchedOff, &switchedOn); err != nil {
		return nil, false, err
	}
	if !db.recentsKept(switchedOff, switchedOn) {
		return []Favorite{}, true, nil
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
	return list, false, err
}

// Viewed puts an object at the top of the list of the viewer. Switched off, it does nothing. What the viewer may not
// read, what is in the trash and what does not exist answer the same.
func (db *DB) Viewed(ctx context.Context, viewer, objectID string) error {
	if err := browserSession(ctx, viewer); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		// The lock orders this with the switch, so nothing is kept after it was switched off.
		var switchedOff, switchedOn bool
		if err := tx.QueryRow(ctx, "SELECT recents_off, recents_on FROM accounts WHERE id = $1 FOR NO KEY UPDATE", viewer).Scan(&switchedOff, &switchedOn); err != nil {
			return err
		}
		if !db.recentsKept(switchedOff, switchedOn) {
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

// SwitchRecents switches the list off, which empties it, or on. Where the instance keeps none, nothing switches it on.
func (db *DB) SwitchRecents(ctx context.Context, viewer string, off bool) error {
	if err := browserSession(ctx, viewer); err != nil {
		return err
	}
	if !off && db.RecentsMode() == RecentsOff {
		return ErrRecentsOff
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE accounts SET recents_off = $2, recents_on = NOT $2 WHERE id = $1", viewer, off); err != nil {
			return err
		}
		if !off {
			return nil
		}
		_, err := tx.Exec(ctx, "DELETE FROM recents WHERE account = $1", viewer)
		return err
	})
}
