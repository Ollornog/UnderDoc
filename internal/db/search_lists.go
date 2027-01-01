// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"strconv"

	"github.com/Ollornog/UnderDoc/internal/files"
	"github.com/Ollornog/UnderDoc/internal/search"
)

// listDocs returns the records of a list: the values of its rows as they stand, in the order of the rows, in runs of at
// most search.MaxSectionWords words (T-206). They come from base, so whoever reads the list finds them and nobody else,
// and a hit opens the list. A row or a field in the trash has left data (T-184) and so the index; the history is never
// read. At most files.MaxText bytes of values are taken, as of the text of a file.
func (s objectSource) listDocs(ctx context.Context, base search.Doc, listID string) ([]search.Doc, error) {
	fields, err := listFields(ctx, s.db.pool, listID)
	if err != nil {
		return nil, err
	}
	// A person is found by name, not by the ID of the account.
	var names map[string]string
	for _, f := range fields {
		if f.Type != FieldPerson {
			continue
		}
		rows, err := s.db.pool.Query(ctx, "SELECT id, name FROM accounts")
		if err != nil {
			return nil, err
		}
		names = map[string]string{}
		var id, name string
		for rows.Next() {
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return nil, err
			}
			names[id] = name
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		break
	}
	rows, err := s.db.pool.Query(ctx, "SELECT data FROM list_rows WHERE list = $1 AND deleted_at IS NULL ORDER BY position, id", listID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var parts []search.Part
	size := 0
read:
	for rows.Next() {
		var data map[string]any
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		for _, f := range fields {
			for _, value := range listText(f, data[f.ID], names) {
				if size += len(value); size > files.MaxText {
					break read
				}
				// A part per value: a section splits between parts only, and one row can hold far more than a section.
				parts = append(parts, search.TextParts(value, "")...)
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return search.SectionDocs(base, search.Sections(parts)), nil
}

// listText is what of the value of a field is found: texts, numbers, dates, choices and the names of persons. A checkbox
// and a rating are no words.
func listText(f ListField, v any, names map[string]string) []string {
	switch v := v.(type) {
	case string:
		if f.Type == FieldPerson {
			v = names[v]
		}
		if v != "" {
			return []string{v}
		}
	case float64:
		if f.Type == FieldNumber {
			return []string{strconv.FormatFloat(v, 'f', -1, 64)}
		}
	case []any:
		var out []string
		for _, item := range v {
			if text, ok := item.(string); ok && text != "" {
				out = append(out, text)
			}
		}
		return out
	}
	return nil
}
