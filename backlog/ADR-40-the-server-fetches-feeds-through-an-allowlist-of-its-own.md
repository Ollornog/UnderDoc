---
type: Decision
title: The server fetches feeds through an allowlist of its own
status: erledigt
id: ADR-40
tags: [news, network, security]
created: '2026-12-29'
---
# ADR-40 — The server fetches feeds through an allowlist of its own

## Context

The module News (M-26, T-120, T-121) shows the RSS and Atom feeds a person subscribes to. The browser must load nothing
from a third party (ADR-16), so the server fetches the feeds. A feed is an address a person types, so every fetch is a
request the server makes on behalf of someone who may want to reach what lies behind the server: its loopback, the
private network, the metadata service of a cloud. Sources of outside systems (T-31, T-99) already reach only what whoever
runs the instance lists in `UNDERDOC_SOURCE_TARGETS`, checked at each connection. Feeds differ from sources in two ways:
they carry no credential, and the useful ones lie anywhere on the Internet, so naming every host is no way to run them.

## Options

- **Where the check lives:** (a) a check of the address of the feed before the fetch; (b) the code of T-99, which checks
  the address the socket connects to, after the name was resolved and after every redirect; (c) a proxy in front of the
  server. (a) is lost to DNS rebinding and redirects; (c) is one more service to run.
- **Which list:** (a) the list of sources; (b) a list of its own in the same form, which may also open the public
  Internet. (a) would let a feed reach the systems a source reaches, and let one more host for feeds open sources.
- **What comes out:** (a) the HTML of the feed, sanitised; (b) text only, with a link out. (a) is a sanitiser to keep up
  against every trick of HTML and CSS, and pictures would load from third parties or need a proxy.

## Decision

Decided with the coordinator of the sprint on 2026-12-29, with two additions (attack tests, audit).

1. **Only the code of T-99 fetches.** `connector.Targets` checks every connection at the address it connects to, after
   the name was resolved, also after a redirect, never through a proxy of the environment.
2. **A list of its own, `UNDERDOC_FEED_TARGETS`,** in the form of `UNDERDOC_SOURCE_TARGETS`, and with one more word:
   `public`, any host name at public addresses only. `public` is refused in the list of sources: a source carries
   credentials. Without the list the server fetches no feed.
3. **Public feeds are opened by whoever runs the instance with `UNDERDOC_FEED_TARGETS=public`;** a feed inside the
   network needs its network or address in the list, as for sources (a name alone reaches public addresses only).
   `public` reaches the ports 443 and 80 only; any other port stands in an entry of its own, as for sources (T-99).
   Only `http` and `https`, no `user:password@`.
4. **Limits:** at most 2 MiB an answer, 15 s a fetch, 5 redirects, 200 entries a feed; titles and summaries are cut.
   A feed that declares a document type is refused (so no entity is ever expanded). Character sets: UTF-8, UTF-16 by
   its byte order mark, ISO-8859-1 and Windows-1252.
5. **Schedule:** each feed at most every 30 minutes, with a conditional request (`ETag`, `Last-Modified`), a backoff
   to 24 hours when it fails, `Retry-After` honoured; at most 4 fetches at once and 1 per host; the same address is
   fetched once per tenant, for all who subscribe to it; nothing is fetched while the module is off for the tenant.
6. **Text only.** Titles and summaries are plain text, markup and what scripts and styles hold are dropped, pictures
   never come along; an entry has a link out (`<a href>`, checked as a plain `http` or `https` address).
7. **Errors say nothing of the network:** a person reads "the feed cannot be reached" for every failure of the
   connection, of the status or of a limit; the log of the server has the reason, with the address without its query
   or fragment.
8. **A subscription is a private object of the kind `feed`** of whoever subscribes, which holds its entries and what
   was read. A feed that is down keeps its last entries. UnderDoc's own backup carries the subscriptions (address,
   title, what was read), not the entries, which the next fetch brings again.
   Addendum 2026-12-29 (T-120, as built): a subscription is no object of the tree but a row of tables of its own
   (migration 114), private to its person by its account, as the coordinator decided for built-in modules; and the
   backup carries the entries too, as text, so what was read holds after a restore also for entries the feed no longer
   lists, and a feed that is down keeps them through it (`.underdoc-feeds.json`, docs/export.md).
9. **Attack tests** (addition): `public` refuses private, shared, loopback, link-local and translated addresses, also
   for a name that answers with a public address first and a private one at the connection (DNS rebinding), and a
   redirect to a private address reaches nothing.
10. **Audit** (addition): every fetch counts as an outside use of the tenant in its audit, class `feeds`, with the
    host and the count only, never what the feed held.

## Consequences

- `connector.ParseFeedTargets` and `Targets.Client` belong to T-99's code; the list of sources refuses `public`.
- The package `internal/feeds` reads RSS 2.0, RSS 1.0 and Atom 1.0 and fetches; the module News is a built-in module
  with tables of its own, switched per tenant, and the fetch runs in the background job of the server.
- The HTML of a feed is never shown; a feed whose entries are only pictures shows their titles and links.
