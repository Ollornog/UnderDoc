# Services next to UnderDoc

<p><b>English</b> · <a href="../i18n/docs/services.de.md">Deutsch</a></p>

UnderDoc is one binary with PostgreSQL. A few things it does better with a service next to it, each optional:
[`deploy/compose.yml`](../deploy/compose.yml) starts them with Docker Compose, pinned by tag and digest. UnderDoc itself
and PostgreSQL are not in that file: they run however an installation runs them (see the README), or with UnderDoc's own
gate from [`deploy/gate/compose.yml`](../deploy/gate/compose.yml) ([sign-in.md](sign-in.md#the-built-in-gate)). A host
without containers runs them all as services ([systemd.md](systemd.md)).

| Service | For | Profile | Port (loopback only) | UnderDoc settings |
|---|---|---|---|---|
| Meilisearch | The search (ADR-24, [search.md](search.md)), the default engine | always | 7700 | `UNDERDOC_SEARCH_URL=http://127.0.0.1:7700`, the key in the file named by `UNDERDOC_SEARCH_KEY_FILE` or in `UNDERDOC_SEARCH_KEY` |
| Mailpit | Catching every mail in development and tests (M-7, M-22); it delivers nothing | always | 1025 (SMTP), 8025 (web) | none yet: UnderDoc sends no mail so far (until M-22, `scripts/check-services.sh` stands in for it) |
| OpenSearch | The search, as the choice of ADR-24 | `opensearch` | 9200 | `UNDERDOC_SEARCH_ENGINE=opensearch`, `UNDERDOC_SEARCH_URL=http://127.0.0.1:9200` |
| Gotenberg | Previews of Office files ([files.md](files.md)) | `office` | 3000 | `UNDERDOC_OFFICE_URL=http://127.0.0.1:3000` |

```bash
cd deploy
printf 'MEILI_MASTER_KEY=%s\n' "$(openssl rand -hex 24)" > .env && chmod 600 .env
docker compose up -d                                  # Meilisearch and Mailpit
docker compose --profile opensearch --profile office up -d   # and the optional ones
```

UnderDoc reads the key of Meilisearch from a file only UnderDoc can read (mode 0400), named in `UNDERDOC_SEARCH_KEY_FILE`,
or, where it runs in a container that gets its settings from a `.env` file, from `UNDERDOC_SEARCH_KEY` (a read-only
container cannot take a Compose secret from the environment). A new index is filled by itself when `serve` starts,
and an index the search service lost while UnderDoc runs within seconds ([search](search.md)); `underdoc reindex` fills
it again by hand.

**Rules the file keeps:**

- Every port listens on loopback only. Nobody but UnderDoc talks to these services; the browser asks UnderDoc.
- Secrets come from `.env` next to the file, never from the file itself. Compose refuses to start Meilisearch without
  `MEILI_MASTER_KEY`.
- OpenSearch runs without its security plugin, as in the tests: no user, no TLS, reachable only on loopback and in the
  network of these services. For anything beyond a test, switch the plugin on with a certificate the system trusts and a
  user with the rights on the indexes `<prefix>-*` ([search.md](search.md)), and set `UNDERDOC_SEARCH_USER`.
- The network has a fixed name, `underdoc-services`. UnderDoc running in a container of another Compose project joins it
  (`networks: {underdoc-services: {external: true}}`) and reaches the services by their names, for example
  `http://meilisearch:7700`; `127.0.0.1` inside a container is the container itself.
- The search engines are pinned here only: the tests start exactly these images (`scripts/search-engines.sh`) and
  Dependabot moves them in one pull request. `scripts/check-services.sh` (in the CI and in `scripts/check.sh`) starts the services from this
  file: Meilisearch has to take over a database of the version before, Gotenberg has to turn a spreadsheet into a PDF,
  Mailpit has to hand a mail sent over SMTP out of its API with subject, recipient and text (`internal/mailpit`, tag
  `mailpit`). So a green check accepts an update of any of the three, and Dependabot's updates of this file merge by
  themselves. UnderDoc sends no mail yet; once M-22 does, this test becomes the test of the real dispatch.

## Memory of OpenSearch

`deploy/compose.yml` gives OpenSearch half a gigabyte of heap and does not lock its memory (T-74, 2026-12-14). It used to
set `ulimits: memlock: -1`, which only allows a lock: OpenSearch locks its memory only with `bootstrap.memory_lock=true`,
so that line locked nothing and looked as if it did. It is gone, for these reasons:

- **Little memory is the case this file is for.** Locked, the process kept about 4 GB of mappings locked (`VmLck` of
  the container's Java process, measured on 2026-12-14), and no part of it can give way when PostgreSQL, UnderDoc or the
  office module need memory; the kernel takes it from them or ends one of them instead.
- **It was not faster.** On a host under load and memory pressure the suite tests of OpenSearch took 4.6 to 25.5 s
  (median 7.8 s) unlocked, with 200 to 500 MB swapped out after a few minutes of rest, and 10.7 to 34.9 s (median 17.5 s)
  locked: the pressure moved to everything else on the host.
- **The usual advice is for a host of its own.** OpenSearch advises locking, or turning swap off, on machines that run
  only OpenSearch. On such a host, add both lines to the service and give the container the memory:

  ```yaml
      environment:
        bootstrap.memory_lock: "true"
      ulimits:
        memlock: {soft: -1, hard: -1}
  ```

  `GET /_nodes?filter_path=**.mlockall` then answers `true`. Without the ulimit OpenSearch logs that it could not lock
  and runs on unlocked.

Meilisearch keeps its index in memory-mapped files, which the kernel pages in and out by itself; it has no such setting.

## Updating Meilisearch

A Meilisearch database belongs to the version that wrote it: a newer image refuses to start on it ("Your database
version … is incompatible"), and the search falls back to titles. The file sets `MEILI_UPGRADE_DB: "true"`, so a new
image upgrades the database in place when it starts (`--upgrade-db` since v1.51, the page "Updating" of the
Meilisearch documentation). On a database that is already current, or a new one, it does nothing, so it stays on.
Databases older than v1.12 cannot be upgraded this way.

The upgrade is **not atomic**: if it fails halfway, the database can be broken. Take a snapshot first:

```bash
cd deploy
docker compose stop meilisearch
docker run --rm -v underdoc-services_meilisearch:/meili_data:ro -v "$PWD":/backup debian:trixie-slim \
    tar -C /meili_data -czf /backup/meilisearch-before-update.tar.gz .
docker compose pull meilisearch && docker compose up -d --wait meilisearch
```

If the new version does not get healthy, stop it, restore the archive into the volume and go back to the image before.
The index holds nothing that is not in UnderDoc: an empty volume works too. UnderDoc notices within seconds that the index
is missing and fills it again, without a restart (`underdoc reindex` does the same by hand).
