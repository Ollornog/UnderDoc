---
type: Task
title: ANALYZE after a large import; measuring tests analyze as the owner
status: erledigt
sprint: S1
id: T-80
milestone: M-30
points: 3
created: '2026-12-15'
---
# T-80 — ANALYZE after a large import; measuring tests analyze as the owner

Without statistics the recursive CTEs (holdTree, delete) go quadratic: at 10k accounts 6 s each and 33 M discarded join rows. Affects the T-54 figures (G8, from T-68).
