// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// BookmarkOut is what UnderDoc's own backup carries of a bookmark beside its object (T-118): its address, its
// description and when it was made in the browser it came from.
type BookmarkOut struct {
	URL         string     `json:"url"`
	Description string     `json:"description,omitempty"`
	Added       *time.Time `json:"added,omitempty"`
}

// BookmarksOut returns the address of every bookmark of the tenant of ctx by the ID of its object, in the trash or not:
// whoever runs the export runs the server (docs/export.md).
func (db *DB) BookmarksOut(ctx context.Context) (map[string]BookmarkOut, error) {
	rows, err := db.pool.Query(ctx, `SELECT object, url, description, added FROM bookmarks`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]BookmarkOut{}
	for rows.Next() {
		var id string
		var b BookmarkOut
		if err := rows.Scan(&id, &b.URL, &b.Description, &b.Added); err != nil {
			return nil, err
		}
		out[id] = b
	}
	return out, rows.Err()
}

// importBookmark gives a bookmark an import brought its address (Node.Bookmark), in the transaction of the import. One
// that is no plain web link, or that comes with something else than a bookmark, is left out and said so.
func importBookmark(ctx context.Context, tx pgx.Tx, objectID string, n *Node, result *Imported) error {
	if n.Bookmark == nil {
		return nil
	}
	if n.Kind != KindBookmark {
		result.Skipped = append(result.Skipped, fmt.Sprintf("%s: the address of a bookmark came with something else, it was left out", n.Title))
		return nil
	}
	u, err := checkBookmark(n.Bookmark.URL, n.Bookmark.Description)
	if err != nil {
		result.Skipped = append(result.Skipped, fmt.Sprintf("%s: its address was left out: %v", n.Title, err))
		return nil
	}
	var added time.Time
	if n.Bookmark.Added != nil {
		added = *n.Bookmark.Added
	}
	return insertBookmark(ctx, tx, objectID, u, n.Bookmark.Description, added)
}
