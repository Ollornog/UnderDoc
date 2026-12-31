---
type: Task
title: Settling uses in other pages keeps the lock order
status: erledigt
id: T-198
milestone: M-30
points: 3
sprint: SA
created: '2026-12-31'
---
# T-198 — Settling uses in other pages keeps the lock order

Found with T-183 (ud-anhang): deleting or changing a block that other pages embed settles those uses in the same transaction (copyInto, newMaster: a copy or a new master in the other page). That locks the other page after the change took the counter of the tenant's storage (migration 021), so a person writing that page at the same moment meets it in a deadlock, as the move of a block did before T-183. Lock the pages of the uses before anything changes, in the order of their IDs, and test it with two writers in both orders.
