---
id: M-21
type: Milestone
title: "Websites: build and publish"
status: offen
sprint: später
rest_points: 21
rank: 23
blocked_by: [M-5, M-8]
tags: [ui, sites]
created: 2026-11-06
---

A site builder in the spirit of Google Sites: a site is a document type, and its children become its pages. What it
covers is settled in ADR-49 (T-8): the layouts of sections and columns are decided on mockups; a site is published
under a host name of its own, public only where set explicitly, and UnderDoc serves it as static files; no other
websites in a window; no hand-written HTML.

**Done when this is true:**

- A site has a navigation built from its children, a theme and a home page.
- Pages are built from sections with columns, which fits the rule against free placement.
- Publishing creates a fixed version under a host name of its own, and changes stay private until the next publish.
- A published site is public only where that is set for it; else only signed-in readers see it.
- Published pages show frozen data, with all embedded objects listed for release, like public shares (M-5).
- Nothing on a published site loads from third parties.
- A site can be exported as static files.

**Settled on 2026-11-16 (talk with the maintainer, sprint of that day):** May be built in the sprint.
