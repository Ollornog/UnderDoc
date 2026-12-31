---
type: Task
title: The block lock in the trigger of attachment_shows keeps the lock order
status: erledigt
id: T-183
milestone: M-30
points: 1
sprint: SA
created: '2026-12-30'
---
# T-183 — The block lock in the trigger of attachment_shows keeps the lock order

Found with M15 (ud-m15): the trigger after insert on block_versions locks the row in blocks. In theory that is a new lock order next to the doors that lock the page; no deadlock was seen. Check the order of every writer and add a test with two writers in both orders.
