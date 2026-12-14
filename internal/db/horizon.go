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

type historyKey struct{}

// WithHistory marks the changes of a request as giving the history along to the new readers: old versions stay visible
// to whoever may read them from now on. The default is no.
func WithHistory(ctx context.Context) context.Context {
	return context.WithValue(ctx, historyKey{}, true)
}

func keepsHistory(ctx context.Context) bool {
	v, _ := ctx.Value(historyKey{}).(bool)
	return v
}

type runner interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// widen notes that the readers of an object may have grown now: an entry that allows reading, the inheritance restored,
// a move to another place, a link that shows it. Without the history given along, its horizon moves to now too.
func widen(ctx context.Context, q runner, objectID string) error {
	_, err := q.Exec(ctx, "UPDATE objects SET widened = now(), horizon = CASE WHEN $2 THEN horizon ELSE now() END WHERE id = $1",
		objectID, keepsHistory(ctx))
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
