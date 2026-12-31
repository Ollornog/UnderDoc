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
  of this decision is between the pool and the owner, not between the tenants.
- Operators change their setup: make the login role, move the old address to `UNDERDOC_MIGRATE_DATABASE_URL`
  ([docs/secrets.md](../docs/secrets.md#two-roles-of-the-database)). A setup of a superuser had a role `underdoc_app`
  without login already: it gets `ALTER ROLE underdoc_app LOGIN PASSWORD '…'` instead of `CREATE ROLE`. The stack of
  `deploy/gate` makes the role when its database is new; an existing volume needs the statement once by hand. A dump
  with its rights restores only where the role of the pool exists; UnderDoc grants anew at its start either way.
- The test server (`internal/db/pgtest`) makes `underdoc_app` once for the run and hands every test both addresses; a
  test that breaks the rules on purpose connects as the owner (`asOwner`), and no test may change `pgtest.App`, which
  all databases of the run share.
