---
type: Decision
title: What a saved search keeps
status: erledigt
id: ADR-50
tags: [search, ui]
created: '2027-01-01'
---
# ADR-50 — What a saved search keeps

## Context

ADR-16 makes a saved search a document type: a query with strategy, filters and sources, placed in a collection like
any document, that runs again each time it opens. It leaves open what exactly is kept, how it runs again, and where it
is saved from. T-207 builds it.

## Decision

- **A kind of a module.** The module Saved searches (`saved-searches`, off by default like every new module) adds the
  kind `search` to the tree. Its title, place, rights, trash and history are those of the object, as for a bookmark:
  no list of its own per account and no second set of rights. Who wants one for themselves alone keeps it in a
  collection only they read.
- **Only the query is kept, never a hit.** The table `saved_searches` (migration 176) holds one JSON object per saved
  search, in the form `db.SavedQuery` checks: `q` (the words, at most 500 characters), `strategy` (`exact`, `full` or
  `meaning`; `meaning` is the full text until M-13 brings its own), and the filters of the results page: `type`,
  `collection` and `author` (IDs, never names, so a name never outlives the right to see it), `from` and `to`
  (YYYY-MM-DD), `tags`, `check` (the AI changes to check) and `archive` (the archived spaces too). Anything else is
  refused.
- **It runs with the rights of who opens it.** `GET /api/saved-searches/{id}/hits` reads the query with the rights of
  the person and hands it to the one search of the workspace (`/api/search`) with that person's request, so two
  people see two sets of hits, and a page someone may no longer read drops out at once.
- **Saved from the results page.** The results page offers Save search, with a name and a collection the person may
  create in; a saved search opened from the tree changes in the search and is saved back there. New in a collection
  makes an empty one.
- **Sources later.** Outside sources (T-31) keep their own hits beside those of the workspace; a saved search does not
  name them yet.
- **No tool of its own for agents.** An agent reads and changes a saved search through the doors every kind has, as
  the rights and the mode of the place (T-187) allow, and searches with the search tool.

## Consequences

- The mock of a saved search in the workspace (`D.ss1`) is gone; `/dev/ui` no longer shows one.
- A new filter of the search needs a field of `db.SavedQuery`, or a saved search cannot keep it.
- UnderDoc's own backup carries the queries in `.underdoc-saved-searches.json` beside the objects; the author of a
  filter goes by login and the collection by the ID of the backup, so a restore into another database finds both.
