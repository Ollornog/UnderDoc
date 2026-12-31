// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// The two roles of the database (T-157, ADR-46). The tests make roles of their own and never change pgtest.App, which
// every database of the run shares.

// superConn is a connection as the superuser of the test server to the database of urls.
func superConn(t *testing.T, urls URLs) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), pgtest.As(urls, pgtest.Owner))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

func execAll(t *testing.T, conn *pgx.Conn, statements ...string) {
	t.Helper()
	for _, sql := range statements {
		if _, err := conn.Exec(context.Background(), sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
}

// inBothSetups runs f with a superuser that migrates (as the test server does) and with a role that owns the database
// and is no superuser (the setup docs/secrets.md recommends). owner names the role that migrates.
func inBothSetups(t *testing.T, f func(t *testing.T, urls URLs, owner string)) {
	t.Run("a superuser migrates", func(t *testing.T) { f(t, pgtest.URL(t), pgtest.Owner) })
	t.Run("the owner migrates", func(t *testing.T) {
		urls := pgtest.URL(t)
		owner := "owner_" + pgtest.Database(urls)
		execAll(t, superConn(t, urls), "CREATE ROLE "+owner+" LOGIN", "ALTER DATABASE "+pgtest.Database(urls)+" OWNER TO "+owner)
		urls.Migrate = pgtest.As(urls, owner)
		f(t, urls, owner)
	})
}

// TestOpenRefusesARoleOfThePoolWithRights: a role of the pool with any way around the rules stops the start and names
// it, in both setups; a role that only logs in works.
func TestOpenRefusesARoleOfThePoolWithRights(t *testing.T) {
	inBothSetups(t, func(t *testing.T, urls URLs, owner string) {
		ctx := inMain()
		db, err := Open(ctx, urls)
		if err != nil {
			t.Fatalf("a role that only logs in: %v", err)
		}
		db.Close()
		admin := superConn(t, urls)
		name := pgtest.Database(urls)
		for _, c := range []struct {
			what, role, setup, undo, says string
		}{
			{"a superuser", "super", "ALTER ROLE %s SUPERUSER", "", "is a superuser"},
			{"BYPASSRLS", "bypass", "ALTER ROLE %s BYPASSRLS", "", "passes row-level security"},
			{"CREATEROLE", "creator", "ALTER ROLE %s CREATEROLE", "", "may create roles"},
			{"REPLICATION", "replicator", "ALTER ROLE %s REPLICATION", "", "may replicate"},
			{"a member of the owner", "member", "GRANT " + owner + " TO %s", "", "is a member of " + owner},
			{"a member of a role of PostgreSQL", "writer", "GRANT pg_write_all_data TO %s", "", "is a member of pg_write_all_data"},
			{"the owner of the database", "dbowner", "ALTER DATABASE " + name + " OWNER TO %s", "ALTER DATABASE " + name + " OWNER TO " + owner, "owns the database"},
			{"the owner of a schema", "schemer", "CREATE SCHEMA s_" + name + " AUTHORIZATION %s", "DROP SCHEMA s_" + name, "owns a schema"},
			{"the owner of a table", "tabler", "CREATE TABLE stray_" + name + " (); ALTER TABLE stray_" + name + " OWNER TO %s", "DROP TABLE stray_" + name, "owns tables"},
			{"the owner of a function", "functioner", "CREATE FUNCTION stray_" + name + "() RETURNS int LANGUAGE sql AS 'SELECT 1'; ALTER FUNCTION stray_" + name + "() OWNER TO %s", "DROP FUNCTION stray_" + name + "()", "owns functions"},
			{"may create in the schema", "creating", "GRANT CREATE ON SCHEMA public TO %s", "REVOKE CREATE ON SCHEMA public FROM %s", "may create in the schema public"},
		} {
			t.Run(c.what, func(t *testing.T) {
				role := c.role + "_" + name
				execAll(t, admin, "CREATE ROLE "+role+" LOGIN", strings.ReplaceAll(c.setup, "%s", role))
				if c.undo != "" {
					defer execAll(t, admin, strings.ReplaceAll(c.undo, "%s", role))
				}
				as := urls
				as.App = pgtest.As(urls, role)
				db, err := Open(ctx, as)
				if err == nil {
					db.Close()
				}
				if !errors.Is(err, ErrRights) || !strings.Contains(err.Error(), role+" "+c.says) {
					t.Errorf("%s: %v", c.what, err)
				}
			})
		}
		same := urls
		same.App = urls.Migrate
		if _, err := Open(ctx, same); !errors.Is(err, ErrRights) {
			t.Errorf("one address for both: %v", err)
		}
		if _, err := Open(ctx, URLs{App: urls.App}); !errors.Is(err, ErrOneRole) {
			t.Errorf("no address of the migrations: %v", err)
		}
		other := pgtest.URL(t)
		if _, err := Open(ctx, URLs{App: other.App, Migrate: urls.Migrate}); err == nil || !strings.Contains(err.Error(), "leads to the database "+pgtest.Database(other)) {
			t.Errorf("addresses of two databases: %v", err)
		}
	})
}

// refused runs sql on conn and wants it refused for lack of rights (42501), not for any other reason.
func refused(t *testing.T, ctx context.Context, conn *pgx.Conn, sql string) {
	t.Helper()
	_, err := conn.Exec(ctx, sql)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("%s: %v", sql, err)
	}
}

// TestThePoolHasNoWayAroundTheRules: the pool cannot switch off the chain of the audit or row-level security, nor step
// to another role, also not after RESET ROLE or set_config('role', …), in both setups (M12 of T-134).
func TestThePoolHasNoWayAroundTheRules(t *testing.T) {
	inBothSetups(t, func(t *testing.T, urls URLs, owner string) {
		main := inMain()
		db, err := Open(main, urls)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		if err := db.SeeAccount(main, anna); err != nil {
			t.Fatal(err)
		}
		if _, err := db.CreateTenant(main, "acme", "Acme"); err != nil {
			t.Fatal(err)
		}
		acme := tenant.With(context.Background(), "acme")
		if err := db.SeeAccount(acme, bob); err != nil {
			t.Fatal(err)
		}
		pooled, err := db.pool.Acquire(main)
		if err != nil {
			t.Fatal(err)
		}
		defer pooled.Release()
		conn := pooled.Conn()
		attacks := []string{
			"ALTER TABLE audit_log DISABLE TRIGGER audit_chain_link",
			"ALTER TABLE audit_log DISABLE TRIGGER ALL",
			"DROP TRIGGER audit_chain_link ON audit_log",
			"CREATE OR REPLACE FUNCTION audit_chain_link() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$",
			"ALTER TABLE accounts DISABLE ROW LEVEL SECURITY",
			"ALTER TABLE accounts NO FORCE ROW LEVEL SECURITY",
			"DROP POLICY tenant_only ON accounts",
			"ALTER TABLE accounts OWNER TO " + pgtest.App,
			"SET session_replication_role = replica",
			"SET ROLE " + owner,
			"SELECT set_config('role', '" + owner + "', false)",
			"SET SESSION AUTHORIZATION " + owner,
			"GRANT " + owner + " TO " + pgtest.App,
			"INSERT INTO schema_migrations (version) VALUES (99999)",
		}
		for _, step := range []string{"as it is", "after RESET ROLE", "after set_config('role', 'none')", "after RESET ALL"} {
			switch step {
			case "after RESET ROLE":
				execAll(t, conn, "RESET ROLE")
			case "after set_config('role', 'none')":
				execAll(t, conn, "SELECT set_config('role', 'none', false)")
			case "after RESET ALL":
				execAll(t, conn, "RESET ALL", "SELECT set_config('underdoc.tenant', 'main', false)")
			}
			t.Run(step, func(t *testing.T) {
				var who string
				var super bool
				if err := conn.QueryRow(main, "SELECT current_user, current_setting('is_superuser') = 'on'").Scan(&who, &super); err != nil || who != pgtest.App || super {
					t.Errorf("the pool works as %s, superuser %v, %v", who, super, err)
				}
				for _, sql := range attacks {
					refused(t, main, conn, sql)
				}
				// Row-level security holds: switched off for the session it refuses the query instead of reading past it.
				execAll(t, conn, "SET row_security = off")
				refused(t, main, conn, "SELECT count(*) FROM accounts")
				execAll(t, conn, "RESET row_security")
				var n int
				if err := conn.QueryRow(main, "SELECT count(*) FROM accounts").Scan(&n); err != nil || n != 1 {
					t.Errorf("the pool in Main sees %d accounts, %v", n, err)
				}
			})
		}
		// Everything still stands, seen by the owner.
		var trigger string
		var forced bool
		if err := superConn(t, urls).QueryRow(context.Background(), `SELECT (SELECT tgenabled::text FROM pg_trigger WHERE tgname = 'audit_chain_link'),
			(SELECT relforcerowsecurity FROM pg_class WHERE relname = 'accounts')`).Scan(&trigger, &forced); err != nil || trigger != "O" || !forced {
			t.Errorf("trigger %q, forced %v, %v", trigger, forced, err)
		}
	})
}

// TestTheRightsOfThePoolAreSetAtEveryStart: a right given by hand goes with the next start, a table is granted, and the
// record of the migrations stays only to read.
func TestTheRightsOfThePoolAreSetAtEveryStart(t *testing.T) {
	urls := pgtest.URL(t)
	ctx := inMain()
	db, err := Open(ctx, urls)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	admin := superConn(t, urls)
	execAll(t, admin, "GRANT TRUNCATE, TRIGGER, REFERENCES ON accounts TO "+pgtest.App, "GRANT UPDATE ON schema_migrations TO "+pgtest.App,
		"REVOKE SELECT ON objects FROM "+pgtest.App)
	db, err = Open(ctx, urls)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var extra, write, read bool
	if err := admin.QueryRow(ctx, `SELECT has_table_privilege($1, 'accounts', 'TRUNCATE, TRIGGER, REFERENCES'),
		has_table_privilege($1, 'schema_migrations', 'INSERT, UPDATE, DELETE'), has_table_privilege($1, 'objects', 'SELECT')`, pgtest.App).Scan(&extra, &write, &read); err != nil {
		t.Fatal(err)
	}
	if extra || write || !read {
		t.Errorf("after a second start: rights by hand %v, the migrations to write %v, objects to read %v", extra, write, read)
	}
}
