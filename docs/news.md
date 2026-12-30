# News

<p><b>English</b> · <a href="../i18n/docs/news.de.md">Deutsch</a></p>

The module **News** (`news`, off by default) adds the view **News**: feeds (RSS 2, RSS 1 and Atom) each person
subscribes to for themselves (M-26, T-120, T-121, [ADR-40](../backlog/ADR-40-the-server-fetches-feeds-through-an-allowlist-of-its-own.md)).

- **A subscription is the person's own.** Nobody else sees it, its entries or what was read, an administrator neither;
  an agent of the person reads them but subscribes to nothing, since a subscription makes the server reach outside.
- **The server fetches, on a schedule**, never because of a request: every 30 minutes, once for all who subscribe to
  the same address, four feeds at once and one at a time per host, at most 2 MiB each. A feed that fails waits an hour,
  doubling up to a day, and keeps its last entries. `ETag` and `Last-Modified` are sent, `Retry-After` is kept.
- **Only from the list of feed targets** (`UNDERDOC_FEED_TARGETS`, [docs/connectors.md](connectors.md#feeds-have-a-list-of-their-own)):
  an address the list does not allow is refused when someone subscribes, and the connection checks again every address a
  name resolves to and every redirect. Without the list the server fetches nothing and nobody subscribes.
- **Entries are text.** A title, a link (a plain web link, else none), a summary as plain text and a date; no HTML, no
  picture, nothing loaded from the feed's site. The newest 500 of a feed are kept.
- **The log** names what the server fetched as host and count only, in a class of its own, `feeds`, which each tenant keeps
  30 to 3650 days, a year by default, like the audit (ADR-40, migration 115, [rights.md](rights.md#the-log)).

## In the workspace

The entry News in nav1 counts the unread entries of all feeds. Its nav2 lists the feeds, each with its unread count, and
Subscribe to a feed, which opens a form; a refused address says why. nav3 lists the entries of a feed, the unread ones
marked, with Mark all as read and Unsubscribe (clicked twice). An entry opens in a tab as text, its date, summary and a
link that opens its site in a new tab; opened, it counts as read, and Mark as unread takes that back
(`internal/web/modassets/news/script.js`). The address of an entry (`/o/news:<feed>/<entry>`, percent-encoded as one
segment) opens it again after a reload, as does a tab of it in the layout of the windows.

## The API

| Door | What |
| --- | --- |
| `GET /api/feeds` | the person's subscriptions, each with its title, site, last fetch, problem and unread count |
| `POST /api/feeds` | `{"url":…,"title":…}`: subscribe; 400 for an address that is no feed or not allowed, 409 past 200 |
| `DELETE /api/feeds/{feed}` | end a subscription |
| `GET /api/feeds/{feed}/entries` | its entries, the newest first (`limit`, at most 500) |
| `POST /api/feeds/{feed}/read` | `{"entries":[…],"all":false,"read":true}`: mark entries read or unread |

## Backup

UnderDoc's own backup carries every subscription with its entries and what was read, by the login of its person
(`.underdoc-feeds.json`, [docs/export.md](export.md#layout)); the zip of the web carries none.
