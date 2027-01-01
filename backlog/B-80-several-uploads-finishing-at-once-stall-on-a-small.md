---
type: Bug
title: Several uploads finishing at once stall on a small pool
status: erledigt
id: B-80
milestone: M-16
points: 2
created: '2027-01-01'
---
# B-80 — Several uploads finishing at once stall on a small pool

Finishing an upload that becomes a new version of the file of its name asked rights and the share through the pool while the transaction held locks, so several at once could hold every connection. Rights are asked in the transaction, the share before it.
