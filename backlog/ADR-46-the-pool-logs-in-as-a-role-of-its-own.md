---
type: Decision
title: The pool logs in as a role of its own, the owner only migrates
status: erledigt
id: ADR-46
tags: [database, security, tenants, operations]
created: '2026-12-31'
---
# ADR-46 — The pool logs in as a role of its own, the owner only migrates

## Context

Until now UnderDoc connected with one address (`UNDERDOC_DATABASE_URL`, ADR-19, ADR-23). Its role migrated the schema
and then served the pool, in one of two setups: the owner of the tables, held by `FORCE ROW LEVEL SECURITY`, or a
superuser whose pool stepped down to the role `underdoc_app` (`NOLOGIN`) with `SET ROLE`. M12 of T-134 showed that
neither is a border: the owner as pool may switch a trigger off, take `FORCE` away, grant itself back what a migration
revoked or replace a function of the owner; a pool stepped down from a superuser leaves `underdoc_app` with
`RESET ROLE` or `SELECT set_config('role', 'none', false)` and is a superuser again. So the chain of the audit could
only tell, never prevent (ADR-41, known limit), and every rule of the database held only as long as the application sent
no such statement (T-157).

## Options

- **Keep one address and trust the application.** Nothing to change for operators; the database stays no border.
- **One address, and UnderDoc makes the login role itself** (`CREATE ROLE … LOGIN PASSWORD`): the owner would need
  `CREATEROLE`, and UnderDoc would hold and rotate a password of its own making. Operators know their roles better.
- **Two addresses:** the pool logs in as a role of its own the operator makes, the owner only migrates.
- **When only one address is set after the change:** a warning (and go on as before) or a stop at the start.

## Decision

- **Two addresses** (settled with the maintainer, sprint of 2026-12-31). `UNDERDOC_DATABASE_URL` (or `_FILE`) is the
  role of the pool, a `LOGIN` role the operator makes without any other attribute. `UNDERDOC_MIGRATE_DATABASE_URL` (or
  `_FILE`) is the owner of the tables or a superuser: the migrations, the rights of the pool and `ANALYZE` (T-80), each
  on a connection of its own that closes again. The type `db.URLs` carries both; `db.Open` takes it.
