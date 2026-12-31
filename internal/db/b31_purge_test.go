// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
)

// TestReviewThePoolDeletesYoungEntriesByArchiving: the pool may not delete young entries of the log (T-157,
// docs/rights.md "can neither delete young entries"), but it could set a tenant archived (UPDATE on tenants) and purge
// it at once (PurgeTenant runs on the pool, log_purge asked only for the state): the log of the tenant, minutes old,
// was gone (review of wave 1, B-31). Now the moment of archiving is the database's, the pool cannot write it, and
// log_purge waits 30 days from it.
func TestReviewThePoolDeletesYoungEntriesByArchiving(t *testing.T) {
	urls := pgtest.URL(t)
	db, conn, _ := openTwo(t, urls)
	ctx := context.Background()
	var pgErr *pgconn.PgError
	for _, sql := range []string{
		"UPDATE tenants SET state = 'archived', archived_at = now() - interval '1 year' WHERE id = 'acme'",
		"UPDATE tenants SET archived_at = now() - interval '1 year' WHERE id = 'acme'",
		"INSERT INTO tenants (id, name, state, archived_at) VALUES ('beta', 'Beta', 'archived', now() - interval '1 year')",
	} {
		if _, err := conn.Exec(ctx, sql); !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("the pool sets the moment of archiving: %s: %v", sql, err)
		}
	}
	if _, err := conn.Exec(ctx, "UPDATE tenants SET state = 'archived' WHERE id = 'acme'"); err != nil {
		t.Fatalf("the pool archives acme: %v", err)
	}
	var at time.Time
	if err := superConn(t, urls).QueryRow(ctx, "SELECT archived_at FROM tenants WHERE id = 'acme'").Scan(&at); err != nil || time.Since(at) > time.Minute {
		t.Errorf("the moment of archiving: %v, %v", at, err)
	}
	if err := db.PurgeTenant(inMain(), "acme", "acme"); !errors.Is(err, ErrArchivedRecently) {
		t.Errorf("the purge right after archiving: %v", err)
	}
	// Past the check of PurgeTenant: log_purge itself refuses, as the tenant of the connection.
	if _, err := conn.Exec(ctx, "SELECT set_config('underdoc.tenant', 'acme', false)"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "SELECT log_purge()"); !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("log_purge right after archiving: %v", err)
	}
	var n int
	if err := superConn(t, urls).QueryRow(ctx, "SELECT count(*) FROM audit_log WHERE tenant = 'acme'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Errorf("the pool deleted the young log of acme (three entries of the audit, just written) by archiving and purging it")
	}
	// Restored and archived again, the 30 days start anew; a tenant restored has no moment of archiving.
	execAll(t, superConn(t, urls), "UPDATE tenants SET archived_at = now() - interval '31 days' WHERE id = 'acme'")
	if _, err := conn.Exec(ctx, "UPDATE tenants SET state = 'active' WHERE id = 'acme'"); err != nil {
		t.Fatal(err)
	}
	var gone bool
	if err := superConn(t, urls).QueryRow(ctx, "SELECT archived_at IS NULL FROM tenants WHERE id = 'acme'").Scan(&gone); err != nil || !gone {
		t.Errorf("a tenant restored keeps its moment of archiving: %v", err)
	}
	if _, err := conn.Exec(ctx, "UPDATE tenants SET state = 'archived' WHERE id = 'acme'"); err != nil {
		t.Fatal(err)
	}
	if err := db.PurgeTenant(inMain(), "acme", "acme"); !errors.Is(err, ErrArchivedRecently) {
		t.Errorf("the purge right after archiving again: %v", err)
	}
	// 30 days on, the purge goes.
	execAll(t, superConn(t, urls), "UPDATE tenants SET archived_at = now() - interval '31 days' WHERE id = 'acme'")
	if err := db.PurgeTenant(inMain(), "acme", "acme"); err != nil {
		t.Fatalf("the purge 31 days after archiving: %v", err)
	}
}
