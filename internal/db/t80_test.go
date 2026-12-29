// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"
	"slices"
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

// An import analyzes at most once in analyzeEvery per database (review of T-80): within it, a large import leaves the
// statistics to autovacuum and says so; after it, it analyzes again. Where the statistics cannot be brought up to
// date, the import holds and says so, without the cause, and the next large import tries again.
func TestAnImportAnalyzesAtMostEveryTenMinutes(t *testing.T) {
	db, ctx := setup(t)
	tree := func(title string) *Node {
		top := &Node{Object: Object{Kind: KindCollection, Title: title}}
		for i := range AnalyzeAfter {
			top.Kids = append(top.Kids, &Node{Object: Object{Kind: KindPage, Title: fmt.Sprintf("P%d", i)}})
		}
		return top
	}
	first, err := db.Import(ctx, anna.Login, "First", tree("First"))
	if err != nil || len(first.Warnings) != 0 {
		t.Fatalf("the first large import: %q %v", first.Warnings, err)
	}
	_, counted := analyzedObjects(t, db, ctx)
	second, err := db.Import(ctx, anna.Login, "Second", tree("Second"))
	if err != nil || !slices.Equal(second.Warnings, []string{warnAnalyzedLately}) {
		t.Fatalf("the second large import within ten minutes: %q %v", second.Warnings, err)
	}
	if _, rows := analyzedObjects(t, db, ctx); rows != counted {
		t.Errorf("the second import analyzed: %v rows, %v before", rows, counted)
	}
	key := fmt.Sprintf("%s:%d/%s", db.owner.Host, db.owner.Port, db.owner.Database)
	analyzed.Lock()
	analyzed.at[key] = time.Now().Add(-analyzeEvery - time.Second)
	analyzed.Unlock()
	third, err := db.Import(ctx, anna.Login, "Third", tree("Third"))
	if err != nil || len(third.Warnings) != 0 {
		t.Fatalf("the third large import after ten minutes: %q %v", third.Warnings, err)
	}
	if _, rows := analyzedObjects(t, db, ctx); rows < counted+2*AnalyzeAfter {
		t.Errorf("the third import did not analyze: %v rows, %v before the second", rows, counted)
	}
	// The statistics cannot be brought up to date: the import holds, and names no server.
	analyzed.Lock()
	delete(analyzed.at, key)
	analyzed.Unlock()
	good := db.owner
	db.owner = good.Copy()
	db.owner.User = "underdoc_no_such_role"
	failed, err := db.Import(ctx, anna.Login, "Fourth", tree("Fourth"))
	db.owner = good
	if err != nil || !slices.Equal(failed.Warnings, []string{warnNotAnalyzed}) || failed.Objects != AnalyzeAfter+1 {
		t.Fatalf("an import whose statistics fail: %+v %v", failed.Warnings, err)
	}
	if _, err := db.Object(ctx, failed.Top.ID, anna.ID); err != nil {
		t.Errorf("the import whose statistics failed is not there: %v", err)
	}
	analyzed.Lock()
	_, kept := analyzed.at[key]
	analyzed.Unlock()
	if kept {
		t.Error("a failed analyze holds the next large import back")
	}
	if again, err := db.Import(ctx, anna.Login, "Fifth", tree("Fifth")); err != nil || len(again.Warnings) != 0 {
		t.Errorf("the next large import tries again: %q %v", again.Warnings, err)
	}
}
