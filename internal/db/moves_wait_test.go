// SPDX-License-Identifier: MIT

package db

import (
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"
)

// How long moves elsewhere in the tenant wait while a large space is deleted (T-54): a deletion holds the lock of moves
// of the tenant through all its rounds of holdTree (follow-up of B-12). A space of n objects (folders of 200 pages each)
// is deleted while a page in another space moves between two folders again and again; every move goes through, the
// deletion takes the whole space, and the log of the test tells how long the deletion took and the longest wait of a
// move. The suite runs it with 2,000 objects; the measurement of docs/rights.md sets more:
//
//	UNDERDOC_MEASURE_OBJECTS=50000 go test -run MovesElsewhereWhileASpaceIsDeleted -v ./internal/db
func TestMovesElsewhereWhileASpaceIsDeleted(t *testing.T) {
	n := 2000
	if v := os.Getenv("UNDERDOC_MEASURE_OBJECTS"); v != "" {
		var err error
		if n, err = strconv.Atoi(v); err != nil || n < 400 {
			t.Fatalf("UNDERDOC_MEASURE_OBJECTS=%q: a number of at least 400", v)
		}
	}
	db, ctx := setup(t)
	big, err := db.createShared(ctx, anna, "Big")
	if err != nil {
		t.Fatal(err)
	}
	// Folders of 200 pages each, written in one statement each: the API would take minutes for 50,000.
	if _, err := db.pool.Exec(ctx, `INSERT INTO objects (id, kind, title, owner, parent, position, area)
		SELECT 'mf' || lpad(g::text, 8, '0'), 'folder', 'F' || g, $1, $2, g, 'docs' FROM generate_series(1, $3::int / 200) g`,
		anna.ID, big.ID, n); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, `INSERT INTO objects (id, kind, title, owner, parent, position, area)
		SELECT 'mp' || lpad(g::text, 8, '0'), 'page', 'P' || g, $1, 'mf' || lpad((1 + (g - 1) / 199)::text, 8, '0'), (g - 1) % 199, 'docs'
		FROM generate_series(1, $2::int - $2::int / 200) g`, anna.ID, n); err != nil {
		t.Fatal(err)
	}
	other, err := db.createShared(ctx, anna, "Other")
	if err != nil {
		t.Fatal(err)
	}
	var folders [2]Object
	for k := range folders {
		if folders[k], err = db.CreateFolder(ctx, anna, fmt.Sprintf("Folder %d", k), other.ID); err != nil {
			t.Fatal(err)
		}
	}
	page, err := db.CreatePage(ctx, anna, "Moving", folders[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	// As the owner: the role of the pool may not analyze, and PostgreSQL skips it with only a warning (T-80).
	if err := db.Analyze(ctx); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	done := make(chan error, 1)
	go func() { done <- db.Delete(asPerson(anna), big.ID, anna.ID) }()
	var longest, total time.Duration
	moves := 0
	var deletion time.Duration
loop:
	for to := 1; ; to = 1 - to {
		at := time.Now()
		if _, err := db.Move(asPerson(anna), page.ID, anna.ID, folders[to].ID, ""); err != nil {
			t.Fatalf("move %d: %v", moves+1, err)
		}
		took := time.Since(at)
		total += took
		moves++
		longest = max(longest, took)
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("the deletion of the space: %v", err)
			}
			deletion = time.Since(started)
			break loop
		default:
		}
	}
	var alive int
	if err := db.pool.QueryRow(ctx, `WITH RECURSIVE down AS (
			SELECT id, deleted_at FROM objects WHERE id = $1
			UNION ALL SELECT c.id, c.deleted_at FROM objects c JOIN down ON c.parent = down.id
		) SELECT count(*) FILTER (WHERE deleted_at IS NULL) FROM down`, big.ID).Scan(&alive); err != nil {
		t.Fatal(err)
	}
	if alive != 0 {
		t.Errorf("%d objects of the space alive after its deletion", alive)
	}
	t.Logf("%d objects: deletion %v; %d moves meanwhile, longest %v, mean %v", n, deletion.Round(time.Millisecond), moves,
		longest.Round(time.Millisecond), (total / time.Duration(moves)).Round(time.Millisecond))
}
