// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestUnreadNoticesAreDrawnTogether (T-217): migration 183 keeps of the unread replies, and of the unread mentions, of
// one person and page the newest with their number, in each tenant, also where an owner that is no superuser migrates and
// row-level security shows nothing without a tenant. Read notices and the other kinds stay as they are.
func TestUnreadNoticesAreDrawnTogether(t *testing.T) {
	for _, setupName := range []string{"a superuser migrates", "the owner migrates"} {
		t.Run(setupName, func(t *testing.T) {
			ctx := context.Background()
			urls := pgtest.URL(t)
			if setupName == "the owner migrates" {
				urls, _ = pgtest.OwnerMigrates(t, urls)
			}
			conn, err := pgx.Connect(ctx, urls.Migrate)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close(ctx) }()
			if err := migrate(ctx, conn, 182); err != nil {
				t.Fatal(err)
			}
			if _, err := conn.Exec(ctx, "INSERT INTO tenants (id, name) VALUES ('acme', 'Acme')"); err != nil {
				t.Fatal(err)
			}
			tenants := []string{tenant.Main, "acme"}
			for _, tenantID := range tenants {
				for _, step := range []string{
					"SELECT set_config('underdoc.tenant', '" + tenantID + "', false)",
					`INSERT INTO accounts (id, login, name) VALUES ('u-anna', 'anna', 'Anna'), ('u-bob', 'bob', 'Bob'), ('u-carl', 'carl', 'Carl')`,
					// ref numbers the rows, to see which of them stay.
					`INSERT INTO notices (account, kind, page, ref, by, read_at) VALUES
						('u-bob', 'mention', 'p1', '1', 'u-anna', now()),
						('u-bob', 'mention', 'p1', '2', 'u-anna', NULL),
						('u-bob', 'mention', 'p1', '3', 'u-anna', NULL),
						('u-bob', 'reply', 'p1', '4', 'u-anna', NULL),
						('u-bob', 'mention', 'p1', '5', 'u-carl', NULL),
						('u-bob', 'mention', 'p2', '6', 'u-anna', NULL),
						('u-carl', 'mention', 'p1', '7', 'u-anna', NULL),
						('u-bob', 'master', 'p1', '8', 'u-anna', NULL),
						('u-bob', 'master', 'p1', '9', 'u-anna', NULL),
						('u-bob', 'reply', 'p1', '10', 'u-anna', NULL)`,
					"SELECT set_config('underdoc.tenant', '', false)",
				} {
					if _, err := conn.Exec(ctx, step); err != nil {
						t.Fatalf("%s: %s: %v", tenantID, step, err)
					}
				}
			}
			if err := migrate(ctx, conn, 183); err != nil {
				t.Fatal(err)
			}
			rows, err := superConn(t, urls).Query(ctx, "SELECT tenant, ref, times, by FROM notices ORDER BY tenant, ref::int")
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			var tenantID, ref, by string
			var times int
			if _, err := pgx.ForEachRow(rows, []any{&tenantID, &ref, &times, &by}, func() error {
				got = append(got, fmt.Sprintf("%s %s x%d %s", tenantID, ref, times, by))
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			var want []string
			for _, id := range []string{"acme", tenant.Main} {
				for _, row := range []string{"1 x1 u-anna", "5 x3 u-carl", "6 x1 u-anna", "7 x1 u-anna", "8 x1 u-anna", "9 x1 u-anna", "10 x2 u-anna"} {
					want = append(want, id+" "+row)
				}
			}
			if !same(got, want...) {
				t.Errorf("after the migration:\n%q\nwant\n%q", got, want)
			}
		})
	}
}
