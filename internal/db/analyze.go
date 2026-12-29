// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// AnalyzeAfter is how many objects an import makes before it brings the statistics of the planner up to date (T-80).
const AnalyzeAfter = 500

// ErrNotAnalyzed is an import that was made and committed, but whose statistics could not be brought up to date: the
// import holds, the planner learns of it when autovacuum comes by.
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
