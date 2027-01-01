---
type: Bug
title: Several deletions with copies at once stall on a small pool
status: erledigt
id: B-78
milestone: M-16
points: 2
created: '2027-01-01'
---
# B-78 — Several deletions with copies at once stall on a small pool

copyEverywhere asked the rights through the pool while its transaction held locks, so several deletions with copies at once could hold every connection and wait for one more. Rights are now asked in the transaction.
