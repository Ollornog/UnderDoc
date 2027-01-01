---
type: Bug
title: Reloading pages in the background logs openings
status: erledigt
id: B-57
milestone: M-14
points: 2
created: '2027-01-01'
---
# B-57 — Reloading pages in the background logs openings

Reloads and the start of the workspace fetched pages nobody was looking at, and each went into the log of access as an opening. Done when: only a page in view is fetched, another one once the person turns to it, and no content is delivered without an entry.
