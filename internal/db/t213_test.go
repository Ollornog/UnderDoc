// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
)

// TestThePoolAnalyzesOnlyThroughImportStatistics (T-213, migration 180): the role of the pool analyzes no table itself,
// neither one of the function nor another; import_statistics analyzes its four and no more; a role without the grant
// may not call it. In both setups, as the function works with the rights of whoever migrated.
func TestThePoolAnalyzesOnlyThroughImportStatistics(t *testing.T) {
	inBothSetups(t, func(t *testing.T, urls URLs, owner string) {
		ctx := inMain()
		db, err := Open(ctx, urls)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		admin := superConn(t, urls)
		analyzed := func() (names []string) {
			t.Helper()
			if err := admin.QueryRow(ctx, `SELECT coalesce(array_agg(relname::text ORDER BY relname), '{}') FROM pg_stat_user_tables
				WHERE last_analyze IS NOT NULL`).Scan(&names); err != nil {
				t.Fatal(err)
			}
			return names
		}
		before := analyzed()
		// PostgreSQL skips a table of another role with a warning, not an error.
		for _, table := range []string{"objects", "grants", "blocks", "block_versions", "accounts", "audit_log"} {
			if _, err := db.pool.Exec(ctx, "ANALYZE "+table); err != nil {
				t.Fatal(err)
			}
		}
		if got := analyzed(); !slices.Equal(got, before) {
			t.Fatalf("the role of the pool analyzed: %v, before %v", got, before)
		}
		if _, err := db.pool.Exec(ctx, "SELECT import_statistics()"); err != nil {
			t.Fatal(err)
		}
		want := append(slices.Clone(before), "block_versions", "blocks", "grants", "objects")
		slices.Sort(want)
		if got := analyzed(); !slices.Equal(got, slices.Compact(want)) {
			t.Errorf("import_statistics analyzed %v, want %v", got, want)
		}

		role := "stranger_" + pgtest.Database(urls)
		execAll(t, admin, "CREATE ROLE "+role+" LOGIN")
		stranger, err := pgx.Connect(ctx, pgtest.As(urls, role))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = stranger.Close(context.Background()) })
		var pgErr *pgconn.PgError
		if _, err := stranger.Exec(ctx, "SELECT import_statistics()"); !errors.As(err, &pgErr) || pgErr.Code != "42501" ||
			!strings.Contains(pgErr.Message, "function import_statistics") {
			t.Errorf("a role without the grant called import_statistics: %v", err)
		}
	})
}

// TestALargeImportSeesItsOwnRows (T-213): after a run that was rolled back and a vacuum, the planner takes the tables
// for empty, and nothing but the import itself can count its rows before it commits. It does (migration 180): by the
// time the entries of rights are written it counts the objects, and as the pages are written it counts their blocks.
// What the import keeps is the same: every object waits for the search index.
func TestALargeImportSeesItsOwnRows(t *testing.T) {
	db, ctx := setup(t)
	const pages = 600
	set := func(dry bool) ImportSet {
		top := &Node{Object: Object{Kind: KindCollection, Title: "Large"}}
		for i := range pages {
			top.Kids = append(top.Kids, &Node{Object: Object{Kind: KindPage, Title: fmt.Sprintf("P%d", i)},
				Blocks:  []Block{{ID: "b1", Body: "Text."}},
				Entries: []RightsEntry{{Kind: ToPerson, Name: bob.Login, Allow: []string{"read", "comment"}}}})
		}
		return ImportSet{DryRun: dry, Tops: []Top{{Title: "Large", Node: top}}}
	}

	// The rehearsal: a dry run, then the vacuum of the rows it left, as autovacuum does it.
	if _, err := db.ImportAll(ctx, anna.Login, set(true)); err != nil {
		t.Fatal(err)
	}
	owner := asOwner(t, db)
	// From here on every new entry and block notes how many rows the planner then counts.
	for _, sql := range []string{
		"VACUUM objects, grants, blocks, block_versions",
		"CREATE TABLE t213_seen (what text, rows real)",
		"GRANT INSERT ON t213_seen TO PUBLIC",
		`CREATE FUNCTION t213_see() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			INSERT INTO public.t213_seen SELECT TG_TABLE_NAME, reltuples FROM pg_class WHERE oid = TG_ARGV[0]::regclass;
			RETURN NULL;
		END $$`,
		"CREATE TRIGGER t213_entry AFTER INSERT ON grants FOR EACH ROW WHEN (NEW.kind = 'person') EXECUTE FUNCTION t213_see('objects')",
		"CREATE TRIGGER t213_block AFTER INSERT ON blocks FOR EACH ROW EXECUTE FUNCTION t213_see('blocks')",
	} {
		if _, err := owner.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	done, err := db.ImportAll(ctx, anna.Login, set(false))
	if err != nil {
		t.Fatal(err)
	}
	var unqueued, entries int
	if err := db.pool.QueryRow(ctx, `SELECT count(*) FROM objects o
		WHERE NOT EXISTS (SELECT 1 FROM search_queue q WHERE q.key = o.id)`).Scan(&unqueued); err != nil {
		t.Fatal(err)
	}
	if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM grants WHERE kind = 'person'").Scan(&entries); err != nil {
		t.Fatal(err)
	}
	if done.Objects != pages+1 || unqueued != 0 || entries != 2*pages || len(done.Skipped) != 0 {
		t.Fatalf("%d objects, %d not queued for the search, %d entries, left out %q", done.Objects, unqueued, entries, done.Skipped)
	}
	var seen int
	var objects, blocks float64
	if err := owner.QueryRow(ctx, `SELECT count(*) FILTER (WHERE what = 'grants'), coalesce(min(rows) FILTER (WHERE what = 'grants'), 0),
		coalesce(max(rows) FILTER (WHERE what = 'blocks'), 0) FROM t213_seen`).Scan(&seen, &objects, &blocks); err != nil {
		t.Fatal(err)
	}
	if seen != 2*pages || objects < float64(done.Objects) {
		t.Errorf("%d entries written, the planner counting %v objects at the least, want %d", seen, objects, done.Objects)
	}
	// Counted again after 64 and after 256 objects.
	if blocks < 200 {
		t.Errorf("the planner counted %v blocks at the most while the pages were written", blocks)
	}
}
