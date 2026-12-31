# Tenants

<p><b>English</b> · <a href="../i18n/docs/tenants.de.md">Deutsch</a></p>

UnderDoc runs for one person, for a small company, or for a hoster that offers it to many customers in one instance
([ADR-23](../backlog/ADR-23-tenants-and-sign-in.md)). Every table carries its tenant, and PostgreSQL keeps the tenants apart by row-level security.

## Two modes

| `UNDERDOC_TENANTS` | What it means |
|---|---|
| `one` (default) | One tenant, called Main. Nothing about tenants shows, every host name leads to it. |
| `many` | Each tenant is found by the host name of the request, and the gate names it (below). Needs the database and the gate's signed mode (the default) or header mode, not token mode. |

## The tenant comes from the gate

Everyone signs in through the gate ([ADR-32](../backlog/ADR-32-sign-in-only-through-the-gate.md)), and the gate has
tenants of its own (TinySesam's ADR-20): one database of accounts per tenant, chosen by the host name, so a person of one
tenant is no person of another, and the same lasting ID (`Remote-Id`) names two different people in two tenants. Its
proxy passes the tenant of the request on as `Remote-Tenant` (T-45).

- UnderDoc finds the tenant by the host name, as below, and the gate's Go client lets the request in only where
  `Remote-Tenant` names exactly that tenant for exactly that host (compared exactly, one value). A request without it,
  with another tenant, or with a tenant for another host is refused (403), through every door: the web, its API, search,
  the export, MCP. A tenant the gate names for a host UnderDoc does not know is no tenant: nothing answers (404), and none
  is made.
- A person is bound by the lasting ID within the tenant only (ADR-35): the accounts, their groups and what they read are
  the tenant's, so the same ID in another tenant is another account, with nothing of the first.
- The tenants of UnderDoc and of the gate are the same ones by ID: `acme` here is `acme` in the gate, and the tenant
  `hoster` here is the gate's tenant for its hoster host (`tenants.hoster_host`). Make a tenant in both; one the gate
  does not know lets nobody in, and one UnderDoc does not know answers nothing.
- The proxy passes the original `Host` on and strips `Remote-Tenant` on every path (the templates of the gate and
  [`deploy/gate/Caddyfile`](../deploy/gate/Caddyfile) do).
- What the gate does in one of its tenants alone stays out of many tenants for now, and the start refuses it: the
  account API and the approvals (one key acts in one tenant of the gate), service accounts allowed by their lasting IDs
  (`UNDERDOC_SERVICE_ACCOUNTS`: an ID names an account of one tenant only), and the gate token (the client checks it per
  host against an issuer and an audience of each).
- Share links carry no tenant of the gate: they are open and belong to the tenant of their host.
- Samba does not pass the gate: each tenant has a companion of its own (`UNDERDOC_SAMBA=tenant=socket`,
  [samba.md](samba.md)), which reaches the directory of that tenant alone, and its app passwords are made on the web of
  that tenant, through the gate as above.

### With the built-in gate

The built-in gate ([sign-in.md](sign-in.md#the-built-in-gate)) carries many tenants as it is, with three additions:

- **The gate's tenants**: the table `[tenants]` of TinySesam's template for tenants (its
  `deploy/quickstart/tenants.toml`) at the end of `deploy/gate/tinysesam.toml`, and each tenant made through its hoster
  API with a sign-in host of its own first and UnderDoc's host of that tenant after it, for example
  `["acme.auth.example.com", "acme.wiki.example.com"]` (TinySesam's OPERATIONS.md, "Managing tenants").
- **Caddy's sites**: `TS_AUTH_HOST` and `TS_APP_HOST` of the `caddy` service name more than one site, Caddy reads them as
  site addresses, for example `TS_AUTH_HOST="auth.example.com, https://hoster.example.com, https://*.auth.example.com"`
  and `TS_APP_HOST="wiki.example.com, https://*.wiki.example.com"`. Set them in the environment of the `caddy` service,
  not in `.env`: there the gate takes `TS_APP_HOST` as one host. A wildcard needs `TS_TLS=dns` or `internal`; list the
  hosts one by one otherwise. In a file next to `compose.yml`, started with `-f compose.yml -f tenants.yml`:

  ```yaml
  services:
    caddy:
      environment:
        # each a list of site addresses for the Caddyfile: the gate's own host first, then the hoster and the tenants
        TS_AUTH_HOST: "auth.example.com, https://hoster.example.com, https://*.auth.example.com"
        TS_APP_HOST: "wiki.example.com, https://*.wiki.example.com"
    underdoc:
      environment:
        UNDERDOC_TENANTS: many
        UNDERDOC_TENANT_DOMAIN: wiki.example.com
        # signed mode (sign-in.md#signed-mode): each tenant's identity token comes from its sign-in host, the audience
        # is each host
        UNDERDOC_GATE_TENANT_ISSUER: "https://{tenant}.auth.example.com"
        UNDERDOC_GATE_HOSTER_ISSUER: https://hoster.example.com
        UNDERDOC_GATE_AUDIENCE: ""
  ```
- **UnderDoc**: `UNDERDOC_TENANTS=many`, `UNDERDOC_TENANT_DOMAIN=wiki.example.com`, in signed mode
  `UNDERDOC_GATE_TENANT_ISSUER` with `{tenant}` where the sign-in host of the tenant has its ID (main's issuer stays
  `UNDERDOC_GATE_ISSUER`), and each tenant made here too (`underdoc tenant add acme "Acme"`). The gate's account API, its approvals and its service key stay off, as above.
  In signed mode UnderDoc checks each host with its own issuer, audience and `ts_tenant`, but all hosts share one cache
  of the gate's key set (`UNDERDOC_GATE_JWKS_URL`, the same for every tenant, T-159): many tenants fetch it about once
  per freshness window, not once per tenant. A host that meets a kid it does not know with the newest set in hand asks
  the gate itself, so a key the gate rotates in counts at the next fetch the client allows, about ten seconds later at
  most; a failed fetch is never answered with the old set. A host's freshness ends with the cache's, but never in less
  than the client's 60 seconds: a key the gate drops can count up to a minute longer than with one tenant.

`scripts/check-gate.sh` measures exactly this, after the stack of one tenant, from fresh volumes (T-116): two tenants of
the gate, acme and globex, each with one person, both with the same lasting ID. Each works in the own workspace through
every door (the start with its places, a page, the search, the people, the export, `/o/`, MCP) and finds nothing of
the other. The session, the automation key and the password of one never reach UnderDoc on the hosts of the other: the
gate sends them to that tenant's sign-in. Two hosts more are mistakes on purpose: `crossed.wiki.example.com` is a host
of acme in the gate and the tenant crossed in UnderDoc, and there UnderDoc refuses acme's person at every door (403),
also with a `Remote-Tenant` the browser sends; `stray.wiki.example.com` is a host of acme in the gate that UnderDoc
does not know (404 of UnderDoc), and `nobody.wiki.example.com` one that neither knows (404 of the gate).

The proxy strips a `Remote-Tenant` the browser sends and sets the gate's in its place; the check shows that the
browser's never decides (a proxy that forgets both lets acme's person into crossed, and the check turns red). The strip
alone it does not see through UnderDoc, since the gate's value replaces the browser's on every gated path and the open
paths read no person.

### Host names

With many tenants, `acme.<UNDERDOC_TENANT_DOMAIN>` leads to the tenant `acme`, and a tenant may have domains of its own
next to that. TLS for all of them is the job of the proxy in front, which passes the `Host` header on unchanged. Paths
are never used to tell tenants apart, because tenants on one host would share cookies and the content security policy.

- An unknown host name, the bare domain and an archived tenant answer "Nothing here" (404).
- A locked tenant answers "Locked" (403) and keeps everything.
- The tenant `hoster` is reserved for the hoster administrators and is never a workspace.
- The tenant ID `main` is reserved as well: it is the instance's own tenant, so `main.<UNDERDOC_TENANT_DOMAIN>` leads to
  Main, with the folder source. Neither ID can be given to a new tenant (`underdoc tenant add main …` and the hoster
  page refuse it). In the gate, `main` is the tenant of the host of its `base_url` and `hoster` the one of its
  `hoster_host`; a tenant of the gate never takes either ID either.
- The folder source (`UNDERDOC_DIR`) belongs to the instance, so only Main shows it.

```bash
underdoc tenant add acme "Acme Ltd"                       # a new, empty tenant at acme.<domain>
underdoc export --tenant acme ./acme-backup                # everything of one tenant
underdoc import --tenant acme --owner anna ./dir "Team"    # into one tenant; without --tenant, Main
```

## The hoster administration

With many tenants, `UNDERDOC_HOSTER_HOST` names a host of its own for the hoster. Its administrators come through the gate
as accounts of the reserved tenant `hoster` with the role of the app on that host: the gate's hoster administrators,
whom the gate names for its hoster host with `Remote-Tenant: hoster`. On that host `/hoster` lists the
tenants with what they use, and nothing of a workspace answers there.

- **Make a tenant**: its ID (the subdomain) and its name. Its administrators are those the gate gives the role of the app
  on its host; there is no invitation.
- **Rename** gives it another name; its ID, and with it its subdomain, stays.
- **Lock** lets nobody of the tenant in; nothing is lost. **Archive** is the delete of the hoster: the tenant is gone
  from every host, its data stays, and **Restore** brings it back whole.
- **Delete for good**, only for a tenant archived 30 days ago or longer (the least retention of the class audit, on the
  clock of the database, B-31) and only with its ID typed: every row of it in every table, its
  addresses, its files in the content store and its search index go, in one transaction that works as that tenant, so
  row-level security keeps every other one out of reach. Every table refers to `tenants`, so a row left behind would stop
  the delete instead of staying. Its ID is free again afterwards. Main and the hoster tenant cannot be deleted.
- **Limits**: users at most and storage at most (the bytes of the current blocks of its pages, plus its files with all
  their versions, attachments and running uploads, the web tools with the versions they keep, and what agents propose
  in reviewed places; versions of blocks are not counted). Past the limit, no new account comes in, through the gate or marked on the command line, while the accounts there keep
  signing in; and no block, copy, import, template or upload grows the storage, while shrinking always works. The quotas of the files
(docs/files.md) hold next to it. The storage is a counter per tenant that triggers keep (`tenant_storage`, migration
021, web tools 110, proposals 088), whichever way a block, a file version, an attachment, an upload, a version of a tool or a
proposal comes or goes; a check reads one row, and a write
holds the row of its tenant until it commits, so two writes that would each just fit cannot both pass the limit.
- The list and the page of a tenant show used / limit with a bar, ⚠ from nine tenths on and ✗ when full.
- **Modules** it may use, of those the instance allows ([docs/modules.md](modules.md)).
- **Domains of its own**, next to the subdomain.
- The hoster sees names, states and counts, never content. Its accounts belong to the tenant `hoster`, which row-level
  security keeps from every other.

## How the separation works

- Every table but `tenants`, `tenant_hosts` and `schema_migrations` has a column `tenant`. Its default is the setting
  `underdoc.tenant`, so an insert cannot name another tenant, and a policy for reading and writing allows only rows of
  that setting: `tenant = current_setting('underdoc.tenant', true)`. Row-level security is on and forced, so it also
  holds for the owner of the tables.
- Each connection the application takes from its pool is set to the tenant of the request it serves, and to no tenant
  outside a request. A query without a tenant sees nothing and writes nothing.
- Keys and references carry the tenant: an object ID is unique within its tenant, an import never collides with another
  tenant, and no row can point at a row of another tenant.
- Jobs such as emptying the trash run once per tenant, each as that tenant.

**The database roles** (T-157, [ADR-46](../backlog/ADR-46-the-pool-logs-in-as-a-role-of-its-own.md)). The pool logs
in as a role of its own (`UNDERDOC_DATABASE_URL`) that owns nothing and is a member of no role; the owner of the tables
or a superuser (`UNDERDOC_MIGRATE_DATABASE_URL`) migrates the schema and hands that role reading and writing at every
start. UnderDoc refuses to start when the role of the pool is a superuser, has `BYPASSRLS`, owns anything of the schema
or is a member of a role, so row-level security holds for it and nothing in a session (`RESET ROLE`, `SET ROLE`,
`set_config('role', …)`, `SET row_security = off`) lifts it. The setup is in
[secrets.md](secrets.md#two-roles-of-the-database). The pool sets `underdoc.tenant` itself for each request: the rules
hold against a query that forgets its tenant, and all queries take their values as parameters.

**Migrations that change rows** run as the owner of the tables, under `FORCE ROW LEVEL SECURITY`. Such a migration turns
`FORCE` off for its table and on again within its own transaction.

## The guard

`TestEveryTableKeepsTenantsApart` in `internal/db` reads the schema and fails for every table, also one added later,
that lacks any of:

- a column `tenant` that may not be empty and fills itself from the setting,
- row-level security, turned on and forced,
- permissive policies that all keep to the tenant for every command, for reading and writing,
- a primary key that starts with the tenant,
- the tenant on both sides of every reference to another table of tenants.

`TestNoTableShowsAnotherTenant` fills a tenant and reads every table as another tenant and as none. The separation test
through every door of the web, `TestTenantsSeeNothingOfEachOther` in `internal/web`, works in two tenants as the same
person and checks the tree, pages, search, embeddings, links, comments, uses, versions, the trash, the export and every
change: nothing of one tenant reaches the other.

The tables of the time tracking (`time_…`, EightPerDay's migrations, [docs/time-tracking.md](time-tracking.md)) are held
to the same rules: the guard fails if it finds fewer than six of them, and its access log lets a tenant deleted for good
take its rows along (`underdoc.tenant_erase`).

A new table copies the pattern of `internal/db/migrations/013_tenants.sql`: the column, the default, the two `ALTER
TABLE … ROW LEVEL SECURITY` and the policy `tenant_only`.

Sequences are shared: a comment number or a version number tells nothing but that some tenant made something.
