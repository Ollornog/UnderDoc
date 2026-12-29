// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// AnalyzeAfter is how many objects an import makes before it brings the statistics of the planner up to date (T-80).
const AnalyzeAfter = 500

// ErrNotAnalyzed is statistics that could not be brought up to date (Analyze). An import tells it as a warning of its
// result instead (Imported.Warnings): it was made and committed, the planner learns of it when autovacuum comes by.
var ErrNotAnalyzed = errors.New("imported, but the statistics of the database were not brought up to date")

// Analyze brings the statistics of the planner up to date for the whole database (T-80). Without them the recursive
// queries of the rights (the trees of holdTree, delete and object_tree_denied) take the plan for empty tables and go
// quadratic: at 10,000 accounts seconds each. It runs as the role of the URL, on a connection of its own: the role the
// pool steps down to (AppRole) may not analyze, and PostgreSQL skips the tables it does not own with only a warning.
// Statistics hold no rows a tenant could read: pg_stats hides what row-level security guards.
func (db *DB) Analyze(ctx context.Context) error {
	conn, err := pgx.ConnectConfig(ctx, db.owner)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotAnalyzed, err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if _, err := conn.Exec(ctx, "ANALYZE"); err != nil {
		return fmt.Errorf("%w: %w", ErrNotAnalyzed, err)
	}
	return nil
}

// analyzeEvery is how often imports bring the statistics up to date at most, per database and process (review of
// T-80): anyone who may import a zip of AnalyzeAfter objects could otherwise make the whole database analyze again and
// again. An import within it leaves the statistics to autovacuum, and says so.
var analyzeEvery = 10 * time.Minute

// analyzed is when an import last brought the statistics of each database up to date, in this process.
var analyzed = struct {
	sync.Mutex
	at map[string]time.Time
}{at: map[string]time.Time{}}

// Warnings of an import about the statistics (T-80): the import holds either way.
const (
	warnNotAnalyzed    = "imported, but the statistics of the database were not brought up to date: the planner learns of it when autovacuum comes by"
	warnAnalyzedLately = "the statistics of the database were brought up to date less than 10 minutes ago, after another import: these objects follow when autovacuum comes by"
)

// analyzeImport brings the statistics up to date after a large import, at most once in analyzeEvery per database, and
// tells as a warning where it did not: the import is committed, and a failure here is no failure of it. The cause is
// not told, as it may name the server.
func (db *DB) analyzeImport(ctx context.Context) string {
	key := fmt.Sprintf("%s:%d/%s", db.owner.Host, db.owner.Port, db.owner.Database)
	analyzed.Lock()
	if last, ok := analyzed.at[key]; ok && time.Since(last) < analyzeEvery {
		analyzed.Unlock()
		return warnAnalyzedLately
	}
	analyzed.at[key] = time.Now()
	analyzed.Unlock()
	if err := db.Analyze(ctx); err != nil {
		// The next large import tries again.
		analyzed.Lock()
		delete(analyzed.at, key)
		analyzed.Unlock()
		return warnNotAnalyzed
	}
	return ""
}
