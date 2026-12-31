// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestTheObjectsOfAReleaseDecidedBeforeMigration168 (B-40): a release of a space, released before migration 168, in two
// tenants. 168 kept its objects only where a superuser migrated: log_releases and objects force row-level security, and
// it set no tenant, so an owner that is no superuser kept none, and the release showed nothing. Migration 173 goes
// through the tenants and keeps them; a release that has its objects keeps them as they are, so a page moved below the
// space between the two migrations comes into no release 168 had kept (B-30); run again, 173 changes nothing.
func TestTheObjectsOfAReleaseDecidedBeforeMigration168(t *testing.T) {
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
			inTenant := func(tenantID string, steps ...string) {
				t.Helper()
				if _, err := conn.Exec(ctx, "SELECT set_config('underdoc.tenant', $1, false)", tenantID); err != nil {
					t.Fatal(err)
				}
				for _, step := range steps {
					if _, err := conn.Exec(ctx, step); err != nil {
						t.Fatalf("%s: %s: %v", tenantID, step, err)
					}
				}
				if _, err := conn.Exec(ctx, "SELECT set_config('underdoc.tenant', '', false)"); err != nil {
					t.Fatal(err)
				}
			}
			if err := migrate(ctx, conn, 167); err != nil {
				t.Fatal(err)
			}
			tenants := []string{tenant.Main, "acme"}
			if _, err := conn.Exec(ctx, "INSERT INTO tenants (id, name) VALUES ('acme', 'Acme')"); err != nil {
				t.Fatal(err)
			}
			for _, tenantID := range tenants {
				inTenant(tenantID,
					`INSERT INTO accounts (id, login, name) VALUES ('u-anna', 'anna', 'Anna'), ('u-carl', 'carl', 'Carl')`,
					`INSERT INTO objects (id, kind, title, owner, parent, area) VALUES
						('ppppppppp1', 'collection', 'Space', 'u-anna', NULL, 'docs'),
						('ppppppppp2', 'page', 'Page', 'u-anna', 'ppppppppp1', 'docs'),
						('ppppppppp5', 'collection', 'Other', 'u-anna', NULL, 'docs'),
						('ppppppppp3', 'page', 'Elsewhere', 'u-anna', 'ppppppppp5', 'docs')`,
					`INSERT INTO log_releases (asked_by, reason, since, until, object, decided_by, decided_at, released, expires_at)
						VALUES ('u-carl', 'an inquiry', now() - interval '1 day', now() + interval '1 day', 'ppppppppp1',
							'u-anna', now(), true, now() + interval '7 days')`)
			}
			if err := migrate(ctx, conn, 168); err != nil {
				t.Fatal(err)
			}
			// Moved below the space after 168: it lay elsewhere when the release was decided.
			for _, tenantID := range tenants {
				inTenant(tenantID, `UPDATE objects SET parent = 'ppppppppp1' WHERE id = 'ppppppppp3'`)
			}
			if err := migrate(ctx, conn, 173); err != nil {
				t.Fatal(err)
			}
			kept := func() map[string][]string {
				t.Helper()
				rows, err := superConn(t, urls).Query(ctx, "SELECT tenant, object FROM log_release_objects ORDER BY tenant, object")
				if err != nil {
					t.Fatal(err)
				}
				out := map[string][]string{}
				for rows.Next() {
					var tenantID, object string
					if err := rows.Scan(&tenantID, &object); err != nil {
						t.Fatal(err)
					}
					out[tenantID] = append(out[tenantID], object)
				}
				if err := rows.Err(); err != nil {
					t.Fatal(err)
				}
				return out
			}
			// Where 168 kept the objects, they stay as they were; where it kept none, 173 keeps what lies below now, the
			// best there is, as 168 says of the releases before it.
			want := []string{"ppppppppp1", "ppppppppp2"}
			if setupName == "the owner migrates" {
				want = []string{"ppppppppp1", "ppppppppp2", "ppppppppp3"}
			}
			got := kept()
			for _, tenantID := range tenants {
				if !slices.Equal(got[tenantID], want) {
					t.Errorf("%s: the release keeps %v, want %v", tenantID, got[tenantID], want)
				}
			}
			sql, err := migrations.ReadFile("migrations/173_release_objects_per_tenant.sql")
			if err != nil {
				t.Fatal(err)
			}
			for _, tenantID := range tenants {
				inTenant(tenantID, `INSERT INTO objects (id, kind, title, owner, parent, area) VALUES ('ppppppppp4', 'page', 'Later', 'u-anna', 'ppppppppp1', 'docs')`)
			}
			if _, err := conn.Exec(ctx, string(sql)); err != nil {
				t.Fatal(err)
			}
			if again := kept(); !slices.Equal(again[tenant.Main], got[tenant.Main]) || !slices.Equal(again["acme"], got["acme"]) {
				t.Errorf("173 run again changed the objects of the releases: %v, before %v", again, got)
			}
		})
	}
}

// TestAnExpiredReleaseOfAnObjectGoesWithItsObjects (B-34 with B-30): ExpireLog deletes a release run out long ago; the
// pool may not delete from log_release_objects, the foreign key deletes its objects with it (ON DELETE CASCADE).
func TestAnExpiredReleaseOfAnObjectGoesWithItsObjects(t *testing.T) {
	db, ctx := setup(t)
	auditor := Actor{ID: carl.ID, Auditor: true}
	team, _ := db.CreateCollection(ctx, anna, "Team", "")
	page, _ := db.CreatePage(ctx, anna, "Page", team.ID)
	now := time.Now()
	id, err := db.AskLogRelease(ctx, auditor, LogReleaseAsk{Reason: "the team", Since: now.Add(-time.Hour), Until: now.Add(time.Hour), Object: team.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DecideLogRelease(ctx, admin, id, true); err != nil {
		t.Fatal(err)
	}
	var kept int
	if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM log_release_objects WHERE release = $1 AND at_decision", id).Scan(&kept); err != nil || kept != 2 {
		t.Fatalf("the release keeps %d objects (%v), want the team and %s", kept, err, page.ID)
	}
	if _, err := asWriter(t, db).pool.Exec(ctx, "UPDATE log_releases SET asked_at = now() - interval '400 days', expires_at = now() - interval '1 day' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExpireLog(ctx); err != nil {
		t.Fatalf("the expiry: %v", err)
	}
	var left int
	if err := asWriter(t, db).pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM log_releases WHERE id = $1) + (SELECT count(*) FROM log_release_objects WHERE release = $1)", id).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("%d rows of the release are left after its retention", left)
	}
}
