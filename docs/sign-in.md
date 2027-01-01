# Sign-in

<p><b>English</b> · <a href="../i18n/docs/sign-in.de.md">Deutsch</a></p>

UnderDoc signs in only through the gate in front of it, TinySesam
([ADR-32](../backlog/ADR-32-sign-in-only-through-the-gate.md)). The gate keeps the ways in (passkeys, passwords with
TOTP, OIDC, LDAP, app passwords, API keys, OAuth for programs), the sessions, sign-out, the account lifecycle and
approvals; UnderDoc keeps none of them and has no sign-in page of its own. Where the gate's account API is configured,
group admins invite colleagues, give new sign-in links and lock accounts from UnderDoc ([accounts.md](accounts.md)). What a person set up, they change on the
gate's account page. The profile signs out at the gate (`/.tinysesam/logout`).

Before ADR-32, each tenant chose its way in ([ADR-23](../backlog/ADR-23-tenants-and-sign-in.md)): local accounts with a
passkey or a password, OIDC, or the gate. Migration 032 removed those tables; how accounts from then come in is under
[Accounts made before](#accounts-made-before).

## The built-in gate

UnderDoc brings its own gate along (T-39): [`deploy/gate/compose.yml`](../deploy/gate/compose.yml) runs TinySesam's
server and its Caddy in front of UnderDoc, with PostgreSQL, like Seafile, Immich or Paperless bring their sign-in. An
installation works on its own, with local accounts, an OpenID Connect provider (PocketID, Keycloak, Entra, …), or both
on one sign-in page, and the sign-in stays in one hardened place: the gate, not UnderDoc.

| Service | What |
|---|---|
| `tinysesam` | The gate: TinySesam's published image `ghcr.io/ollornog/tinysesam`, pinned by tag and digest, configured by [`deploy/gate/tinysesam.toml`](../deploy/gate/tinysesam.toml) (`TINYSESAM_CONFIG`). About 70 MiB, idle CPU close to zero |
| `caddy` | Its proxy, the published `ghcr.io/ollornog/tinysesam-caddy-gate`, with [`deploy/gate/Caddyfile`](../deploy/gate/Caddyfile): asks the gate on every request and passes the Remote headers on; share links (`/s/…`) and the assets stay open |
| `underdoc` | UnderDoc, built from the checkout (or a published image), reachable through Caddy alone and with no port of its own; it believes the headers only with the identity token the gate signed for them ([signed mode](#signed-mode)) and from Caddy's fixed address alone (`UNDERDOC_GATE_PROXIES`), and reaches PostgreSQL in a network of their own that reaches nothing outside |
| `postgres` | PostgreSQL 19 |

```bash
cp deploy/gate/example.env deploy/gate/.env && chmod 600 deploy/gate/.env   # host names, TLS, Caddy's addresses; the secrets below
# replace auth.example.com and wiki.example.com in deploy/gate/tinysesam.toml as well
docker compose -f deploy/gate/compose.yml up -d --build
```

**Caddy's addresses.** Caddy has a fixed address in each of its two networks (`UNDERDOC_GATE_CADDY_IP`,
`UNDERDOC_EDGE_CADDY_IP`, required), and the gate and UnderDoc believe that one address alone (`/32`), never the
network: the gateway of a Docker network is the host, so a network would believe every process on this machine, and
UnderDoc would take an administrator's headers from it. `example.env` says which address to take; the other containers
get theirs from the lower half of each network.

**Secrets** are files, each folder below `deploy/gate/secrets/` mounted into its container alone (T-130): the gate's
client secret of a provider (`secrets/gate/`), the passwords of PostgreSQL (`secrets/postgres/password` of the owner,
read as `POSTGRES_PASSWORD_FILE`, and `secrets/postgres/app-password` of the role of the pool, made on a new database by
[postgres-init/app-role.sql](../deploy/gate/postgres-init/app-role.sql)), and UnderDoc's two addresses of the database
with those passwords ([secrets.md](secrets.md#two-roles-of-the-database)): the pool's (`secrets/underdoc/database-url`,
`UNDERDOC_DATABASE_URL_FILE`) and the owner's for the migrations (`secrets/underdoc/migrate-database-url`,
`UNDERDOC_MIGRATE_DATABASE_URL_FILE`), its optional key that seals secrets
(`secrets/underdoc/secret-key`, `UNDERDOC_SECRET_KEY_FILE`), its key of the account API and the CA. Each file holds the
value and nothing else, mode 0600 and readable by the user of its container (PostgreSQL UID 70, UnderDoc UID 65532, the
gate UID 1000). One is still a variable in `.env` (mode 0600), as Caddy reads it only so: `TS_DNS_API_TOKEN`.

```bash
cd deploy/gate && mkdir -p secrets/postgres secrets/underdoc && pw="$(openssl rand -hex 24)" && app="$(openssl rand -hex 24)"
printf '%s\n' "$pw" > secrets/postgres/password
printf '%s\n' "$app" > secrets/postgres/app-password
printf 'postgres://underdoc:%s@postgres:5432/underdoc?sslmode=disable\n' "$pw" > secrets/underdoc/migrate-database-url
printf 'postgres://underdoc_app:%s@postgres:5432/underdoc?sslmode=disable\n' "$app" > secrets/underdoc/database-url
openssl rand -base64 32 > secrets/underdoc/secret-key      # then UNDERDOC_SECRET_KEY_FILE=/run/underdoc/secret-key in .env
```

**The first administrator.** The gate writes a one-time token for its panel next to its database. Its image has no shell:

```bash
docker compose -f deploy/gate/compose.yml exec tinysesam python -c "print(open('/data/gateway.db.claim').read())"
```

Open `https://<auth host>/auth/claim-admin` with it. The gate's administrator is no administrator of UnderDoc: in the
panel, give your account the role `underdoc-admin`, and others `underdoc-delegate` or `underdoc-spaces`
([below](#the-gate)). The roles are listed in `available_roles` of the file.

**Local accounts** are the default of the file: password with TOTP, the account page, invitations by sign-in link,
no registration. An administrator of the gate creates accounts in its panel; UnderDoc's group admins invite through
the account API once it is on (below).

**With an identity provider.** Remove the `#` in front of every `oidc_` line of the file, set the issuer and the client
id of the provider (its redirect address is `https://<auth host>/auth/oidc/callback`), and put the client secret into
`deploy/gate/secrets/gate/oidc-client-secret` (nothing else in it, mode 0600, readable by the gate's UID 1000): the gate
reads it as a file (`oidc_client_secret_file`), never from a variable. Its people sign in on the same page as the local accounts; `oidc_group_role_map`
turns a group of the provider into a role of the app at every sign-in, and takes it away when the group goes. Never map
a group to `underdoc-user`: that role belongs to UnderDoc's invitations, and the gate refuses a role with two sources.
**The provider only**: also set `password_enabled = false` and `totp_enabled = false`.

**The account API and approvals** (group admins invite and lock, deleting for good waits for a confirmation,
[accounts.md](accounts.md)): in the gate's panel, create the service account `svc-underdoc` and give it an automation
key; put the key into `deploy/gate/secrets/underdoc/gate-service.key` (nothing else in it, mode 0600, readable by UID 65532), set
the four lines at the end of `example.env` in `.env` and start again. UnderDoc reaches the gate at its own address
through Caddy. With `TS_TLS=internal` it trusts the root of Caddy's own CA: copy it next to the key and set
`UNDERDOC_GATE_CA=/run/underdoc/gate-ca.crt`:

```bash
docker compose -f deploy/gate/compose.yml exec caddy cat /data/caddy/pki/authorities/local/root.crt > deploy/gate/secrets/underdoc/gate-ca.crt
```

**A gate in front of several applications** stays possible: leave `deploy/gate` out and run UnderDoc behind that gate
as [below](#the-gate); the configuration of the app is the section `[apps.underdoc]` of the same file.

The session stays on the gate's host; UnderDoc's host gets a connection cookie of its own by a code exchange
(`/.tinysesam/start`, TinySesam's T-26), so no cookie of the gate sits on a parent domain. `scripts/check-gate.sh` (in
`scripts/check-services.sh`) starts this file as it is with the published images and plays the browser through Caddy
over TLS: the three ways of the file load, nobody comes in without the gate whatever headers they send, a local account
signs in with its password and a person of a made-up provider through it, UnderDoc takes the person and the role of
the app from the gate alone, and the account API, the reset of access and the approvals answer at the gate's address.

## The gate

Whatever comes through the gate is checked by the gate's Go client (TinySesam `clients/go`, pinned by its module tag `clients/go/v0.40.0`). UnderDoc
never reads who someone is, how they signed in or what kind of account they have from a header on its own.

| Setting | Meaning | Default |
|---|---|---|
| `UNDERDOC_GATE_MODE` | `signed`: the Remote headers the gate's proxy sets, believed only with the identity token the gate signed for them ([below](#signed-mode), T-117); the built-in gate runs so. Without `UNDERDOC_GATE_ISSUER`, `UNDERDOC_GATE_AUDIENCE` and the identity keys the start stops and names them. `header`: the same headers, believed for the address they come from (forward auth, or the claims of a gate token the proxy checked); only by name and only with `UNDERDOC_GATE_PROXIES`. `token`: UnderDoc checks the gate token itself and ignores every Remote header | `signed` |
| `UNDERDOC_GATE_PROXIES` | Header and signed mode: the addresses or networks the proxy connects from, separated by commas. A request from any other address is refused. Not the Docker network of the proxy: its gateway is the host, and anything there would be believed; the proxy's fixed address with `/32` | none: header mode does not start; signed mode believes a signed header from any address, with a warning at the start where UnderDoc listens beyond loopback |
| `UNDERDOC_GATE_HEADER_USER`, `_NAME`, `_EMAIL`, `_GROUPS`, `_ID`, `_AUTH`, `_KIND`, `_PERMISSIONS` | Header mode: the names of the headers where the gate's `forward_headers` renames them. The proxy must then remove each renamed one from what the client sends, on every path: its `-Remote-*` lines (the gate's templates, [`deploy/gate/Caddyfile`](../deploy/gate/Caddyfile)) strip only the Remote names, so add a line for each; the start warns with their names | `Remote-User`, … |
| `UNDERDOC_GATE_ISSUER`, `UNDERDOC_GATE_AUDIENCE` | Token mode: the gate's base address and the audience the proxy names. Signed mode: the gate's base address and UnderDoc's host | none |
| `UNDERDOC_GATE_KEYS` or `UNDERDOC_GATE_JWKS_URL` | Token mode: the gate's public keys (`tinysesam gate-key`, comma separated), or the address of its key set. Signed mode: the gate's identity keys, or their key set `https://<gate>/auth/identity/jwks.json`, never the gate token's | none |
| `UNDERDOC_GATE_TENANT_ISSUER` | Signed mode with many tenants: the issuer of every tenant but main, with `{tenant}` for its ID, e.g. `https://{tenant}.auth.example.com` ([tenants](#tenants)) | none |
| `UNDERDOC_GATE_HOSTER_ISSUER` | Signed mode with many tenants: the issuer of the tenant hoster, the gate's hoster host (`tenants.hoster_host`), e.g. `https://hoster.example.com` | `UNDERDOC_GATE_TENANT_ISSUER` with `hoster` |
| `UNDERDOC_GATE_COOKIE` or `UNDERDOC_GATE_TOKEN_HEADER` | Token mode: where the token comes from | the gate cookie |
| `UNDERDOC_GATE_KIND` | Empty or `required`: a request without `Remote-Kind`, or with a value other than `user` or `service`, is refused (403). `legacy`: the way back for a proxy that does not set `Remote-Kind` yet, header mode only, with a warning at the start | `required` |
| `UNDERDOC_ADMIN_ROLE` | The role of the app in the gate whose holders administer UnderDoc (`UNDERDOC_ADMIN_GROUP` is still read as its old name). The gate's own `admin` is never one, and naming it stops the start | `underdoc-admin` |
| `UNDERDOC_SPACES_ROLE` | The role of the app in the gate whose holders may create spaces, the collections at the top ([rights.md](rights.md#spaces)). Administrators may anyway | `underdoc-spaces` |
| `UNDERDOC_DELEGATE_ROLE` | The role of the app in the gate whose holders are delegated administrators: the accounts of every group and archiving groups, nothing else of an administrator ([accounts.md](accounts.md#two-levels-of-administration)). Never the administrator's role or the gate's `admin` | `underdoc-delegate` |
| `UNDERDOC_AUDIT_ROLE` | The role of the app in the gate whose holders read the audit log (T-44, `account.PermAudit`). An administrator does not read it for being one; never the gate's `admin` or a role of administrators, and never on the allowlist of invitations (`UNDERDOC_ACCOUNTS_ROLES`): give it to each auditor in the gate | `underdoc-audit` |
| `UNDERDOC_GATE_PERMISSIONS` | `on`: the two levels of administration follow the gate's permissions of the app instead of the two roles ([below](#the-levels-from-the-gates-permissions), T-98). Only behind a proxy of the gate that strips `Remote-Permissions` | `off` |
| `UNDERDOC_SERVICE_ACCOUNTS` | The lasting IDs (`Remote-Id`) of the service accounts allowed in, separated by commas. Any other service account is refused (403) | none |

**When the gate gets new keys** (TinySesam T-111, T-72), the automation key of UnderDoc's service account and every
sign-in link not used yet are void at once; the gate answers 401 until UnderDoc has its new key. UnderDoc says so
instead of treating it as a gate that does not answer. What to do: [accounts.md](accounts.md#a-new-key-of-the-gate) (B-8).

The names of the claims of a gate token (`ts_user`, `ts_id`, `ts_auth`, `ts_kind`, …) are fixed by the gate's
specification. `UNDERDOC_GATE` is gone: an instance with `UNDERDOC_GATE=off` does not start, since nobody could sign in.

**The duties of the proxy** in header mode, as the gate states them: it removes every Remote header the browser sent, on
every path, and sets them only from the gate's answer; UnderDoc is reachable through the proxy alone. Header mode starts
only with the proxy's addresses in `UNDERDOC_GATE_PROXIES`, so that headers from anywhere else count for nothing: without
them, anybody who reaches UnderDoc beside the proxy would be whoever their headers name, an administrator included, and
a warning in the log would not stop that. Only the addresses of share
links (`/s/…`) are open at the gate; everything else, `/link/…` included, needs a sign-in there.

### Signed mode

In header mode UnderDoc believes the Remote headers because of the address they come from. In signed mode
(`UNDERDOC_GATE_MODE=signed`, TinySesam's signed header mode, ADR-21, T-117) it believes them only together with the
identity token the gate signs for every request it lets through, a session, an API key, an OAuth agent or an app
password alike: signed with the gate's identity key, for UnderDoc's host (the audience), for as long as the gate's
`identity_token_ttl_sec` says (60 seconds by default; the client takes no token that lives longer than 300 seconds, and
allows 10 seconds of clock skew), and every header must say exactly what the token says. A header without a token, a header changed beside a valid token, a token
of another host or one that has expired gets nobody in (403 for headers the gate did not sign, 401 for a token that does
not hold). What it needs:

- the gate: `identity_token_enabled = true` ([`deploy/gate/tinysesam.toml`](../deploy/gate/tinysesam.toml));
- the proxy: it removes the `X-TinySesam-Identity` the browser sent, on every path, and passes the gate's own on with
  the Remote headers ([`deploy/gate/Caddyfile`](../deploy/gate/Caddyfile), TinySesam's templates);
- UnderDoc: `UNDERDOC_GATE_ISSUER` (the gate's base address), `UNDERDOC_GATE_AUDIENCE` (its own host) and
  `UNDERDOC_GATE_JWKS_URL=https://<gate>/auth/identity/jwks.json`, which it fetches over TLS (through Caddy in the
  built-in gate). `UNDERDOC_GATE_KIND=legacy` is refused: the token always carries the kind.

A wrong audience shows in the log of UnderDoc like this, at most once in ten minutes for each reason:
`{"time":"…","level":"WARN","msg":"identity token refused","reason":"audience does not match","expected_audience":"wiki.example.org"}`.
A wrong issuer names `expected_issuer`; the token itself is never logged. A program gets `401` as JSON with
`WWW-Authenticate: Bearer resource_metadata="…", error="invalid_token"` on `/mcp` and under `/api/`, a browser the page
*Not signed in*. Signing in again does not help against a wrong setting.

Signed mode is the default: an instance that names no mode runs so, and stops at the start where the gate's issuer,
audience or keys are missing. The identity keys come from the key set, which the client keeps for the `max-age` the
gate sends (300 seconds without one, between 60 seconds and an hour), so a key the gate drops counts that long still;
where the gate does not answer when the time is up, the client goes on with the set it has for up to an hour more.
With many tenants every host keeps its own issuer, audience and tenant, and all of them share one cache of the key set
([tenants.md](tenants.md), T-159); there a key the gate drops can count up to a minute longer.

`UNDERDOC_GATE_PROXIES` still counts in signed mode: a token copied from a request could be replayed with its headers
until it expires, from where UnderDoc can be reached beside the proxy. Without it the start warns where UnderDoc listens
beyond loopback (`UNDERDOC_ADDR`); on loopback only the host itself reaches it. `scripts/check-gate.sh` starts UnderDoc once
without it, so that the signature alone stands, and sends these attacks straight at it.

**Who someone is.** A person is bound by the lasting ID of their account in the gate (`Remote-Id`, the token's `ts_id`),
never by their login, name or mail. A request without it is not signed in. At the first request the account of
UnderDoc is made, keyed by that ID; a new login in the gate keeps the account. The roles in `Remote-Groups` become groups
that can only be read; a request that did not sign in as a session carries a part of the roles only, so only a session
changes the groups of an account.

**Administrators** hold the role of the app (`UNDERDOC_ADMIN_ROLE`), compared exactly; **delegated administrators** hold
a role of their own (`UNDERDOC_DELEGATE_ROLE`, [accounts.md](accounts.md#two-levels-of-administration)). An account can also be marked as
an administrator on the command line, the emergency access below. Administrators in the web take such a mark back; they
give it to nobody.

### The levels from the gate's permissions

With `UNDERDOC_GATE_PERMISSIONS=on` (T-98) the two levels follow TinySesam's permission layer instead of the two roles:
the gate passes on what a person holds for UnderDoc's host (`Remote-Permissions`, the claim `ts_perms` in token mode),
and the client compares it exactly.

| Permission of the app | Makes |
|---|---|
| `underdoc.administer` | an administrator |
| `underdoc.accounts` | a delegated administrator: the accounts of every group and archiving groups |
| `underdoc.audit` | an auditor, who reads the audit log (T-44), instead of `UNDERDOC_AUDIT_ROLE` |

- UnderDoc declares both in the gate's configuration, as the manifest of the app (`permissions` in `[apps.underdoc]` of
  [`deploy/gate/tinysesam.toml`](../deploy/gate/tinysesam.toml); declaring grants nothing). The operator assigns them to
  roles in the gate's panel, for example `underdoc.administer` to `underdoc-admin`; never to `underdoc-user` or another
  role of UnderDoc's allowlist, or every invitation would make an administrator. The gate's own `admin` holds none of
  them (`admin_implies_permissions` stays off).
- The roles `UNDERDOC_ADMIN_ROLE` and `UNDERDOC_DELEGATE_ROLE` make nothing then; `UNDERDOC_SPACES_ROLE` stays a role.
  A service account and an agent hold neither level, whatever the gate gives them (B-4, ADR-36).
- Whether another account is an administrator's or a delegate's, for a delegate managing it, the gate's permission API
  says (`GET /auth/api/users/{id}/permissions`, the scope `permissions:read` in `permission_scopes` of the app; the start
  refuses without it where the account API is on). What the gate made an account at its last sign-in in a session is
  kept as a hint, so that a delegate still cannot lock an administrator while the gate does not answer. Without the
  account API that hint is all there is: an account made an administrator in the gate since its last sign-in counts as
  none for a delegate until it signs in again ([accounts.md](accounts.md)).
- Off, the default, a `Remote-Permissions` makes nothing: a proxy of the gate older than its permissions (before
  TinySesam 0.35) passes one a client sends on. Turn it on only behind one that strips it, as the templates of the gate
  and the Caddyfile of the built-in gate do. An outside gate without permissions keeps working with the roles.

**How someone signed in.** The client reads `Remote-Auth` (`session`, `oauth`, `apikey`, `app-password`). Every request
that did not sign in as a session belongs to the built-in group Agents, a missing or unknown value included
([rights.md](rights.md#the-group-agents)): it may never manage rights, share, delete for good or read passwords, and an
administrator's agent administers nothing. A gate token from before TinySesam 0.26.3 has no `ts_auth`, so it is an agent
until it expires.

**What kind of account.** `Remote-Kind` says person (`user`) or service account (`service`). The gate's proxies set it on
every request and remove what the browser sent (TinySesam, 2026-11-23), so it is required: a request without it, empty,
or with any other value is refused (403), as the gate's client refuses it. `UNDERDOC_GATE_KIND=legacy` is the way back
for a proxy that does not set it yet: a missing `Remote-Kind` is then filled in as `user`, so that the client checks
everything else, and kept as unknown; an unknown value stays refused. A service account nobody allowed is refused there
only when the proxy sends its kind; without it, it comes in as a person, which the warning at the start says (B-4). An
allowed one stays a service account either way. In token mode the kind is signed and always required.

**Service accounts** come in only with a lasting ID an administrator allowed in `UNDERDOC_SERVICE_ACCOUNTS`; any other
request the gate names a service account is refused (403, the page "Refused"). An allowed ID is a service account
whatever kind a request names, and a service account is always an agent
([rights.md](rights.md#service-accounts)): it never belongs to everyone signed in or to a role of the gate, sees the
folder source empty, and gets only what is granted to it or to a local group it is put in. The list is read at the start,
which marks the accounts of those IDs in the database, so it holds for every decision about them.

A request without the gate gets the page "Not signed in" (401), the API included. A request the gate passed on but the
client refuses (a malformed Remote header or claim, a missing or unknown kind) and a service account nobody allowed get
the page "Refused" (403). `UNDERDOC_DEV_USER` stands in for the
gate on one machine, as the account with the lasting ID 1 and the role of the app.

### A program changes without an origin

A request that changes something through the API has to come from UnderDoc's own pages (`Sec-Fetch-Site`, else an
`Origin` of this host), since the gate signs browsers in with a cookie that a page of another site would send along. A
program that signed in by a key has no such page (B-58): where the gate says `apikey` or `oauth` and the request names no
`Origin`, no `Sec-Fetch-Site` and brings no cookie, it passes without ([files.md](files.md#from-a-script)). The kind the
gate checked decides, not the `Authorization` header: the built-in gate takes the key, and its own cookies, out before
UnderDoc sees the request. A session, an app password (Basic, which a browser sends on its own) and a sign-in of no known
kind stay under the check, and so do the forms of the browser. A proxy of your own passes `Remote-Auth` on as the gate
says it; without it nothing is let through.

## Share links

A link carries a token of its own and needs no sign-in ([rights.md](rights.md)). A link to comment or edit is taken by
an account of the tenant: its page leads to `/link/<token>`, behind the gate, where the signed-in person holds the role
from then on; an agent never takes one. The password of a link holds for both addresses.

## The emergency access

For a gate that lost the role of the app, whoever runs the instance marks an account as an administrator on the command
line, by the lasting ID of the gate, also before its first sign-in:

```bash
underdoc admin [--tenant <id>] grant <remote-id>    # marks the account of that lasting ID; made if need be
underdoc admin [--tenant <id>] revoke <remote-id>   # takes the mark back
underdoc account [--tenant <id>] list               # every account, its lasting ID, its source and its mark
```

Accounts that exist in the gate before their first sign-in, for an import or handed to UnderDoc by the gate's operator,
are made with `underdoc account add` and `underdoc account adopt` ([accounts.md](accounts.md#accounts-that-exist-already)),
by the lasting ID alone and without a mark.

The mark holds only for a session of that ID: someone with the same login and another ID is no administrator, and its
agent administers nothing. Take the mark back once the gate gives the role again.

## Accounts made before

Migration 031 binds every account of the gate that UnderDoc keyed by its ID to that ID. Every other account (one of the
gate keyed by its login because the gate sent no ID, a local account, an account of OIDC) keeps all it owns, but nobody
comes into it until whoever runs the instance binds it to the lasting ID of its person in the gate:

```bash
underdoc account bind [--tenant <id>] <key|login> <remote-id>
```

An ID bound to another account, or an account bound to another ID, is refused, so nobody takes over someone else's
account. Until it is bound, its person comes in as a new account. A local administrator stays marked, and administers
again once bound.

## Tenants

With `UNDERDOC_TENANTS=many` the gate names the tenant of every request (`Remote-Tenant`, TinySesam's ADR-20, T-45), and
the gate's client takes a request only where that is the tenant of its host; without it, with another one, or with a
tenant for another host it is refused (403) ([tenants.md](tenants.md#the-tenant-comes-from-the-gate)). With one tenant
`Remote-Tenant` is not read. In signed mode the gate signs each tenant's token with the address of the tenant's sign-in
host: `UNDERDOC_GATE_ISSUER` is main's, `UNDERDOC_GATE_TENANT_ISSUER` every other tenant's with `{tenant}` for its ID,
and the audience is each host itself, so `UNDERDOC_GATE_AUDIENCE` stays empty.

## Secrets of other systems

What a tenant enters for other systems (sources, mailboxes and file sources later) is sealed with AES-256-GCM under
`UNDERDOC_SECRET_KEY` (32 random bytes in base64, for example `openssl rand -base64 32`), bound to its tenant and its
name, so a sealed value copied elsewhere does not open. It can be written and used, never shown again, and never reaches
a log. Without the key, the ways that need it are not offered. Package `vault` is the building block for later modules:
`vault.Store{Vault, Rows: db}` with `Put`, `Has`, `Use` and `Delete`. The same vault seals the passwords in the text and
the NT hashes of Samba. **Changing the key** (2026-11-20): start with the new key in `UNDERDOC_SECRET_KEY` and the old
one in `UNDERDOC_SECRET_KEY_OLD`, run `underdoc rekey`, then drop the old key ([secrets.md](secrets.md#the-key)).

## Libraries

| Library | Version | Licence | For |
|---|---|---|---|
| [TinySesam gate client](https://github.com/Ollornog/TinySesam/tree/main/clients/go) | `v0.40.0` | MIT | the gate: headers and gate token, and the check of its approvals (`VerifyApproval`, [accounts.md](accounts.md#deleting-for-good-with-an-approval)); standard library only |
| [golang.org/x/crypto](https://github.com/golang/crypto) | 0.59.0 | BSD-3-Clause | Argon2id of the passwords of share links |
