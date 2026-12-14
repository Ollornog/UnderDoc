---
type: Bug
title: 'Readers of an object are computed per read: about 0.4 s at 2000 accounts'
status: erledigt
sprint: S1
id: B-14
milestone: M-30
points: 8
created: '2026-12-14'
---
# B-14 — Readers of an object are computed per read: about 0.4 s at 2000 accounts

Found in B-8 (2026-12-14). object_readers costs about 0.4 s per read with 2000 accounts, so a search with 20 hits takes about 8 s. Compute the readers set-based or cache them per object and rights version; measure with EXPLAIN ANALYZE at 2000 and more accounts before and after.
