// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestReviewAReleaseCoversWhatLayBelowAtTheRequestAndTheDecision (B-42): a release of a folder kept its objects only at
// the decision (B-30), so the one who asked could move a page below the folder between the request and the decision,
// and out again afterwards; the one who decided saw the title of the folder only. Now a release covers what lay below
// its object both at the request and at the decision: a page moved in between, or made there, stays outside, and so
// does one moved out in between; what is moved after the decision changes nothing (B-30). LogEntries shows by name
// exactly the objects the decision kept, in the class access and in the others.
func TestReviewAReleaseCoversWhatLayBelowAtTheRequestAndTheDecision(t *testing.T) {
	db, ctx := setup(t)
	on := DefaultLogSettings()
	on.AccessOn, on.AccessConfirmed = true, "the works agreement of 2026-12-31"
	if err := db.SetLogSettings(ctx, on); err != nil {
		t.Fatal(err)
	}
	auditor := Actor{ID: carl.ID, Auditor: true}
	team, err := db.CreateCollection(ctx, anna, "Team", "")
	if err != nil {
		t.Fatal(err)
	}
	folder := func(title string) string {
		t.Helper()
		f, err := db.CreateFolder(ctx, anna, title, team.ID)
		if err != nil {
			t.Fatal(err)
		}
		return f.ID
	}
	released, elsewhere := folder("Released"), folder("Elsewhere")
	titles := map[string]string{team.ID: "Team", released: "Released", elsewhere: "Elsewhere"}
	page := func(title, parent string) string {
		t.Helper()
		p, err := db.CreatePage(ctx, anna, title, parent)
		if err != nil {
			t.Fatal(err)
		}
		titles[p.ID] = title
		return p.ID
	}
	move := func(id, to string) {
		t.Helper()
		if _, err := db.Move(ctx, id, anna.ID, to, ""); err != nil {
			t.Fatal(err)
		}
	}
	stays := page("Stays", released)
	movedIn := page("Moved in", elsewhere)
	movedOut := page("Moved out", released)
	laterIn := page("Later in", elsewhere)
	laterOut := page("Later out", released)

	now := time.Now()
	id, err := db.AskLogRelease(ctx, auditor, LogReleaseAsk{Reason: "the folder Released", Since: now.Add(-2 * time.Hour),
		Until: now.Add(time.Hour), Object: released})
	if err != nil {
		t.Fatal(err)
	}
	// Between the request and the decision: one page moved in, one made there, one moved out.
	move(movedIn, released)
	madeIn := page("Made in", released)
	move(movedOut, elsewhere)
	if err := db.DecideLogRelease(ctx, admin, id, true); err != nil {
		t.Fatal(err)
	}
	// After the decision: nothing changes the release any more (B-30).
	move(laterIn, released)
	move(laterOut, elsewhere)

	// Bob on every object: a grant (the class audit) and a read (the class access), each read at a moment of its own.
	i := 0
	for object, title := range titles {
		if err := db.Log(ctx, bob.ID, LogGrant, object, "grant on "+title); err != nil {
			t.Fatal(err)
		}
		i++
		if _, err := db.pool.Exec(ctx, `INSERT INTO audit_log (actor, action, object, detail, via, at) VALUES ($1, $2, $3, $4, '', $5)`,
			bob.ID, LogOpen, object, "read of "+title, now.Add(-time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}

	want := map[string]bool{released: true, stays: true, laterOut: true}
	kept := func(atDecision bool) map[string]bool {
		t.Helper()
		rows, err := db.pool.Query(ctx, "SELECT object FROM log_release_objects WHERE release = $1 AND at_decision = $2", id, atDecision)
		if err != nil {
			t.Fatal(err)
		}
		objects, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, o := range objects {
			out[o] = true
		}
		return out
	}
	if got := kept(false); !maps.Equal(got, map[string]bool{released: true, stays: true, movedOut: true, laterOut: true}) {
		t.Errorf("the request keeps %v", names(got, titles))
	}
	if got := kept(true); !maps.Equal(got, want) {
		t.Errorf("the decision keeps %v, want %v", names(got, titles), names(want, titles))
	}

	// What LogEntries shows by name is the set of the decision, nothing of the pages moved or made in between.
	entries, err := db.LogEntries(ctx, auditor, LogFilter{Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	grants, shown := map[string]bool{}, map[string]bool{}
	for _, e := range entries {
		if e.Detail == "grant on "+titles[e.Object] {
			grants[e.Object] = true
			if byName(e, bob.ID) {
				shown[e.Object] = true
			}
		}
	}
	if len(grants) != len(titles) {
		t.Fatalf("the auditor reads the grants on %v of %d objects", names(grants, titles), len(titles))
	}
	if !maps.Equal(shown, want) {
		t.Errorf("the grants by name are on %v, want %v", names(shown, titles), names(want, titles))
	}
	got, _ := readsOf(t, db, ctx, auditor, LogFilter{Limit: 500})
	wantReads := map[string]bool{}
	for object := range want {
		wantReads["read of "+titles[object]] = true
	}
	if !maps.Equal(got, wantReads) {
		t.Errorf("the reads of bob: %v, want %v", got, wantReads)
	}
	for _, p := range []string{movedIn, madeIn, movedOut, laterIn} {
		if e := entryOf(t, db, ctx, auditor, "grant on "+titles[p]); e.Pseudonym == "" {
			t.Errorf("the grant on %s shows by name: %+v", titles[p], e)
		}
	}
}

// names are the titles of a set of objects, sorted, for a message.
func names(set map[string]bool, titles map[string]string) []string {
	var out []string
	for o := range set {
		out = append(out, titles[o])
	}
	slices.Sort(out)
	return out
}

// TestTheObjectsOfARequestAskedBeforeMigration174 (B-42): a release of a space asked for before migration 174 and not
// yet decided has no objects of its request; 174 keeps what lies below its object then, in each tenant, also where an
// owner that is no superuser migrates and row-level security shows nothing without a tenant (B-40). A page moved below
// the space after 174 and before the decision stays outside. A release decided before keeps the objects of its decision.
func TestTheObjectsOfARequestAskedBeforeMigration174(t *testing.T) {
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
			if err := migrate(ctx, conn, 173); err != nil {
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
					// Release 1 decided before 174, by the trigger of 168; release 2 asked for and open.
					`INSERT INTO log_releases (asked_by, reason, since, until, object)
						VALUES ('u-carl', 'an inquiry', now() - interval '1 day', now() + interval '1 day', 'ppppppppp1'),
							('u-carl', 'another inquiry', now() - interval '1 day', now() + interval '1 day', 'ppppppppp1')`,
					`UPDATE log_releases SET decided_by = 'u-anna', decided_at = now(), released = true, expires_at = now() + interval '1 day'
						WHERE reason = 'an inquiry'`)
			}
			if err := migrate(ctx, conn, 174); err != nil {
				t.Fatal(err)
			}
			for _, tenantID := range tenants {
				inTenant(tenantID,
					`UPDATE objects SET parent = 'ppppppppp1' WHERE id = 'ppppppppp3'`,
					`UPDATE log_releases SET decided_by = 'u-anna', decided_at = now(), released = true, expires_at = now() + interval '1 day'
						WHERE reason = 'another inquiry'`)
			}
			rows, err := superConn(t, urls).Query(ctx, `SELECT o.tenant, r.reason, o.at_decision, o.object FROM log_release_objects o
				JOIN log_releases r ON r.tenant = o.tenant AND r.id = o.release ORDER BY 1, 2, 3, 4`)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string][]string{}
			for rows.Next() {
				var tenantID, reason, object string
				var atDecision bool
				if err := rows.Scan(&tenantID, &reason, &atDecision, &object); err != nil {
					t.Fatal(err)
				}
				stage := "request"
				if atDecision {
					stage = "decision"
				}
				got[tenantID+" "+reason+" "+stage] = append(got[tenantID+" "+reason+" "+stage], object)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			both := []string{"ppppppppp1", "ppppppppp2"}
			for _, tenantID := range tenants {
				for key, want := range map[string][]string{
					"an inquiry request":       nil,
					"an inquiry decision":      both,
					"another inquiry request":  both,
					"another inquiry decision": both,
				} {
					if g := got[tenantID+" "+key]; !slices.Equal(g, want) {
						t.Errorf("%s: %s keeps %v, want %v", tenantID, key, g, want)
					}
				}
			}
		})
	}
}
