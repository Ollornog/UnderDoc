// SPDX-License-Identifier: MIT

//go:build measure

package db

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestMeasureReaders measures how long the readers of an object take with many accounts (B-14): one object, ReadersOf,
// and the reads of a search with 20 hits as NoteAgentRead keeps them. It runs only with UNDERDOC_MEASURE set to the
// number of accounts, under the build tag measure (go test -tags measure -run TestMeasureReaders -v ./internal/db), and
// prints the timings and the plan; the numbers go into the pull request, not into a threshold.
func TestMeasureReaders(t *testing.T) {
	n := os.Getenv("UNDERDOC_MEASURE")
	if n == "" {
		t.Skip("set UNDERDOC_MEASURE to the number of accounts to measure")
	}
	db, ctx := setup(t)
	if _, err := db.pool.Exec(ctx, "INSERT INTO accounts (id, login, name) SELECT 'm' || g, 'm' || g, 'M' || g FROM generate_series(1, $1::int) g", n); err != nil {
		t.Fatal(err)
	}
	// A group with every fourth account, inside a second group: the read of the narrow space goes through both.
	inner, err := db.CreateGroup(ctx, admin, "Inner", "", "")
	if err != nil {
		t.Fatal(err)
	}
	outer, err := db.CreateGroup(ctx, admin, "Outer", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "INSERT INTO group_members (grp, account) SELECT $1, 'm' || g FROM generate_series(1, $2::int, 4) g", inner.ID, n); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "INSERT INTO group_groups (grp, member) VALUES ($1, $2)", outer.ID, inner.ID); err != nil {
		t.Fatal(err)
	}
	space, _ := db.CreateCollection(ctx, anna, "Handbook", "")
	if err := db.SetGrant(ctx, space.ID, admin, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	narrow, _ := db.CreateCollection(ctx, anna, "Narrow", "")
	if err := db.SetGrant(ctx, narrow.ID, admin, ToGroup, outer.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, narrow.ID, admin, ToPerson, "m5", entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	var pages []string
	for i := range 20 {
		parent := space.ID
		if i%2 == 1 {
			parent = narrow.ID
		}
		f, err := db.CreateFolder(ctx, anna, fmt.Sprintf("Folder %d", i), parent)
		if err != nil {
			t.Fatal(err)
		}
		p, err := db.CreatePage(ctx, anna, fmt.Sprintf("Page %d", i), f.ID)
		if err != nil {
			t.Fatal(err)
		}
		pages = append(pages, p.ID)
	}
	// The statistics of what the setup made, as the owner (T-80): without them the plans are those of empty tables.
	if err := db.Analyze(ctx); err != nil {
		t.Fatal(err)
	}
	for _, p := range pages[:2] {
		var count int
		start := time.Now()
		if err := db.pool.QueryRow(ctx, "SELECT cardinality(object_readers($1))", p).Scan(&count); err != nil {
			t.Fatal(err)
		}
		t.Logf("object_readers of one page: %v (%d readers)", time.Since(start), count)
	}
	// A link to comment on the narrow space, taken by every fourth account (review by the team server, N14): its maker is
	// decided once per link, not once per account that took it.
	if _, err := db.pool.Exec(ctx, `INSERT INTO share_links (id, object, token, mode, created_by)
		VALUES ('9999999301', $1, decode(repeat('ab', 32), 'hex'), 'comment', $2)`, narrow.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "INSERT INTO share_link_users (link, account) SELECT '9999999301', 'm' || g FROM generate_series(2, $1::int, 4) g", n); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		var count int
		start := time.Now()
		if err := db.pool.QueryRow(ctx, "SELECT cardinality(object_readers($1))", pages[1]).Scan(&count); err != nil {
			t.Fatal(err)
		}
		t.Logf("object_readers of a page below a link many took: %v (%d readers)", time.Since(start), count)
	}
	start := time.Now()
	r, err := db.ReadersOf(ctx, pages[1])
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("ReadersOf one page: %v (%s)", time.Since(start), r.Line(anna.ID))
	start = time.Now()
	if err := db.NoteAgentRead(ctx, anna.ID, pages...); err != nil {
		t.Fatal(err)
	}
	t.Logf("note the reads of a search with %d hits: %v", len(pages), time.Since(start))
	// The plan of the body of object_readers, its argument as $1: EXPLAIN of the call shows the call only.
	var body string
	if err := db.pool.QueryRow(ctx, "SELECT prosrc FROM pg_proc WHERE proname = 'object_readers'").Scan(&body); err != nil {
		t.Fatal(err)
	}
	body = regexp.MustCompile(`\bobj\b`).ReplaceAllString(body, "$$1")
	for _, p := range pages[:2] {
		rows, err := db.pool.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+body, p)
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
		t.Logf("object_readers:\n%s", strings.Join(plan, "\n"))
	}
	rows, err := db.pool.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+noteReadSQL, anna.ID, pages)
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
	t.Logf("note the reads of a search:\n%s", strings.Join(plan, "\n"))
}
