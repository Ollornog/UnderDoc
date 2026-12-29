// SPDX-License-Identifier: MIT

package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// RootsOfArea returns the tops of the trees of the core in an area (AreaDocs, AreaFiles). The records of a search name
// the top of their tree. The kinds of modules lie in the area of the documents too, but belong to their own modules.
func (db *DB) RootsOfArea(ctx context.Context, area string) ([]string, error) {
	rows, err := db.pool.Query(ctx, `SELECT id FROM objects WHERE parent IS NULL AND area = $1 AND kind = ANY($2) ORDER BY id`, area, coreKinds)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// CoreAreasOf returns the area each of these objects of the core lies in; an ID that names none, and an object of a
// kind of a module, has none.
func (db *DB) CoreAreasOf(ctx context.Context, ids []string) (map[string]string, error) {
	rows, err := db.pool.Query(ctx, `SELECT id, area FROM objects WHERE id = ANY($1) AND kind = ANY($2)`, ids, coreKinds)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var id, area string
	_, err = pgx.ForEachRow(rows, []any{&id, &area}, func() error {
		out[id] = area
		return nil
	})
	return out, err
}
