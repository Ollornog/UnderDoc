// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The page query (T-196, ADR-47): the pages of a space or folder with their fields, for a data block whose source is
// that place and for the MCP tool query_pages. Each viewer gets only the pages they may read; the filter, the order and
// the columns are the data block's (internal/datapage), applied to what this returns.

// MaxPageQuery is the most pages one query looks at: the first by title among those the viewer reads. A query over more
// says so and looks at these.
const MaxPageQuery = 2000

// maxPageDepth is how many levels below its place a page query goes.
const maxPageDepth = 20

// AllSpaces is the source of a page query over every space the viewer reads, the archived ones left out.
const AllSpaces = "pages"

// PageRow is a page a page query lists, for its viewer: its fields, its folder and its space with their titles where the
// viewer reads them ("" where not), when it last changed.
type PageRow struct {
	ID, Title, Description, Kind string
	Fields                       Fields
	Folder, FolderTitle          string
	Space, SpaceTitle            string
	Changed                      time.Time
	// Place is where the page stands in the tree below the place of the query, as text that sorts as the tree does: a
	// column to order by (sort: -place lists the last first), not to show (T-195).
	Place string
	// RefTitles are the titles of the pages its references name that the viewer reads (T-195).
	RefTitles map[string]string
}

// PageColumns are the columns of a page query, in their order: what Cell names.
var PageColumns = []string{"title", "owner", "progress", "next_step", "status", "category", "by", "plus", "plus_names",
	"description", "kind", "folder", "space", "changed", "place"}

// Cell is the text of the page in a column of PageColumns, compared as a data block compares names of columns: plus is
// how many back the page, plus_names who; changed is the day.
func (p PageRow) Cell(column string) string {
	switch strings.Map(func(r rune) rune {
		if r == ' ' || r == '_' || r == '-' {
			return -1
		}
		return r
	}, strings.ToLower(strings.TrimSpace(column))) {
	case "title", "page":
		return p.Title
	case "owner":
		return p.Fields.Owner
	case "progress":
		return p.Fields.Progress
	case "nextstep":
		return p.Fields.NextStep
	case "status":
		return p.Fields.Status
	case "category":
		return p.Fields.Category
	case "by":
		return p.Fields.By
	case "plus":
		if len(p.Fields.Plus) == 0 {
			return ""
		}
		return strconv.Itoa(len(p.Fields.Plus))
	case "plusnames":
		return p.Fields.Plus.String()
	case "description":
		return p.Description
	case "kind":
		return p.Kind
	case "folder":
		return p.FolderTitle
	case "space":
		return p.SpaceTitle
	case "changed":
		if p.Changed.IsZero() {
			return ""
		}
		return p.Changed.UTC().Format(time.DateOnly)
	case "place":
		return p.Place
	}
	// A reference field by its key (T-195): what each of its references names, apart by commas.
	var named []string
	for _, r := range p.Fields.Refs {
		if columnName(r.Key) == columnName(column) {
			if s := RefText(r, p.RefTitles); s != "" {
				named = append(named, s)
			}
		}
	}
	return strings.Join(named, ", ")
}

