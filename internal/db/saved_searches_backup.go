// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// SavedSearchOut is what UnderDoc's own backup carries of a saved search beside its object (T-207): its query, and the
// login of the author its filter names, as account IDs differ from database to database. The collection its filter
// names is an object of the backup, which the restore finds by its ID.
type SavedSearchOut struct {
	Query       SavedQuery `json:"query"`
	AuthorLogin string     `json:"authorLogin,omitempty"`
}

// SavedSearchesOut returns the query of every saved search of the tenant of ctx by the ID of its object, in the trash or
// not. Whoever runs the export runs the server (docs/export.md).
func (db *DB) SavedSearchesOut(ctx context.Context) (map[string]SavedSearchOut, error) {
	rows, err := db.pool.Query(ctx, `SELECT s.object, s.query, coalesce(a.login, '') FROM saved_searches s
		LEFT JOIN accounts a ON a.id = s.query->>'author'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]SavedSearchOut{}
	for rows.Next() {
		var id string
		var raw []byte
		var s SavedSearchOut
		if err := rows.Scan(&id, &raw, &s.AuthorLogin); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &s.Query); err != nil {
			return nil, fmt.Errorf("the saved search %s: %w", id, err)
		}
		out[id] = s
	}
	return out, rows.Err()
}

// importSavedSearch puts the query of a saved search of a backup on its object, checked as any query is: the collection
// of its filter as that object is here now (ids), the author as the account of that login here (byLogin). A query that
// does not pass, or that came with something else than a saved search, is left out and named; so is a filter of an
// author who has no account here.
func importSavedSearch(ctx context.Context, tx pgx.Tx, objectID string, n *Node, ids, byLogin map[string]string, result *Imported) error {
	if n.SavedSearch == nil {
		return nil
	}
	if n.Kind != KindSearch {
		result.Skipped = append(result.Skipped, fmt.Sprintf("%s: the query of a saved search came with something else, it was left out", n.Title))
		return nil
	}
	q := n.SavedSearch.Query
	if id, ok := ids[q.Collection]; ok && q.Collection != "" {
		q.Collection = id
	}
	if q.Author != "" {
		if id, ok := byLogin[n.SavedSearch.AuthorLogin]; ok && n.SavedSearch.AuthorLogin != "" {
			q.Author = id
		} else {
			q.Author = ""
			result.Skipped = append(result.Skipped, fmt.Sprintf("%s: the author its filter names has no account here, the filter was left out", n.Title))
		}
	}
	q, err := CleanQuery(q)
	if err != nil {
		result.Skipped = append(result.Skipped, fmt.Sprintf("%s: its query was left out: %v", n.Title, err))
		return nil
	}
	return writeQuery(ctx, tx, objectID, q)
}
