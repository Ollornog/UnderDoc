---
type: Decision
title: What the site builder covers
status: erledigt
id: ADR-49
tags: [ui, sites]
created: '2026-12-31'
---
# ADR-49 — What the site builder covers

## Context

M-21 builds websites from pages: a site is a document type, its children are its pages, and a publish makes a fixed
version. T-8 left four questions open: the layouts of sections and columns, where and how a site is published, whether
other websites show in a window, and whether hand-written HTML is allowed. The maintainer confirmed the recommendations
on 2026-12-31.

## Decision

- **Sections and columns:** which layouts the builder offers is decided later, on mockups, when M-21 is built. Until
  then only the rule stands: a page is built from sections with columns, never by free placement.
- **Publishing:** a site is published under a host name of its own, not under a path of the app. It is public only
  where that is set explicitly for the site; else only signed-in readers see it. UnderDoc serves the published version
  itself as static files; the export as static files stays for other hosting.
- **Other websites in a window:** not offered. A frame of another site loads from a third party, which the rule that
  nothing is loaded from third parties forbids, and many sites refuse to be framed. A link to another site stays.
- **Hand-written HTML:** left out. Its scripts would run with the rights of the app, or it would need an origin or a
  sandbox of its own.

## Consequences

M-21 needs a host name per site and a switch for public reading, both under the rules of public shares (M-5). The
builder renders only its own blocks; a site has no way to bring scripts or frames of others. The layouts are the open
part, settled with the mockups at the start of M-21.
