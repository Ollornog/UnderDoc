---
type: Task
title: Measure how long moves wait while a large space is deleted
status: erledigt
sprint: S1
id: T-54
milestone: M-30
points: 5
created: '2026-12-14'
---
# T-54 — Measure how long moves wait while a large space is deleted

Since B-13 a deletion holds lockMoves of the tenant over all rounds of holdTree. Measure the waiting time of moves in another space while a space of 10k and 50k objects is deleted; if it is not seconds, take lockMoves per space and let moves between spaces take both in a fixed order.
