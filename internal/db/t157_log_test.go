// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// openTwo opens the database of urls with main and acme, three entries of the class audit in each, and returns it
// with a connection of the pool set to main.
func openTwo(t *testing.T, urls URLs) (*DB, *pgx.Conn, context.Context) {
	t.Helper()
	main := inMain()
	db, err := Open(main, urls)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if _, err := db.CreateTenant(main, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	for _, c := range []context.Context{main, acme} {
		for _, detail := range []string{"one", "two", "three"} {
			if err := db.Log(c, bob.ID, LogGrant, "", detail); err != nil {
				t.Fatal(err)
			}
		}
	}
	pooled, err := db.pool.Acquire(main)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pooled.Release)
	return db, pooled.Conn(), acme
}

// TestThePoolChangesNoEntryOfTheLog: the role of the pool reads the log and adds to it, and changes or deletes no
// entry and no row of the chain of the audit, in both setups (T-157 part B, M12 of ADR-41): UPDATE, DELETE and TRUNCATE
// on audit_log, audit_chain and audit_chain_gone fail with a missing right, as does writing a row of the chain, calling
// the trigger of the chain, and a temporary table of its own named audit_chain does not take the place of the real one
// in the trigger. The chains of both tenants stay whole.
func TestThePoolChangesNoEntryOfTheLog(t *testing.T) {
	inBothSetups(t, func(t *testing.T, urls URLs, owner string) {
		db, conn, acme := openTwo(t, urls)
		ctx := context.Background()
		for _, sql := range []string{
			"UPDATE audit_log SET detail = 'nothing'",
			"UPDATE audit_log SET chained_at = chained_at - interval '400 days'",
			"DELETE FROM audit_log",
			"DELETE FROM audit_log WHERE class <> 'audit'",
			"TRUNCATE audit_log",
			"UPDATE audit_chain SET last_seq = 0",
			"DELETE FROM audit_chain",
			"INSERT INTO audit_chain (tenant) VALUES ('main')",
			"TRUNCATE audit_chain",
			"UPDATE audit_chain_gone SET chained = now()",
			"DELETE FROM audit_chain_gone",
			"INSERT INTO audit_chain_gone (seq, at, chained, content) VALUES (99, now(), now(), '\\x00')",
			"TRUNCATE audit_chain_gone",
			"SELECT audit_chain_link()",
		} {
			refused(t, ctx, conn, sql)
		}
		// The pool still adds and reads.
		if _, err := conn.Exec(ctx, "INSERT INTO audit_log (actor, action, detail) VALUES ('', 'grant', 'added')"); err != nil {
			t.Errorf("the pool adds no entry: %v", err)
		}
		// A temporary table named audit_chain, with the columns, defaults and key of the real one, stands in nothing for
		// it: the trigger searches pg_temp last.
		if _, err := conn.Exec(ctx, "CREATE TEMP TABLE audit_chain (LIKE public.audit_chain INCLUDING ALL)"); err != nil {
			t.Fatalf("a temporary table of the pool: %v", err)
		}
		if _, err := conn.Exec(ctx, "INSERT INTO audit_log (actor, action, detail) VALUES ('', 'grant', 'beside the shadow')"); err != nil {
			t.Errorf("an entry beside a temporary audit_chain: %v", err)
		}
		var shadowed int
		if err := conn.QueryRow(ctx, "SELECT count(*) FROM pg_temp.audit_chain").Scan(&shadowed); err != nil || shadowed != 0 {
			t.Errorf("the trigger wrote the temporary audit_chain: %d rows, %v", shadowed, err)
		}
		if _, err := conn.Exec(ctx, "DROP TABLE pg_temp.audit_chain"); err != nil {
			t.Fatal(err)
		}
		for c, want := range map[context.Context]int{inMain(): 5, acme: 3} {
			if got := checkChain(t, db, c); len(got.Problems) != 0 || got.Entries != want || got.HeadSeq != int64(want) {
				t.Errorf("the chain after the attempts: %+v, want %d entries", got, want)
			}
		}
	})
}

