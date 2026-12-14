// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Old versions and widened readers (T-40). Content taken out of a page while few read it stays in its versions; once the
// page is opened up to more, they would read it there. So every change that may widen who reads an object sets its
// horizon: versions older than the latest horizon on it or above it are for its owner and whoever manages it only. The
// person who widens may give the history along (WithHistory); then only the moment of widening is kept, which a restore
// by an agent compares with the moment of the deletion.
//
// The horizon that holds for an object travels with it (review by the team server, 2026-12-14): it is the latest one
// on it or above it, and a move changes what is above. So every widening keeps on the object at least what held for it
// before, and only who sees the whole history of it (its owner, whoever manages it, or anyone where nothing ever
// widened it) gives the history along; from anyone else the wish is ignored, and the horizon moves to now.

type historyKey struct{}

// WithHistory marks the changes of a request as the wish of the account to give the history along to the new readers:
// old versions stay visible to whoever may read them from now on, as far as the account sees them all. The default is
// no.
func WithHistory(ctx context.Context, accountID string) context.Context {
	return context.WithValue(ctx, historyKey{}, accountID)
}

// historyOf returns the account that wishes to give the history along, empty for none.
func historyOf(ctx context.Context) string {
	v, _ := ctx.Value(historyKey{}).(string)
	return v
}

type runner interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// widen notes that the readers of an object may have grown now: an entry that allows reading, the inheritance restored,
// a move to another place, a link that shows it. It runs before the change, so the horizon it keeps is the one that held
// until then, above included (object_horizon): with the history given along by whoever sees all of it, that one;
// otherwise now.
func widen(ctx context.Context, q runner, objectID string) error {
	_, err := q.Exec(ctx, `UPDATE objects SET widened = now(), horizon = CASE
			WHEN $2 <> '' AND (object_horizon($1) IS NULL OR object_may($1, $2, 'manage')) THEN object_horizon($1)
			ELSE now() END
		WHERE id = $1`, objectID, historyOf(ctx))
	return err
}

// Horizon returns from when on the viewer sees the versions of an object: the latest horizon on it or above it, or the
// zero time for all of them, for its owner, for whoever manages it, and where nothing ever widened it (T-40).
func (db *DB) Horizon(ctx context.Context, objectID, viewer string) (time.Time, error) {
	var horizon *time.Time
	if err := db.pool.QueryRow(ctx, "SELECT object_horizon($1)", objectID).Scan(&horizon); err != nil {
		return time.Time{}, err
	}
	if horizon == nil {
		return time.Time{}, nil
	}
	// The owner manages it too.
	manages, err := db.May(ctx, objectID, viewer, ActManage)
	if err != nil || manages {
		return time.Time{}, err
	}
	return *horizon, nil
}