// QueryPages returns the pages below a place the viewer reads (a space, a folder or a page; AllSpaces for every space
// the viewer reads that is not archived), down to 20 levels, that the viewer reads and that are not in the trash, by
// title, at most MaxPageQuery; more tells there were more the viewer reads. A place the viewer may not read is not found
// (ErrNotFound), the same as one that is not there; a file is no place of pages (ErrPlace). Rights are decided for each
// page by object_roles, which answers as object_may does (T-211), so a page the viewer may not read is in no row and in
// no count, whatever its place allows.
func (db *DB) QueryPages(ctx context.Context, place, viewer string) (rows []PageRow, more bool, err error) {
	root, space := "", ""
	if place != AllSpaces {
		o, err := db.Object(ctx, place, viewer)
		if err != nil {
			return nil, false, err
		}
		if o.Kind != KindCollection && o.Kind != KindFolder && o.Kind != KindPage && o.Kind != KindNotes {
			return nil, false, ErrPlace
		}
		root = o.ID
		if err := db.pool.QueryRow(ctx, `WITH RECURSIVE up AS (
				SELECT id, parent, 0 AS depth FROM objects WHERE id = $1
				UNION ALL SELECT p.id, p.parent, u.depth + 1 FROM objects p JOIN up u ON p.id = u.parent WHERE u.depth < 50
			) SELECT id FROM up WHERE parent IS NULL`, root).Scan(&space); err != nil {
			return nil, false, err
		}
	}
	// The titles of folders and spaces are decided once each, not per page (B-14).
	found, err := db.pool.Query(ctx, `WITH RECURSIVE tops AS (
			SELECT o.id, o.id AS space, `+placeOf("o")+` AS place FROM objects o
			WHERE $2::text = '' AND o.parent IS NULL AND o.kind = 'collection' AND o.area = 'docs' AND `+notArchived+` AND `+alive+`
			UNION ALL SELECT $2::text, $3::text, ''::text WHERE $2::text <> ''
		), below AS (
			SELECT o.id, t.space, 1 AS depth, t.place || '/' ||`+placeOf("o")+` AS place FROM objects o JOIN tops t ON o.parent = t.id WHERE `+alive+`
			UNION ALL SELECT o.id, b.space, b.depth + 1, b.place || '/' ||`+placeOf("o")+` FROM objects o JOIN below b ON o.parent = b.id WHERE b.depth < `+strconv.Itoa(maxPageDepth)+` AND `+alive+`
		), pages AS MATERIALIZED (
			SELECT b.id, b.space, b.place FROM below b JOIN objects o ON o.id = b.id WHERE o.kind = 'page' AND `+alive+`
		), readable AS MATERIALIZED (
			-- All in one pass (T-211): object_may for each page made a list over every space take many times the page (B-51).
			SELECT r.object FROM object_roles($1, ARRAY(SELECT id FROM pages)) r WHERE r.role >= 1
		), hits AS MATERIALIZED (
			SELECT o.id, o.title, o.description, o.page_kind, o.fields, coalesce(o.parent, '') AS parent, o.changed, p.space, p.place
			FROM pages p JOIN readable v ON v.object = p.id JOIN objects o ON o.id = p.id
			ORDER BY lower(o.title), o.id LIMIT $4
		), places AS MATERIALIZED (
			-- Asked for these alone: as a condition on objects the planner asked object_may for every object (B-51).
			SELECT f.id, f.title FROM object_roles($1, ARRAY(SELECT parent FROM hits UNION SELECT space FROM hits)) r
			JOIN objects f ON f.id = r.object WHERE r.role >= 1
		)
		SELECT h.id, h.title, h.description, h.page_kind, h.fields, h.parent, coalesce(f.title, ''), h.space, coalesce(s.title, ''), h.changed, h.place
		FROM hits h LEFT JOIN places f ON f.id = h.parent LEFT JOIN places s ON s.id = h.space
		ORDER BY lower(h.title), h.id`, viewer, root, space, MaxPageQuery+1)
	if err != nil {
		return nil, false, err
	}
	rows, err = pgx.CollectRows(found, func(row pgx.CollectableRow) (PageRow, error) {
		var p PageRow
		var raw []byte
		if err := row.Scan(&p.ID, &p.Title, &p.Description, &p.Kind, &raw, &p.Folder, &p.FolderTitle, &p.Space, &p.SpaceTitle, &p.Changed, &p.Place); err != nil {
			return p, err
		}
		p.Fields, err = decodeFields(raw)
		return p, err
	})
	if err != nil {
		return nil, false, err
	}
	if len(rows) > MaxPageQuery {
		rows, more = rows[:MaxPageQuery], true
	}
	// The titles of the pages the references name, decided once each for the viewer (T-195).
	var ids []string
	for _, p := range rows {
		for _, r := range p.Fields.Refs {
			if r.To != "" {
				ids = append(ids, r.To)
			}
		}
	}
	titles, err := db.refTitles(ctx, viewer, ids)
	if err != nil {
		return nil, false, err
	}
	for i := range rows {
		rows[i].RefTitles = titles
	}
	return rows, more, nil
}

// RefKeys are the keys of the reference fields the rows hold, each once, sorted: the columns a query of pages has
// besides PageColumns.
func RefKeys(rows []PageRow) []string {
	var keys []string
	for _, p := range rows {
		for _, k := range p.Fields.RefKeys() {
			if !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	slices.Sort(keys)
	return keys
}
