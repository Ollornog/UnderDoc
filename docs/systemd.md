# Running UnderDoc without containers

<p><b>English</b> · <a href="../i18n/docs/systemd.de.md">Deutsch</a></p>

UnderDoc is one binary. On a host of its own (Debian or Ubuntu) it runs under systemd, with PostgreSQL from the packages
of the PostgreSQL project (PGDG) and Meilisearch as a service next to it. The sign-in gate in front
([sign-in.md](sign-in.md)) runs wherever it runs; this page covers UnderDoc and what it needs.

The files are in [`deploy/systemd`](../deploy/systemd): the units of UnderDoc and of Meilisearch and an example of their
settings. A test keeps them and this page to settings the binary reads.

## Build the binary

There are no releases yet. Build it from the source, on a machine with Go and Node in the versions the
[`Dockerfile`](../Dockerfile) names:

```bash
git clone https://github.com/Ollornog/UnderDoc && cd UnderDoc
scripts/build-js.sh            # editor, PDF preview, text of pictures and diagrams, embedded in the binary
go run ./cmd/golicenses        # the licence notices, embedded too
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/Ollornog/UnderDoc/internal/version.Revision=$(git rev-parse HEAD)" \
  -o underdoc ./cmd/underdoc
```

A plain `go build` without the first two steps starts, but has no editor. Copy `underdoc` to the host and install it as
`/usr/local/bin/underdoc`:

```bash
sudo install -m 0755 underdoc /usr/local/bin/underdoc
```

## PostgreSQL

Add the repository of PGDG and install the current major release:

```bash
sudo apt install -y postgresql-common
sudo /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh
sudo apt install -y postgresql
```

