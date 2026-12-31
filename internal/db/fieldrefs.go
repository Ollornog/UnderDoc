// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/id"
)

// Reference fields (T-195, ADR-48): a page names another page by a field of its own, such as a case its customer and its
// region. Which fields there are is no rule of UnderDoc: a key is any short name, as the pages that move in bring it.
// The page named lists the pages that name it, newest first, each reader only those they may read (NamedBy); a query of
// pages has a column for each key (PageRow.Cell); the check names a reference that finds no page at all (RefProblems).

// FieldRef is one reference of a page: the name of its field, the page it names by ID, and the name as the page wrote
// it, which stays where no page is found (To is empty then).
type FieldRef struct {
	Key  string `json:"key" yaml:"key"`
	To   string `json:"to,omitempty" yaml:"to,omitempty"`
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
}

// MaxRefs is the most references a page holds.
const MaxRefs = 50

// maxRefName is the longest name of a reference, in characters.
const maxRefName = 200

// refKey is the form of the name of a reference field: lower case letters, digits and _, a letter first.
var refKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// ValidRefKey tells whether a name can be the key of a reference field: of the form refKey, and no column a query of
// pages has of its own, so a column never means two things.
func ValidRefKey(key string) bool {
	if !refKey.MatchString(key) {
		return false
	}
	for _, c := range PageColumns {
		if columnName(c) == columnName(key) {
			return false
		}
	}
	return true
}

// columnName is a name of a column as a query of pages compares it: case, blanks, _ and - do not count.
func columnName(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '_' || r == '-' {
			return -1
		}
		return r
	}, strings.ToLower(strings.TrimSpace(s)))
}

// cleanRefs trims the references and checks them: a key of the form refKey, a page by its ID (underdoc:<id> too) or
// none, a name of one line. One without page and name is left out, the same reference twice once. Nil stays nil.
func cleanRefs(refs []FieldRef) ([]FieldRef, error) {
	if refs == nil {
		return nil, nil
	}
	out := []FieldRef{}
	type seenRef struct{ key, to, name string }
	seen := map[seenRef]bool{}
	for _, r := range refs {
		r.Key = strings.ToLower(strings.TrimSpace(r.Key))
		r.To = strings.TrimPrefix(strings.TrimSpace(r.To), "underdoc:")
		if strings.ContainsAny(r.Name, "\r\n\x00") || !utf8.ValidString(r.Name) {
			return nil, ErrFields
		}
		r.Name = strings.Join(strings.Fields(r.Name), " ")
		if r.To == "" && r.Name == "" {
			continue
		}
		if !ValidRefKey(r.Key) || (r.To != "" && !id.Valid(r.To)) || utf8.RuneCountInString(r.Name) > maxRefName {
			return nil, ErrFields
		}
		k := seenRef{r.Key, r.To, strings.ToLower(r.Name)}
		if r.To != "" {
			k.name = ""
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, r)
	}
	if len(out) > MaxRefs {
		return nil, ErrFields
	}
	return out, nil
}

