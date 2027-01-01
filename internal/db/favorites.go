// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// The favorites of an account (T-219, docs/page-kinds.md#favorites). A favorite is the account's own mark on an object it may
// read. It changes no content and gives no right, so an agent with a key of the account may read it, and set and remove
// it unless its person keeps it to reading (B-70). What it may read is decided by the same rule, with the ceilings of an
// agent. Nothing here goes into the log.

// MaxFavorites is how many favorites an account keeps.
const MaxFavorites = 500

// ErrFavorites is one favorite more than MaxFavorites.
var ErrFavorites = errors.New("too many favorites, remove one first")

// Favorite is one favorite as the account sees it.
type Favorite struct {
	ID, Title, Kind, Area string
}

// ownAccount refuses a request that is not for the account it names: favorites and the list of what was viewed belong to
// the account of the request and to no other.
func ownAccount(ctx context.Context, accountID string) error {
	u, ok := account.From(ctx)
	if !ok || u.ID == "" || u.ID != accountID {
		return ErrNotAllowed
	}
	return nil
}

// favoriteKinds are the kinds of the objects a star does not go on: lines and spaces set entries apart.
const favoriteKinds = `o.kind NOT IN ('line', 'space')`

// Favorites returns the favorites of the viewer in the order they were set: those the viewer may read now and that are
// not in the trash, of kinds that are on (off names those of modules switched off or hidden, ADR-38).
func (db *DB) Favorites(ctx context.Context, viewer string, off ...string) ([]Favorite, error) {
	if err := ownAccount(ctx, viewer); err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `SELECT o.id, o.title, o.kind, o.area FROM favorites f JOIN objects o ON o.id = f.object
		WHERE f.account = $1 AND `+alive+` AND `+visible+` AND `+favoriteKinds+` AND NOT o.kind = ANY($2)
		ORDER BY f.added, o.id`, viewer, append([]string{}, off...))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Favorite, error) {
		var f Favorite
		err := row.Scan(&f.ID, &f.Title, &f.Kind, &f.Area)
		return f, err
	})
}

// AddFavorite marks an object. An object the viewer may not read, one in the trash and one that does not exist answer
// the same, so the mark tells nothing about what is there.
//
// A favorite the account no longer sees cannot be taken off by hand, so at the limit a person's unseen ones go first.
// An agent's sight is narrower than its person's, so its request removes none.
func (db *DB) AddFavorite(ctx context.Context, viewer, objectID string) error {
	if err := ownAccount(ctx, viewer); err != nil {
		return err
	}
	if err := db.mayMark(ctx, viewer); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		// One change of the favorites of an account at a time, so the limit holds.
		if _, err := tx.Exec(ctx, "SELECT 1 FROM accounts WHERE id = $1 FOR NO KEY UPDATE", viewer); err != nil {
			return err
		}
		var seen, marked bool
		var count int
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM objects o WHERE o.id = $2 AND `+alive+` AND `+favoriteKinds+` AND `+visible+`),
			EXISTS (SELECT 1 FROM favorites WHERE account = $1 AND object = $2), (SELECT count(*) FROM favorites WHERE account = $1)`,
			viewer, objectID).Scan(&seen, &marked, &count); err != nil {
			return err
		}
		switch {
		case !seen:
			return ErrNotFound
		case marked:
			return nil
		}
		if count >= MaxFavorites && !requestAgent(ctx) {
			tag, err := tx.Exec(ctx, `DELETE FROM favorites f WHERE f.account = $1 AND NOT EXISTS
				(SELECT 1 FROM objects o WHERE o.id = f.object AND `+alive+` AND `+favoriteKinds+` AND `+visible+`)`, viewer)
			if err != nil {
				return err
			}
			count -= int(tag.RowsAffected())
		}
		if count >= MaxFavorites {
			return ErrFavorites
		}
		_, err := tx.Exec(ctx, "INSERT INTO favorites (account, object) VALUES ($1, $2)", viewer, objectID)
		return err
	})
}

// mayMark refuses an agent its person keeps to reading (ADR-36): read only means, as for a person, nothing but reading.
func (db *DB) mayMark(ctx context.Context, viewer string) error {
	if !requestAgent(ctx) {
		return nil
	}
	limit, err := db.AgentLimit(ctx, viewer)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(limit, func(action string) bool { return action != ActRead }) {
		return ErrAgent
	}
	return nil
}

// RemoveFavorite takes the mark off; without one there is nothing to do.
func (db *DB) RemoveFavorite(ctx context.Context, viewer, objectID string) error {
	if err := ownAccount(ctx, viewer); err != nil {
		return err
	}
	if err := db.mayMark(ctx, viewer); err != nil {
		return err
	}
	_, err := db.pool.Exec(ctx, "DELETE FROM favorites WHERE account = $1 AND object = $2", viewer, objectID)
	return err
}