// TestTheRetentionOfThePoolKeepsToItsTenantAndToTheClockOfTheDatabase: the functions the pool deletes from the log with
// (migration 140) take only what is older than the least retention of the class on the clock of the database, whatever
// the days they are given, and only of the tenant of the connection, also where a superuser owns them and passes
// row-level security; without a tenant, or with the class audit or one there is none of, they refuse; a tenant is
// purged only when it is archived (T-157).
func TestTheRetentionOfThePoolKeepsToItsTenantAndToTheClockOfTheDatabase(t *testing.T) {
	inBothSetups(t, func(t *testing.T, urls URLs, owner string) {
		db, conn, acme := openTwo(t, urls)
		ctx := context.Background()
		main := inMain()
		for _, c := range []context.Context{main, acme} {
			for _, e := range []struct{ action, age string }{{LogOpen, "100 days"}, {LogOpen, "3 days"}, {LogChange, "20 days"}} {
				if _, err := db.pool.Exec(c, "INSERT INTO audit_log (actor, action, detail, at) VALUES ('', $1, $2, now() - $3::interval)", e.action, e.age, e.age); err != nil {
					t.Fatal(err)
				}
			}
			// The three entries of the audit joined the chain 400 days ago.
			ageChain(t, db, c, 3, 400)
		}
		// A young entry of the audit in main, joined just now.
		if err := db.Log(main, bob.ID, LogGrant, "", "young"); err != nil {
			t.Fatal(err)
		}
		super := superConn(t, urls)
		count := func(c context.Context) map[string]int {
			t.Helper()
			id, _ := tenant.From(c)
			rows, err := super.Query(ctx, "SELECT detail FROM audit_log WHERE tenant = $1", id)
			if err != nil {
				t.Fatal(err)
			}
			details, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				t.Fatal(err)
			}
			n := map[string]int{}
			for _, d := range details {
				n[d]++
			}
			return n
		}
		call := func(sql string, args ...any) (int64, error) {
			var n int64
			err := conn.QueryRow(ctx, sql, args...).Scan(&n)
			return n, err
		}
		// Asked for 0 days, reads keep 7 and versions 30: of main the read of 100 days goes alone.
		if n, err := call("SELECT log_expire('access', 0)"); err != nil || n != 1 {
			t.Errorf("the reads of main: %d gone, %v", n, err)
		}
		if n, err := call("SELECT log_expire('versions', 0)"); err != nil || n != 0 {
			t.Errorf("a change of 20 days: %d gone, %v", n, err)
		}
		// Asked for 0 days, the audit keeps 30: the three old entries of main go, the young one stays.
		if n, err := call("SELECT audit_expire(0, false)"); err != nil || n != 3 {
			t.Errorf("the audit of main: %d gone, %v", n, err)
		}
		if got, want := count(main), map[string]int{"3 days": 1, "20 days": 1, "young": 1}; !mapsEqual(got, want) {
			t.Errorf("main after its retention: %v, want %v", got, want)
		}
		if got, want := count(acme), map[string]int{"one": 1, "two": 1, "three": 1, "100 days": 1, "3 days": 1, "20 days": 1}; !mapsEqual(got, want) {
			t.Errorf("acme after the retention of main: %v, want %v", got, want)
		}
		for _, c := range []context.Context{main, acme} {
			if got := checkChain(t, db, c); len(got.Problems) != 0 {
				t.Errorf("the chain after the retention: %q", got.Problems)
			}
		}
		for _, sql := range []string{"SELECT log_expire('audit', 400)", "SELECT log_expire('nothing', 400)"} {
			if _, err := call(sql); !isCode(err, "22023") {
				t.Errorf("%s: %v", sql, err)
			}
		}
		if _, err := conn.Exec(ctx, "SELECT log_purge()"); !isCode(err, "42501") {
			t.Errorf("main purged: %v", err)
		}
		if _, err := conn.Exec(ctx, "SELECT set_config('underdoc.tenant', 'acme', false)"); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx, "SELECT log_purge()"); !isCode(err, "42501") {
			t.Errorf("acme purged while it is not archived: %v", err)
		}
		if _, err := conn.Exec(ctx, "SELECT set_config('underdoc.tenant', '', false)"); err != nil {
			t.Fatal(err)
		}
		for _, sql := range []string{"SELECT audit_expire(400, false)", "SELECT log_expire('access', 400)"} {
			if _, err := call(sql); !isCode(err, "42501") {
				t.Errorf("%s without a tenant: %v", sql, err)
			}
		}
		if got := count(acme); got["one"] != 1 || got["100 days"] != 1 {
			t.Errorf("acme lost entries: %v", got)
		}
	})
}

// TestEveryFunctionWithTheRightsOfItsOwnerIsShut: every function of the schema that runs with the rights of its owner
// has its search_path fixed with pg_temp last; PUBLIC may call none, the role of the pool exactly those of appDefiners,
// and nobody else but the owner any (T-157).
func TestEveryFunctionWithTheRightsOfItsOwnerIsShut(t *testing.T) {
	inBothSetups(t, func(t *testing.T, urls URLs, owner string) {
		db, err := Open(inMain(), urls)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		rows, err := asOwner(t, db).Query(context.Background(), `SELECT p.oid::regprocedure::text, coalesce(array_to_string(p.proconfig, ','), ''),
				coalesce((SELECT array_agg(CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE pg_get_userbyid(a.grantee) END ORDER BY 1)
					FROM aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
					WHERE a.privilege_type = 'EXECUTE' AND a.grantee <> p.proowner), '{}')
			FROM pg_proc p WHERE p.pronamespace = 'public'::regnamespace AND p.prosecdef ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		type definer struct {
			name, config string
			callers      []string
		}
		found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (definer, error) {
			var d definer
			return d, row.Scan(&d.name, &d.config, &d.callers)
		})
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, d := range found {
			names = append(names, d.name)
			if d.config != "search_path=pg_catalog, public, pg_temp" {
				t.Errorf("%s: %q", d.name, d.config)
			}
			want := []string{}
			if slices.Contains(appDefiners, d.name) {
				want = []string{pgtest.App}
			}
			if !slices.Equal(d.callers, want) {
				t.Errorf("%s may be called by %v, want %v", d.name, d.callers, want)
			}
		}
		if want := append([]string{"audit_chain_link()"}, appDefiners...); len(names) != len(want) {
			t.Errorf("functions with the rights of their owner: %v, want %v", names, want)
		}
	})
}

func mapsEqual(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func isCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
