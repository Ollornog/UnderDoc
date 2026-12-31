---
type: Task
title: The pool writes no place of the chain
status: erledigt
id: T-199
milestone: M-31
points: 3
sprint: SA
created: '2026-12-31'
---
# T-199 — The pool writes no place of the chain

Found with T-157 part B: the role of the pool may still insert an entry of the log with `chain_seq`, `chain_hash` or
`chained_at` set. The trigger links only an entry without a place, so such an entry passes the chain, or takes the
place of the next real entry and stops the log. Remedy: INSERT on the columns of the content alone (column rights in
`grantApp`). Done when: an entry with a place set in advance is refused for the role of the pool (42501), the next real
entry goes on, a right on those columns given by hand goes at the next start; mutation red.

Checked with it: the other tables whose triggers set a column set it in a trigger BEFORE the row is written
(`block_versions.agent`, `list_row_history.agent`), so what the pool sends there is overwritten; the counters and
queues the AFTER triggers keep are written by the triggers as the pool, so the pool keeps that right.
