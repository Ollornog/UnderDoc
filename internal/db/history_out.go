// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// PageHistory are the versions of the blocks of a page one account may read, for the export of a wiki with its history
// (T-123): Since is the horizon of the account, from when on it sees versions, zero for all of them.
type PageHistory struct {
	Versions []HistoryVersion
	Since    time.Time
}

// HistoryVersion is a version of a block, oldest first in a PageHistory: a Body of nil took the block out, Author is the
// name of who wrote it, never an address.
type HistoryVersion struct {
	Block  string
	Body   *string
	Author string
	At     time.Time
	Agent  bool
}

// AccountOfLogin is the ID of the one account with this login; a login two accounts share names nobody.
func (db *DB) AccountOfLogin(ctx context.Context, login string) (string, error) {
	rows, err := db.pool.Query(ctx, `SELECT id FROM accounts WHERE login = $1`, login)
	if err != nil {
		return "", err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	switch {
	case err != nil:
		return "", err
	case len(ids) == 0:
		return "", errors.New("there is no account with the login " + login)
	case len(ids) > 1:
		return "", errors.New("more than one account has the login " + login)
	}
	return ids[0], nil
}

// PageHistoryOut reads the history of a page as the account may read it (T-123), by the rules of Versions: old versions hold
// what was taken out, so only whoever may change the page gets any (ADR-29), and none from before the horizon of the
// account (T-40, T-67). Whoever may not change it gets an empty history.
func (db *DB) PageHistoryOut(ctx context.Context, pageID, account string) (PageHistory, error) {
	var out PageHistory
	may, err := db.May(ctx, pageID, account, ActWrite)
	if err != nil || !may {
		return out, err
	}
	if out.Since, err = db.Horizon(ctx, pageID, account); err != nil {
		return PageHistory{}, err
	}
	rows, err := db.pool.Query(ctx, `SELECT v.block, v.body,
			CASE WHEN v.origin_author <> '' THEN v.origin_author ELSE coalesce(a.name, '') END, v.at, v.agent
		FROM block_versions v LEFT JOIN accounts a ON a.id = v.author
		WHERE v.page = $1 AND v.at >= $2 ORDER BY v.at, v.version`, pageID, out.Since)
	if err != nil {
		return PageHistory{}, err
	}
	out.Versions, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (HistoryVersion, error) {
		var v HistoryVersion
		err := row.Scan(&v.Block, &v.Body, &v.Author, &v.At, &v.Agent)
		return v, err
	})
	return out, err
}
