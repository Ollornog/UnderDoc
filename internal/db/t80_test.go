// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// analyzedObjects is when the statistics of objects were last brought up to date by hand, zero for never, and how many
// rows the planner takes it for.
func analyzedObjects(t *testing.T, db *DB, ctx context.Context) (time.Time, float64) {
	t.Helper()
	var at *time.Time
	var rows float64
	if err := db.pool.QueryRow(ctx, `SELECT s.last_analyze, c.reltuples FROM pg_stat_user_tables s JOIN pg_class c ON c.oid = s.relid
		WHERE s.relname = 'objects'`).Scan(&at, &rows); err != nil {
		t.Fatal(err)
	}
	if at == nil {
		return time.Time{}, rows
	}
	return *at, rows
}

// The statistics after an import (T-80): the role of the pool may not analyze, PostgreSQL skips its tables with only
// a warning, so a measuring test that analyzes through the pool measures without statistics; Analyze does it as the
// owner. A large import brings them up to date after its commit, a small one leaves it to autovacuum.
func TestALargeImportBringsTheStatisticsUpToDate(t *testing.T) {
	db, ctx := setup(t)
	space, err := db.createShared(ctx, anna, "Rows")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, `INSERT INTO objects (id, kind, title, owner, parent, position, area)
		SELECT 'an' || lpad(g::text, 8, '0'), 'page', 'P' || g, $1, $2, g, 'docs' FROM generate_series(1, 300) g`, anna.ID, space.ID); err != nil {
		t.Fatal(err)
	}
	// reltuples is written by ANALYZE itself, in the catalog, and seen at once.
	if _, err := db.pool.Exec(ctx, "ANALYZE objects"); err != nil {
		t.Fatal(err)
	}
	if at, rows := analyzedObjects(t, db, ctx); !at.IsZero() || rows >= 300 {
		t.Fatalf("the role of the pool analyzed objects (%v, %v rows); the measuring tests could do without Analyze", at, rows)
	}
	if err := db.Analyze(ctx); err != nil {
		t.Fatal(err)
	}
	if _, rows := analyzedObjects(t, db, ctx); rows < 300 {
		t.Fatalf("Analyze as the owner left objects at %v rows", rows)
	}
	if _, err := db.pool.Exec(ctx, "DELETE FROM objects WHERE id LIKE 'an%'"); err != nil {
		t.Fatal(err)
	}
	// From here on the rows the planner counts tell whether an import analyzed: about 300 until it does.
	tree := func(title string, n int) *Node {
		top := &Node{Object: Object{Kind: KindCollection, Title: title}}
		for i := range n {
			top.Kids = append(top.Kids, &Node{Object: Object{Kind: KindPage, Title: fmt.Sprintf("P%d", i)}})
		}
		return top
	}
	small, err := db.Import(ctx, anna.Login, "Small", tree("Small", AnalyzeAfter-2))
	if err != nil || small.Objects != AnalyzeAfter-1 {
		t.Fatalf("the small import made %d objects: %v", small.Objects, err)
	}
	if _, rows := analyzedObjects(t, db, ctx); rows >= AnalyzeAfter {
		t.Errorf("an import of %d objects analyzed: %v rows", small.Objects, rows)
	}
	// A dry run committed nothing and analyzes nothing: the planner still counts what it counted before the small import.
	dry, err := db.ImportAll(ctx, anna.Login, ImportSet{DryRun: true, Tops: []Top{{Title: "Dry", Node: tree("Dry", AnalyzeAfter)}}})
	if err != nil || dry.Objects < AnalyzeAfter {
		t.Fatalf("the dry run would make %d objects: %v", dry.Objects, err)
	}
	if _, rows := analyzedObjects(t, db, ctx); rows >= AnalyzeAfter-1 {
		t.Errorf("a dry run of %d objects analyzed: %v rows", dry.Objects, rows)
	}
	large, err := db.Import(ctx, anna.Login, "Large", tree("Large", AnalyzeAfter-1))
	if err != nil || large.Objects != AnalyzeAfter {
		t.Fatalf("the large import made %d objects: %v", large.Objects, err)
	}
	at, rows := analyzedObjects(t, db, ctx)
	if at.IsZero() || rows < 2*AnalyzeAfter-1 {
		t.Errorf("after an import of %d objects the statistics are of %v and count %v rows", large.Objects, at, rows)
	}
}