// importRefs gives the references of an imported page the IDs of the pages they name here: a node of the import by its
// key or the ID it brought (ids), else a page of this instance by its ID, which a restore of one space next to others
// names: only as checkNewRefs holds it in the browser and MCP, a page not in the trash that the owner of the imported
// page reads, in any space (review of T-195, B-43). One that finds neither keeps only its name, as the check then names
// it, with a warning that tells nothing of the page; one that names its own page none.
func importRefs(ctx context.Context, tx pgx.Tx, refs []FieldRef, ids map[string]string, self, owner, title string, warnings *[]string) error {
	for i, r := range refs {
		if r.To == "" {
			continue
		}
		if to, ok := ids[r.To]; ok {
			refs[i].To = to
		} else {
			there := false
			if id.Valid(r.To) {
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM objects o WHERE o.id = $2 AND o.kind = 'page' AND `+alive+` AND `+visible+`)`,
					owner, r.To).Scan(&there); err != nil {
					return err
				}
			}
			if !there {
				refs[i].To = ""
				*warnings = append(*warnings, refWarning(title, r.Key, r.Name))
			}
		}
		if refs[i].To == self {
			refs[i].To = ""
		}
	}
	return nil
}

// refWarning is what an import says of a reference to a page from outside it that its page may not keep: the same
// whether that page is not there, not to be read by the owner, in the trash or no page, so it tells nothing of it.
func refWarning(title, key, name string) string {
	if name == "" {
		return fmt.Sprintf("%q: the reference %s names no page here its owner reads; it goes", title, key)
	}
	return fmt.Sprintf("%q: the reference %s names no page here its owner reads; it keeps its name only", title, key)
}

// RefKeys are the keys of the references, each once, in their order.
func (f Fields) RefKeys() []string {
	var keys []string
	for _, r := range f.Refs {
		if !slices.Contains(keys, r.Key) {
			keys = append(keys, r.Key)
		}
	}
	return keys
}

// checkNewRefs checks the references a viewer sets on a page: each page it names that the page did not name before must
// be one the viewer reads, and not the page itself. No name is taken from its title: a reader of this page who may not
// read the other would read the title here. What the page named before stays, whoever reads it, so a person who
// changes another field keeps what someone else set.
func (db *DB) checkNewRefs(ctx context.Context, page, viewer string, refs []FieldRef) error {
	if len(refs) == 0 {
		return nil
	}
	before, err := db.storedFields(ctx, page)
	if err != nil {
		return err
	}
	for _, r := range refs {
		if r.To == "" || slices.ContainsFunc(before.Refs, func(b FieldRef) bool { return b.Key == r.Key && b.To == r.To }) {
			continue
		}
		o, err := db.Object(ctx, r.To, viewer)
		if err != nil || o.Kind != KindPage || o.ID == page {
			// The same words whether the page is not there or not to be read.
			return ErrFields
		}
	}
	return nil
}

// storedFields are the fields of a page as stored, without a decision of rights: for checks of a caller that made it.
func (db *DB) storedFields(ctx context.Context, page string) (Fields, error) {
	var raw []byte
	if err := db.pool.QueryRow(ctx, `SELECT fields FROM objects WHERE id = $1`, page).Scan(&raw); err != nil {
		return Fields{}, err
	}
	return decodeFields(raw)
}

// NamedPage is a page that names another by a reference field: by which key, and when it was made and last changed.
type NamedPage struct {
	Key              string
	ID, Title, Kind  string
	Description      string
	Created, Changed time.Time
	Fields           Fields
}

// placeOf is the place of an object among its siblings as text that sorts as its position does; joined from the top
// down with slashes it sorts as the tree (PageRow.Place).
func placeOf(alias string) string {
	return `lpad((` + alias + `.position::bigint + 2147483648)::text, 10, '0')`
}

// NamedBy returns the pages that name a page the viewer reads by a reference field, that the viewer reads and that are
// not in the trash: by key, in each the last in the tree first, at most maxAuto per key. A wiki that moves in keeps its
// cases in folders by year and files by number, so the last place is the newest case, a stable order that a change of a
// page does not reorder. Rights are decided for each page before the limit, so a page the viewer may not read is in no
// row and in no count.
func (db *DB) NamedBy(ctx context.Context, objectID, viewer string) ([]NamedPage, error) {
	if _, err := db.Object(ctx, objectID, viewer); err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `WITH RECURSIVE hits AS MATERIALIZED (
			SELECT r ->> 'key' AS key, o.id, o.title, coalesce(o.page_kind, '') AS page_kind, o.description, o.created, o.changed, o.fields
			FROM objects o CROSS JOIN LATERAL (SELECT DISTINCT ON (e ->> 'key') e FROM jsonb_array_elements(
				CASE WHEN jsonb_typeof(o.fields -> 'refs') = 'array' THEN o.fields -> 'refs' ELSE '[]'::jsonb END) e
				WHERE e ->> 'to' = $2) AS x(r)
			WHERE o.fields ? 'refs' AND o.fields -> 'refs' @> jsonb_build_array(jsonb_build_object('to', $2::text))
			  AND o.kind = 'page' AND o.id <> $2 AND `+alive+` AND `+visible+`
		), up AS (
			SELECT h.id AS hit, o.parent, `+placeOf("o")+` AS place, 0 AS depth FROM (SELECT DISTINCT id FROM hits) h JOIN objects o ON o.id = h.id
			UNION ALL SELECT u.hit, o.parent, `+placeOf("o")+` || '/' || u.place, u.depth + 1 FROM up u JOIN objects o ON o.id = u.parent WHERE u.depth < 50
		), named AS (
			SELECT h.*, row_number() OVER (PARTITION BY h.key ORDER BY u.place COLLATE "C" DESC, h.id) AS n
			FROM hits h JOIN up u ON u.hit = h.id AND u.parent IS NULL
		)
		SELECT key, id, title, page_kind, description, created, changed, fields FROM named WHERE n <= $3 ORDER BY key, n`, viewer, objectID, maxAuto)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (NamedPage, error) {
		var p NamedPage
		var raw []byte
		if err := row.Scan(&p.Key, &p.ID, &p.Title, &p.Kind, &p.Description, &p.Created, &p.Changed, &raw); err != nil {
			return p, err
		}
		p.Fields, err = decodeFields(raw)
		return p, err
	})
}

// refTitles gives the titles of the pages that references name, of those the viewer reads and that are not in the
// trash: a column of a reference shows a title only to who reads its page.
func (db *DB) refTitles(ctx context.Context, viewer string, ids []string) (map[string]string, error) {
	titles := map[string]string{}
	if len(ids) == 0 {
		return titles, nil
	}
	rows, err := db.pool.Query(ctx, `SELECT o.id, o.title FROM objects o WHERE o.id = ANY($2::text[]) AND o.kind = 'page' AND `+alive+` AND `+visible,
		viewer, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, title string
		if err := rows.Scan(&id, &title); err != nil {
			return nil, err
		}
		titles[id] = title
	}
	return titles, rows.Err()
}

// RefTitles is refTitles for the references of the fields of a page: the title of each page they name that the viewer
// reads.
func (db *DB) RefTitles(ctx context.Context, viewer string, refs []FieldRef) (map[string]string, error) {
	var ids []string
	for _, r := range refs {
		if r.To != "" && !slices.Contains(ids, r.To) {
			ids = append(ids, r.To)
		}
	}
	return db.refTitles(ctx, viewer, ids)
}

// RefText is how a reference shows to a reader of the page that holds it: the title of the page it names where the
// reader reads it, else the name as the page wrote it. A name is the page's own text, so it tells nothing the reader of
// that page does not read there.
func RefText(r FieldRef, titles map[string]string) string {
	if t, ok := titles[r.To]; ok && r.To != "" {
		return t
	}
	return r.Name
}

// refsMissing are the references of a page that find no page at all: without a page, or naming one that is no longer
// there, not even in the trash. One that names a page the viewer may not read is not among them, so the check tells
// nothing of a page the viewer does not read.
func (db *DB) refsMissing(ctx context.Context, refs []FieldRef) ([]FieldRef, error) {
	var missing, named []FieldRef
	var ids []string
	for _, r := range refs {
		if r.To == "" {
			missing = append(missing, r)
			continue
		}
		named = append(named, r)
		ids = append(ids, r.To)
	}
	if len(named) == 0 {
		return missing, nil
	}
	rows, err := db.pool.Query(ctx, `SELECT id FROM objects WHERE id = ANY($1::text[]) AND kind = 'page'`, ids)
	if err != nil {
		return nil, err
	}
	there, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for _, r := range named {
		if !slices.Contains(there, r.To) {
			missing = append(missing, r)
		}
	}
	return missing, nil
}
