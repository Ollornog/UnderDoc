// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// The two roles of the database (T-157, ADR-46). The pool logs in as a role of its own that owns nothing and is a
// member of no role: for it, what the owner revoked stays revoked, a trigger stays on, a function of the owner (SECURITY
// DEFINER) is the only way to what it guards, and row-level security holds, since nothing in a session (RESET ROLE,
// set_config('role', …), SET ROLE) leads to another role. The owner migrates and hands the role of the pool its rights
// at every start.

// migrateLock keeps two starting instances from migrating or granting at once (pg_advisory_lock; any number, the same
// for every instance).
const migrateLock = 7272822

// session is who a connection logs in as and where it lands.
type session struct {
	role, database, started string
}

// sessionOf names the role, the database and the start of the server of a connection: two addresses that differ in
// any of them do not lead to the same database.
func sessionOf(ctx context.Context, conn *pgx.Conn) (session, error) {
	var s session
	err := conn.QueryRow(ctx, "SELECT session_user, current_database(), pg_postmaster_start_time()::text").Scan(&s.role, &s.database, &s.started)
	return s, err
}

// appRole connects as the role of the pool once and names it, so the owner can hand it its rights before the pool opens.
// A role with rights stops here already, before the owner migrates or grants anything to it.
func appRole(ctx context.Context, config *pgx.ConnConfig) (session, error) {
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return session{}, fmt.Errorf("the address of the application: %w", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	s, err := sessionOf(ctx, conn)
	if err != nil {
		return session{}, err
	}
	return s, checkRules(ctx, conn, s)
}

// prepare migrates the schema as the owner, on a connection of its own, and hands the role of the pool its rights, both
// under the lock of the migrations.
func prepare(ctx context.Context, config *pgx.ConnConfig, app session) error {
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return fmt.Errorf("the address of the migrations: %w", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	owner, err := sessionOf(ctx, conn)
	if err != nil {
		return err
	}
	if owner.role == app.role {
		return fmt.Errorf("%w: the application and the migrations both log in as %s", ErrRights, app.role)
	}
	if owner.database != app.database || owner.started != app.started {
		return fmt.Errorf("the address of the application leads to the database %s, that of the migrations to %s of another server or another one", app.database, owner.database)
	}
	// The lock is the session's: migrate takes it once more and lets go of that once, so it holds over the grants.
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrateLock); err != nil {
		return err
	}
	defer func() { _, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", migrateLock) }()
	if err := migrate(ctx, conn, 0); err != nil {
		return err
	}
	return grantApp(ctx, conn, app.role)
}

// appLimits are the tables the role of the pool gets less of than reading and writing: the record of the migrations
// only to read; the log to read and to add to, never to change or delete; the chain of the class audit only to read
// (T-157, migration 140); the salts of the pseudonyms of the log not at all (T-133, migration 141), log_pseudonym gives
// what they make; the objects a release was decided for only to read and to add to (B-30, migration 168), which the
// triggers of the request and of the decision do (B-42, migration 174). What the retention and the deletion of a tenant must change, the functions of appDefiners do.
var appLimits = []string{
	"REVOKE INSERT, UPDATE, DELETE ON schema_migrations FROM %s",
	"REVOKE UPDATE, DELETE ON audit_log FROM %s",
	"REVOKE INSERT, UPDATE, DELETE ON audit_chain, audit_chain_gone FROM %s",
	"REVOKE ALL ON log_salts FROM %s",
	"REVOKE UPDATE, DELETE ON log_release_objects FROM %s",
	// A favorite is set or removed, never changed (T-219).
	"REVOKE UPDATE ON favorites FROM %s",
}

// appColumns are the tables the role of the pool writes only some columns of (T-199): the columns the database sets
// itself stay out of its reach. The place of an entry in the chain of the audit, its hash and its time of the chain are
// the trigger's: an entry written with a place of its own would pass the chain, which links only an entry without one,
// or take the place of the next entry and stop the log.
var appColumns = []struct {
	table, privilege string
	without          []string
}{
	{"audit_log", "INSERT", []string{"chain_seq", "chain_hash", "chained_at"}},
	// The moment a tenant was archived is the trigger's, on the clock of the database (B-31, migration 169): the purge of
	// its log waits 30 days from it, and a moment set back would delete young entries.
	{"tenants", "INSERT", []string{"archived_at"}},
	{"tenants", "UPDATE", []string{"archived_at"}},
}

// appDefiners are the functions with the rights of their owner that the role of the pool calls: those of the log
// (migrations 140, 141) and the statistics of a large import (180). It alone may, PUBLIC may not. The trigger of the chain,
// audit_chain_link, is one too, and nobody calls it: firing a trigger needs no EXECUTE, and with it the pool could hang
// it on a table of its own.
var appDefiners = []string{"log_expire(text,integer)", "audit_expire(integer,boolean)", "log_purge()", "log_pseudonym(text)",
	"import_statistics()"}

// grantApp hands the role of the pool what the application does with the tables and nothing more, in one transaction
// at every start: everything it had is taken first, so a right given by hand goes, a table a migration added is
// granted, and what appLimits take stays taken.
func grantApp(ctx context.Context, conn *pgx.Conn, app string) error {
	role := pgx.Identifier{app}.Sanitize()
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		var usage bool
		if err := tx.QueryRow(ctx, "SELECT has_schema_privilege($1, 'public', 'USAGE')", app).Scan(&usage); err != nil {
			return err
		}
		statements := []string{
			"REVOKE ALL ON ALL TABLES IN SCHEMA public FROM " + role,
			"REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM " + role,
			"GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO " + role,
			"GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO " + role,
		}
		if !usage {
			statements = append([]string{"GRANT USAGE ON SCHEMA public TO " + role}, statements...)
		}
		for _, limit := range appLimits {
			statements = append(statements, fmt.Sprintf(limit, role))
		}
		// The columns a table keeps for its trigger: the right on the table goes, the right on each other column it has
		// (a generated column takes none) comes back.
		for _, c := range appColumns {
			var columns string
			if err := tx.QueryRow(ctx, `SELECT coalesce(string_agg(quote_ident(attname), ', ' ORDER BY attnum), '') FROM pg_attribute
				WHERE attrelid = $1::regclass AND attnum > 0 AND NOT attisdropped AND attgenerated = '' AND NOT attname = ANY($2)`,
				c.table, c.without).Scan(&columns); err != nil {
				return err
			}
			if columns == "" {
				return fmt.Errorf("the rights of %s: %s has no column to write", app, c.table)
			}
			table := pgx.Identifier{c.table}.Sanitize()
			statements = append(statements, "REVOKE "+c.privilege+" ON "+table+" FROM "+role,
				"GRANT "+c.privilege+" ("+columns+") ON "+table+" TO "+role)
		}
		// EXECUTE again at every start: a restore with the rights of PostgreSQL's default hands it to PUBLIC.
		statements = append(statements, "REVOKE ALL ON FUNCTION audit_chain_link() FROM PUBLIC, "+role)
		for _, f := range appDefiners {
			statements = append(statements, "REVOKE ALL ON FUNCTION "+f+" FROM PUBLIC", "GRANT EXECUTE ON FUNCTION "+f+" TO "+role)
		}
		for _, sql := range statements {
			if _, err := tx.Exec(ctx, sql); err != nil {
				return fmt.Errorf("the rights of %s: %w", app, err)
			}
		}
		return nil
	})
}

