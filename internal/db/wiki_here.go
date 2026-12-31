// SPDX-License-Identifier: MIT

package db

import "context"

// TopSources gives the record of where it came from of every collection at the top that is not in the trash and came
// from an import, shared or private, by its ID (T-189): the import of a wiki reads from them which of its spaces are
// here already, so that a second run does not double them.
func (db *DB) TopSources(ctx context.Context) (map[string][]byte, error) {
	rows, err := db.pool.Query(ctx, `SELECT o.id, s.source FROM objects o JOIN import_sources s ON s.object = o.id
		WHERE `+alive+` AND o.parent IS NULL AND o.kind = 'collection'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]byte{}
	for rows.Next() {
		var id string
		var source []byte
		if err := rows.Scan(&id, &source); err != nil {
			return nil, err
		}
		out[id] = source
	}
	return out, rows.Err()
}
