---
type: Bug
title: A reorder from a stale view moves a page back
status: erledigt
sprint: S1
id: B-15
milestone: M-30
points: 2
created: '2026-12-14'
---
# B-15 — A reorder from a stale view moves a page back

From the team server's look at B-12 (N12): if a page was moved before a reorder request from a stale browser view arrives, the request counts as a move back. The API does not tell a reorder from a move. The client sends the place it saw (from); if it differs, answer ErrMovedElsewhere (409).