UnderDoc uses two roles ([Two roles of the database](secrets.md#two-roles-of-the-database)): the owner of the database
runs the migrations, and the server connects with a role that has no rights of its own. `--pwprompt` asks for each password, so it stands in no history; take
letters and digits (`openssl rand -hex 24`), which need no escaping in an address:

```bash
sudo -u postgres createuser --pwprompt underdoc
sudo -u postgres createuser --pwprompt underdoc_app
sudo -u postgres createdb --owner underdoc underdoc
```

UnderDoc grants the server's role what it needs at every start. PostgreSQL of these packages listens on loopback and asks
for the password there; leave it so.

## Meilisearch

The search (ADR-24, [search.md](search.md)) runs as a service of its own. Take the version
[`deploy/compose.yml`](../deploy/compose.yml) pins, the one the tests run against, and compare the checksum with the one
its release page on GitHub shows:

```bash
version=$(sed -n 's#^    image: getmeili/meilisearch:\(v[0-9.]*\)@.*#\1#p' deploy/compose.yml)
curl -fLO "https://github.com/meilisearch/meilisearch/releases/download/$version/meilisearch-linux-amd64"
sha256sum meilisearch-linux-amd64
sudo install -m 0755 meilisearch-linux-amd64 /usr/local/bin/meilisearch
sudo useradd --system --home-dir /var/lib/meilisearch --shell /usr/sbin/nologin meilisearch
sudo install -D -m 0600 deploy/systemd/meilisearch.env.example /etc/underdoc/meilisearch.env   # then set the key
sudo install -m 0644 deploy/systemd/meilisearch.service /etc/systemd/system/
sudo systemctl daemon-reload && sudo systemctl enable --now meilisearch
```

A newer version upgrades its database in place when it starts (`MEILI_UPGRADE_DB`); take a snapshot first, as
[Updating Meilisearch](services.md#updating-meilisearch) says.

## UnderDoc

```bash
sudo useradd --system --home-dir /var/lib/underdoc --shell /usr/sbin/nologin underdoc
sudo install -d -m 0755 /srv/underdoc
sudo install -D -m 0600 deploy/systemd/underdoc.env.example /etc/underdoc/underdoc.env   # then fill it in
sudo install -m 0644 deploy/systemd/underdoc.service /etc/systemd/system/
sudo systemctl daemon-reload && sudo systemctl enable --now underdoc
curl http://127.0.0.1:8081/healthz      # ok, the revision of the source and the last migration
journalctl -u underdoc                  # why it did not start
```

- **The settings** stand in `/etc/underdoc/underdoc.env` alone (the example names each). It holds passwords and keys:
  systemd reads it as root, so it stays `0600 root:root`. A file a setting *names* (a certificate, a skill, a key file)
  is read by UnderDoc itself, so the user `underdoc` has to be able to read it.
- **The unit** runs UnderDoc as its own user, without new privileges or capabilities, with the system read only and
  home folders hidden. It writes only the content store, `/var/lib/underdoc` (`ReadWritePaths`); for a store elsewhere,
  change `ReadWritePaths` with `UNDERDOC_STORE_DIR`.
- **The proxy of the gate** on the same host reaches `127.0.0.1:8080`. On another host, set `UNDERDOC_ADDR` to the
  address of this one in their network and `UNDERDOC_GATE_PROXIES` to the proxy's address.
- **Samba** ([samba.md](samba.md)) needs its own helper process and is not part of this unit.
- **The journal** holds one line per request (`request`, at INFO, without the query or the client's address) and an
  ERROR for what failed on the server. A request the client gave up, as a reload of the page does, is its line with
  `given_up=true` and nothing more: what failed because of it is no error (B-45). Its status is 499 (client closed the
  request) when nothing was sent yet, otherwise the one sent (B-47). A deadline that passed is an error.

The commands of the binary (import, export, accounts, [sign-in.md](sign-in.md)) need the same settings. Run them as the
service's user with the same file:

```bash
sudo systemd-run --pipe --wait --collect -p User=underdoc -p Group=underdoc \
  -p EnvironmentFile=/etc/underdoc/underdoc.env /usr/local/bin/underdoc account list
```

Folders they read or write are read or written by the user `underdoc`.

### Updating

Build the new binary, install it over the old one and `sudo systemctl restart underdoc`: the start runs the migrations.
Take a backup of the database and the store before ([export.md](export.md)).

## A gate with a certificate of its own

UnderDoc fetches the gate's identity keys, and talks to its account API, over TLS. A gate whose certificate comes from
an authority of your own (such as Caddy's `tls internal`) is trusted when the host trusts that authority:

- **for the whole host:** copy its root certificate to `/usr/local/share/ca-certificates/<name>.crt` and run
  `sudo update-ca-certificates`;
- **for UnderDoc alone:** set `SSL_CERT_FILE=/etc/underdoc/gate-ca.crt` in the settings. UnderDoc reads that file
  *instead of* the system's bundle file; the certificate folder of the system (`/etc/ssl/certs`) is still read, so on
  Debian and Ubuntu public certificates still hold.

The file has to be readable by the user `underdoc`. UnderDoc does not check it at the start: the keys are fetched at the
first sign-in, so a wrong path or certificate shows then, in the journal.

## Moving an instance to another address

The address of an instance stands in more places than the DNS record. Change them together, then restart the gate and
UnderDoc:

| Where | What names the old address |
|---|---|
| UnderDoc | `UNDERDOC_GATE_AUDIENCE`, the host of UnderDoc alone, without `https://`: in [signed mode](sign-in.md#signed-mode) a token for another host gets nobody in. With many tenants `UNDERDOC_TENANT_DOMAIN` and `UNDERDOC_HOSTER_HOST`. `UNDERDOC_GATE_ISSUER`, `UNDERDOC_GATE_JWKS_URL` and `UNDERDOC_GATE_URL` only when the gate moves too |
| The proxy | the site of UnderDoc, with the same forward auth and the route of `/.well-known/oauth-protected-resource*` to the gate |
| The gate | `forward_apps`, the hosts it protects, `apps.underdoc.hosts`, the `return_urls` of approvals, and `oauth_resources` with `https://<new host>/mcp` ([`deploy/gate/tinysesam.toml`](../deploy/gate/tinysesam.toml)) |

- **MCP clients sign in again.** A token holds for one resource, `https://<old host>/mcp`, and no other: each person
  adds the server with its new address ([mcp.md](mcp.md#sign-in)).
- **Links.** Links between pages name no host and keep working. Share links, bookmarks and addresses written into a
  page name the old host: let the proxy redirect it to the new one, keeping the path. That helps browsers, not MCP
  clients.
