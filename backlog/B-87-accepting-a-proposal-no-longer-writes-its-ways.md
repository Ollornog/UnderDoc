---
type: Bug
title: Accepting a proposal no longer writes its ways where only agents write
status: erledigt
id: B-87
milestone: M-16
points: 2
created: '2027-01-01'
---
# B-87 — Accepting a proposal no longer writes its ways where only agents write

The fix of B-83 set the review aside for accepting too, against ADR-45: copies were silently not written and a new master was refused. The standing of the caller's context is kept again.
