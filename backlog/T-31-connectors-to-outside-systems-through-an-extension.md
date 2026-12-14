---
type: Task
title: Connectors to outside systems through an extension point
status: erledigt
sprint: S4
points: 13
id: T-31
milestone: M-31
created: '2026-11-23'
---
# T-31 — Connectors to outside systems through an extension point

Access to outside systems, shared or per person, stored encrypted. Reading and searching go through the common source search and read by URI (ADR-34); tools that act in an outside system come per connector and show only for people with access. A private connector plugs in at the extension point without changing UnderDoc. Timeouts per connector; every call logged.

**Built on 2026-12-14** ([docs/connectors.md](../docs/connectors.md), ADR-34, migration 048), point by point:

- Extension point: a kind of connector registers itself (`connector.Register`); UnderDoc brings `records` (no outside
  system) and `remote` (a JSON protocol over HTTPS, so a private connector plugs in without changing UnderDoc). Module
  Sources, off by default; only the sources set up are made, per call.
- Access shared or per person: credentials sealed by the vault, given only by a person in the browser, never answered,
  never logged, removed with their source.
- Reading and searching through `source_search` and `source_read(uri)` (and `/api/sources/search|read`), one check of
  rights: who may use the source, then the audience of each record, checked again by UnderDoc. Not there and not for the
  person answer the same.
- Tools that act come per kind as actions, `act_<source>_<action>`, only for whoever may use the source.
- Timeouts per source (1 to 60 s); every call logged (action `source`), never with what a failing connector said.
- Data pages read `<system>:<field>` through the same check (T-30).

Mutations: 28, all red; one pair equivalent (the check of administrators in the web and in the database, each alone).
