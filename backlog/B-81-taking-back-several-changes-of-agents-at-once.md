---
type: Bug
title: Taking back several changes of agents at once stalls on a small pool
status: erledigt
id: B-81
milestone: M-16
points: 1
created: '2027-01-01'
---
# B-81 — Taking back several changes of agents at once stalls on a small pool

TakeBack asked the version horizon through the pool while its transaction held locks. It is asked in the transaction.