- **The owner hands out the rights at every start**, in one transaction after the migrations and under their lock
  (`grantApp`): everything the role had on the tables and sequences of `public` is taken, then reading and writing
  given, then what `appLimits` holds back taken again (`schema_migrations` only to read). A right given by hand goes with
  the next start; a table a migration adds is granted; a migration cannot name the role, so a limit lives in
  `appLimits`, not in a migration (a migration's `REVOKE` would be undone by the next grant).
- **The start stops when the role of the pool has a way around the rules** (`ErrRights`, before the migrations on a
  connection of the role and again on the pool): a superuser, `BYPASSRLS`, `CREATEROLE`, `REPLICATION`, a member of any
  role (the owner, a superuser, `pg_write_all_data`, …), the owner of the database, a schema, a table, a function or a
  type, `CREATE` in the schema `public`, the same role as the migrations, or a session that works as another role than it
  logs in as. The two addresses must lead to the same database of the same server. The error names the first way found
  and how to move: "set UNDERDOC_MIGRATE_DATABASE_URL to the old URL and UNDERDOC_DATABASE_URL to a LOGIN role without
  rights".
- **One address alone stops the start too**, the server and every command, with the same sentence. UnderDoc is new and
  has no installation to carry: a warning would leave exactly the gap of M12 open while it looks set up, and the move is
  one line for the operator. The step down with `SET ROLE underdoc_app` is gone.

## Consequences

- For the pool, a trigger stays on, `FORCE ROW LEVEL SECURITY` and the policies stay, no `SET ROLE`, `SET SESSION
  AUTHORIZATION`, `set_config('role', …)` or `RESET ROLE` leads to another role, and `SET row_security = off` refuses a
  query instead of reading past the rules (`TestThePoolHasNoWayAroundTheRules`, both setups). What the owner revokes stays
  revoked and a function of the owner (`SECURITY DEFINER`) is the only way to what it guards.
- Row-level security keeps tenants apart by the setting `underdoc.tenant`, which the pool sets itself for each request:
  it holds against a query that forgets the tenant, not against statements the application chooses to send. The border
  of this decision is between the pool and the owner, not between the tenants. So `tenants`, `tenant_hosts` and
  `schema_migrations` have no row-level security: the hoster administers the tenants and their hosts through the pool
  (create, rename, lock, archive, give and take a host), which writes both tables, but `archived_at` (B-31) and never
  `schema_migrations`. A host the pool turns to another tenant opens no way it lacks: it may set `underdoc.tenant` itself.
  A tenant with accounts or a log is not deleted by the pool, the foreign keys hold it, only by `log_purge`.
- A migration that changes rows of the tenants (a backfill) goes through them and sets `underdoc.tenant` for each, as
  021 does: an owner that is no superuser is held by row-level security too and would find no row (B-40, migration 173).
  Its test migrates as such an owner as well (`pgtest.OwnerMigrates`).
- Operators change their setup: make the login role, move the old address to `UNDERDOC_MIGRATE_DATABASE_URL`
  ([docs/secrets.md](../docs/secrets.md#two-roles-of-the-database)). A setup of a superuser had a role `underdoc_app`
  without login already: it gets `ALTER ROLE underdoc_app LOGIN PASSWORD '…'` instead of `CREATE ROLE`. The stack of
  `deploy/gate` makes the role when its database is new; an existing volume needs the statement once by hand. A dump
  with its rights restores only where the role of the pool exists; UnderDoc grants anew at its start either way.
- The test server (`internal/db/pgtest`) makes `underdoc_app` once for the run and hands every test both addresses; a
  test that breaks the rules on purpose connects as the owner (`asOwner`), and no test may change `pgtest.App`, which
  all databases of the run share.

## Second step: the log out of reach of the pool (migration 140)

- `grantApp` takes UPDATE and DELETE on `audit_log` and INSERT, UPDATE and DELETE on `audit_chain` and
  `audit_chain_gone` (`appLimits`): the pool reads the log and adds entries, nothing more. What has to change them runs
  in functions with the rights of their owner (`SECURITY DEFINER`): the trigger of the chain, `log_expire(class, days)`,
  `audit_expire(days, expiries)` and `log_purge()` for `PurgeTenant`.
- Each reads the tenant from the connection, refuses to run without one and names it in every statement: an owner that
  is a superuser passes row-level security, so the filter is what keeps the tenants apart there. Each counts on the
  clock of the database and keeps what is younger than the least retention of its class (30 days for the audit, 7 for
  reads), whatever days it is given; none takes a time or a condition from the caller. `log_purge` refuses a tenant
  that is not archived, or main or the hoster, and deletes the row of the tenant last, so the foreign keys of the log
  hold the row of a living tenant. Since B-31 (migration 169) it also refuses a tenant archived less than 30 days ago,
  the least retention of the class audit: the moment of archiving is set by a trigger on the clock of the database,
  and the pool writes neither `archived_at` nor a tenant with it (column rights, `appColumns`).
- Each has `SET search_path = pg_catalog, public, pg_temp`. Left out, pg_temp is searched first for tables, and
  PostgreSQL lets every role make temporary tables: a temporary `audit_chain` of the pool would stand in for the real
  one inside the function (`TestThePoolChangesNoEntryOfTheLog`).
- EXECUTE on the three a caller calls goes to the role of the pool alone, PUBLIC loses it, in the migration and again at
  every start (a restore with the defaults hands it back to PUBLIC). The trigger of the chain gets EXECUTE for nobody:
  firing a trigger needs none, and with it the pool could hang it on a table of its own. A test checks every function
  of the schema with the rights of its owner for both (`TestEveryFunctionWithTheRightsOfItsOwnerIsShut`).
- `ExpireLog` takes no moment any more: the clock of the database decides. Tests age the log with a role that may write
  the tables (`asWriter`), which also stands for the attacker of the chain tests: one with the rights of the owner.
- The pool inserts an entry with the columns of its content alone (`appColumns`, T-199): the place in the chain, its
  hash and its time of the chain are the trigger's. An entry with a place of its own would pass the trigger, which links
  only an entry without one, or take the place of the next entry and stop the log.
- This closes the known limit M12 of ADR-41 for the role of the pool, not for whoever holds the rights of the owner,
  which the process of UnderDoc holds too.
