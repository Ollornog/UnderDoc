---
type: Task
title: A deletion of a large space checks the rights of the tree set-based
status: erledigt
sprint: S1
id: T-68
milestone: M-30
points: 3
created: '2026-12-14'
---
# T-68 — A deletion of a large space checks the rights of the tree set-based

Found in T-54 (2026-12-14): mayTakeAll calls object_may per object, so deleting a space of 10,000 objects takes about 13 s and grows faster than linear (2,000 objects 2.5 s). Check the whole tree set-based like object_readers (B-14); measure before and after.
