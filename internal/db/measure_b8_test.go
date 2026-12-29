// SPDX-License-Identifier: MIT

//go:build measure

package db

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// TestMeasureAgentReads measures the reads of agents with many accounts (B-8, finding 3). It runs only with
// UNDERDOC_MEASURE set to the number of accounts, under the build tag measure (go test -tags measure -run
// TestMeasureAgentReads -v ./internal/db), and prints the timings and the plans; the numbers go into the pull request,
// not into a threshold.
func TestMeasureAgentReads(t *testing.T) {
	n := os.Getenv("UNDERDOC_MEASURE")
	if n == "" {
		t.Skip("set UNDERDOC_MEASURE to the number of accounts to measure")
	}
	db, ctx := setup(t)
	if _, err := db.pool.Exec(ctx, "INSERT INTO accounts (id, login, name) SELECT 'm' || g, 'm' || g, 'M' || g FROM generate_series(1, $1::int) g", n); err != nil {
		t.Fatal(err)
	}
	space, _ := db.CreateCollection(ctx, anna, "Handbook", "")
	if err := db.SetGrant(ctx, space.ID, admin, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	narrow, _ := db.CreateCollection(ctx, anna, "Narrow", "")
	if err := db.SetGrant(ctx, narrow.ID, admin, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, narrow.ID, admin, ToPerson, "m7", entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	var pages []string
	for i := range 100 {
		parent := space.ID
		if i%2 == 1 {
			parent = narrow.ID
		}
		p, err := db.CreatePage(ctx, anna, fmt.Sprintf("Page %d", i), parent)
		if err != nil {
			t.Fatal(err)
		}
		pages = append(pages, p.ID)
	}
	// The statistics of what the setup made, as the owner (T-80): without them the plans are those of empty tables.
	if err := db.Analyze(ctx); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := db.NoteAgentRead(ctx, anna.ID, pages[0]); err != nil {
		t.Fatal(err)
	}
	t.Logf("note one read: %v", time.Since(start))
	start = time.Now()
	for _, p := range pages {
		if err := db.NoteAgentRead(ctx, anna.ID, p); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("note %d reads one by one: %v", len(pages), time.Since(start))
	var size int64
	if err := db.pool.QueryRow(ctx, "SELECT pg_total_relation_size('agent_reads') + coalesce(pg_total_relation_size(to_regclass('reader_sets')), 0)").Scan(&size); err != nil {
		t.Fatal(err)
	}
	t.Logf("size of the reads: %d bytes", size)
	target, err := db.ReadersOf(ctx, space.ID)
	if err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	some, differ, wider, err := db.ReadsAgainst(ctx, anna.ID, target)
	t.Logf("compare with everyone as target: %v (some %v differ %v wider %v, %v)", time.Since(start), some, differ, wider, err)
	narrowReaders, _ := db.ReadersOf(ctx, narrow.ID)
	start = time.Now()
	some, differ, wider, err = db.ReadsAgainst(ctx, anna.ID, narrowReaders)
	t.Logf("compare with a narrow target: %v (some %v differ %v wider %v, %v)", time.Since(start), some, differ, wider, err)
	for _, q := range measureQueries {
		rows, err := db.pool.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+q.sql, q.args(anna.ID, pages, target)...)
		if err != nil {
			t.Fatal(err)
		}
		var plan []string
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, line)
		}
		rows.Close()
		t.Logf("%s:\n%s", q.name, strings.Join(plan, "\n"))
	}
}

type measureQuery struct {
	name string
	sql  string
	args func(account string, pages []string, target Readers) []any
}

// measureQueries are the statements of a read and of a compare, as NoteAgentRead and ReadsAgainst run them.
var measureQueries = []measureQuery{
	{"note one read", noteReadSQL, func(account string, pages []string, _ Readers) []any { return []any{account, pages[1:2]} }},
	{"compare", readsAgainstSQL, func(account string, _ []string, target Readers) []any {
		return []any{account, nonNil(target.IDs), target.Links > 0, DefaultAgentReadHours, target.Everyone, ""}
	}},
}

// TestMeasureAgentCopies measures an agent's copy of a folder with pages (B-8, finding 4), with UNDERDOC_MEASURE
// accounts, as TestMeasureAgentReads.
func TestMeasureAgentCopies(t *testing.T) {
	n := os.Getenv("UNDERDOC_MEASURE")
	if n == "" {
		t.Skip("set UNDERDOC_MEASURE to the number of accounts to measure")
	}
	db, ctx := setup(t)
	if _, err := db.pool.Exec(ctx, "INSERT INTO accounts (id, login, name) SELECT 'm' || g, 'm' || g, 'M' || g FROM generate_series(1, $1::int) g", n); err != nil {
		t.Fatal(err)
	}
	space, _ := db.CreateCollection(ctx, anna, "Handbook", "")
	if err := db.SetGrant(ctx, space.ID, admin, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	folder, _ := db.CreateFolder(ctx, anna, "Chapter", space.ID)
	for i := range 20 {
		if _, err := db.CreatePage(ctx, anna, fmt.Sprintf("Page %d", i), folder.ID); err != nil {
			t.Fatal(err)
		}
	}
	room, _ := db.CreateCollection(ctx, anna, "Room", "")
	if err := db.SetGrant(ctx, room.ID, admin, ToTenant, "", RoleEdit); err != nil {
		t.Fatal(err)
	}
	// The statistics of what the setup made, as the owner (T-80): without them the plans are those of empty tables.
	if err := db.Analyze(ctx); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := db.Copy(asAgent(anna), folder.ID, anna.ID, room.ID, ""); err != nil {
		t.Fatal(err)
	}
	t.Logf("an agent copies a folder with 20 pages into a room every person reads: %v", time.Since(start))
	small, _ := db.CreateCollection(ctx, anna, "Small room", "")
	start = time.Now()
	if _, err := db.Copy(asAgent(anna), folder.ID, anna.ID, small.ID, ""); err != nil {
		t.Fatal(err)
	}
	t.Logf("an agent copies a folder with 20 pages into a room only its person reads: %v", time.Since(start))
	// Pages with entries of their own: each copy keeps the role its original grants the tenant, so every copy is
	// compared with its original, two full lists of readers each (T-71).
	own, _ := db.CreateFolder(ctx, anna, "Own entries", space.ID)
	if err := db.SetGrant(ctx, own.ID, admin, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	for i := range 20 {
		p, err := db.CreatePage(ctx, anna, fmt.Sprintf("Own %d", i), own.ID)
		if err != nil {
			t.Fatal(err)
		}
		if i%2 == 0 {
			if err := db.SetGrant(ctx, p.ID, admin, ToTenant, "", RoleRead); err != nil {
				t.Fatal(err)
			}
		}
	}
	start = time.Now()
	if _, err := db.Copy(asAgent(anna), own.ID, anna.ID, room.ID, ""); err != nil {
		t.Fatal(err)
	}
	t.Logf("an agent copies a folder with 20 pages with entries of their own into a room every person reads: %v", time.Since(start))
}
