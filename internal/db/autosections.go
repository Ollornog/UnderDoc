// SPDX-License-Identifier: MIT

package db

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// What the automatic sections of a page are computed from (T-30): who links here, the records among them, the pages of
// a folder its overview does not link yet, the pages below a folder by their tags. They are computed when a page shows,
// for its reader, and never stored in its text or exported: each answer holds only what the viewer may read and what is
// not in the trash.

// maxAuto is the most pages one automatic section names.
const maxAuto = 200

// PageRef is a page an automatic section names.
type PageRef struct {
	ID, Title, Kind string
	Tags            []string
}

func scanPageRefs(rows pgx.Rows) ([]PageRef, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (PageRef, error) {
		var p PageRef
		err := row.Scan(&p.ID, &p.Title, &p.Kind, &p.Tags)
		return p, err
	})
}

// LinksHere returns the pages the viewer reads that link to an object the viewer reads (page_links, migration 049),
// by title.
func (db *DB) LinksHere(ctx context.Context, objectID, viewer string) ([]PageRef, error) {
	if _, err := db.Object(ctx, objectID, viewer); err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `SELECT o.id, o.title, coalesce(o.page_kind, ''), o.tags FROM objects o
		WHERE o.id IN (SELECT page FROM page_links WHERE target = $2) AND o.id <> $2 AND `+alive+` AND `+visible+`
		ORDER BY lower(o.title), o.id LIMIT $3`, viewer, objectID, maxAuto)
	if err != nil {
		return nil, err
	}
	return scanPageRefs(rows)
}

// LinkTarget is an object a page links to: a page, a file, a folder or whatever else has an address.
type LinkTarget struct {
	ID, Title string
	// Kind is the kind of the object, such as a page or a file.
	Kind string
}

// LinksFrom returns the objects a page the viewer reads links to (page_links, migration 049), by title: the inverse of
// LinksHere. What the viewer does not read, what is in the trash and what is no object is not named.
func (db *DB) LinksFrom(ctx context.Context, pageID, viewer string) ([]LinkTarget, error) {
	if _, err := db.Object(ctx, pageID, viewer); err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `SELECT o.id, o.title, o.kind FROM objects o
		WHERE o.id IN (SELECT target FROM page_links WHERE page = $2) AND o.id <> $2 AND `+alive+` AND `+visible+`
		ORDER BY lower(o.title), o.id LIMIT $3`, viewer, pageID, maxAuto)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (LinkTarget, error) {
		var t LinkTarget
		err := row.Scan(&t.ID, &t.Title, &t.Kind)
		return t, err
	})
}

// NotLinkedFrom returns the pages beside an overview, in its folder, that the overview neither links to nor embeds: what
// its folder holds that the overview does not lead to yet. Only a page of the kind overview has them.
func (db *DB) NotLinkedFrom(ctx context.Context, overviewID, viewer string) ([]PageRef, error) {
	o, err := db.Object(ctx, overviewID, viewer)
	if err != nil {
		return nil, err
	}
	if o.Kind != KindPage || o.PageKind != pagekind.Overview || o.Parent == "" {
		return nil, nil
	}
	rows, err := db.pool.Query(ctx, `SELECT o.id, o.title, coalesce(o.page_kind, ''), o.tags FROM objects o
		WHERE o.parent = $2 AND o.kind = 'page' AND o.id <> $3 AND `+alive+` AND `+visible+`
		  AND o.id NOT IN (SELECT target FROM page_links WHERE page = $3)
		  AND o.id NOT IN (SELECT target FROM refs WHERE page = $3)
		ORDER BY o.position, lower(o.title), o.id LIMIT $4`, viewer, o.Parent, o.ID, maxAuto)
	if err != nil {
		return nil, err
	}
	return scanPageRefs(rows)
}

// TaggedBelow returns the pages with tags below the folder of an overview, the overview's own subtree of its folder: the
// pages per tag of that folder. Only a page of the kind overview has them.
func (db *DB) TaggedBelow(ctx context.Context, overviewID, viewer string) ([]PageRef, error) {
	o, err := db.Object(ctx, overviewID, viewer)
	if err != nil {
		return nil, err
	}
	if o.Kind != KindPage || o.PageKind != pagekind.Overview || o.Parent == "" {
		return nil, nil
	}
	rows, err := db.pool.Query(ctx, `WITH RECURSIVE below AS (
			SELECT id, 1 AS depth FROM objects WHERE parent = $2
			UNION ALL SELECT c.id, b.depth + 1 FROM objects c JOIN below b ON c.parent = b.id WHERE b.depth < 20
		)
		SELECT o.id, o.title, coalesce(o.page_kind, ''), o.tags FROM objects o
		WHERE o.id IN (SELECT id FROM below) AND o.kind = 'page' AND o.id <> $3 AND cardinality(o.tags) > 0 AND `+alive+` AND `+visible+`
		ORDER BY lower(o.title), o.id LIMIT $4`, viewer, o.Parent, o.ID, maxAuto)
	if err != nil {
		return nil, err
	}
	return scanPageRefs(rows)
}