// rowQuerier is a connection or the pool.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// checkRules makes sure that the role of the pool has no way around the rules, so a mistake in the setup of the
// database stops the start instead of leaving the trigger, the revoked rights or the tenants to the application. It
// names the first way it finds. Open asks before the migrations, on a connection of the role, and again on the pool.
func checkRules(ctx context.Context, q rowQuerier, app session) error {
	var reason string
	err := q.QueryRow(ctx, `SELECT CASE
		WHEN session_user <> current_user THEN 'works as another role than it logs in as'
		WHEN r.rolsuper THEN 'is a superuser'
		WHEN r.rolbypassrls THEN 'passes row-level security (BYPASSRLS)'
		WHEN r.rolcreaterole THEN 'may create roles (CREATEROLE)'
		WHEN r.rolreplication THEN 'may replicate (REPLICATION)'
		WHEN EXISTS (SELECT 1 FROM pg_auth_members m WHERE m.member = r.oid) THEN 'is a member of ' ||
			(SELECT string_agg(g.rolname, ', ' ORDER BY g.rolname) FROM pg_auth_members m JOIN pg_roles g ON g.oid = m.roleid WHERE m.member = r.oid)
		WHEN EXISTS (SELECT 1 FROM pg_database d WHERE d.datname = current_database() AND d.datdba = r.oid) THEN 'owns the database'
		WHEN EXISTS (SELECT 1 FROM pg_namespace n WHERE n.nspowner = r.oid) THEN 'owns a schema'
		WHEN EXISTS (SELECT 1 FROM pg_class c WHERE c.relowner = r.oid) THEN 'owns tables'
		WHEN EXISTS (SELECT 1 FROM pg_proc p WHERE p.proowner = r.oid) THEN 'owns functions'
		WHEN EXISTS (SELECT 1 FROM pg_type y WHERE y.typowner = r.oid) THEN 'owns types'
		WHEN has_schema_privilege(r.oid, 'public', 'CREATE') THEN 'may create in the schema public'
		ELSE '' END
		FROM pg_roles r WHERE r.rolname = session_user`).Scan(&reason)
	if err != nil {
		return err
	}
	if reason != "" {
		return fmt.Errorf("%w: %s %s", ErrRights, app.role, reason)
	}
	return nil
}
