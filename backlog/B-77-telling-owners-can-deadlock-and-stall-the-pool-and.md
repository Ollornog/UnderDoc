---
type: Bug
title: Telling owners can deadlock and stall the pool, and a move checks the wrong page
status: erledigt
id: B-77
milestone: M-16
points: 3
created: '2027-01-01'
---
# B-77 — Telling owners can deadlock and stall the pool, and a move checks the wrong page

Review of T-223. Notices were written before the change of the blocks, so two deletions telling the same owner could deadlock (40P01, a server error). Moves asked rights through the pool while their transaction held locks, so a small pool stalled. A move judged who could read by the destination instead of the source. Fixed: notices written last in a fixed order, deadlocks answer try again, rights asked in the transaction, the source page decides, and the person is told what their agent did.
