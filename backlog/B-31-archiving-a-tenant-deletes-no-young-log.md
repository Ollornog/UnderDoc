---
type: Bug
title: Archiving a tenant deletes no young log
status: erledigt
id: B-31
milestone: M-30
points: 3
sprint: SA
created: '2026-12-31'
---
# B-31 — Archiving a tenant deletes no young log

Found by the review of wave 1 of T-157. The pool may delete no young entry of the log (docs/rights.md, ADR-46), but it
had UPDATE on `tenants`: it could set a tenant archived and purge it at once, since `log_purge` asked only for the
state, and the log of the tenant, minutes old, was gone.

Done when: a trigger sets `archived_at` on the clock of the database when a tenant becomes archived and clears it when
it comes back (migration 169); the pool writes neither the column nor a tenant with it (column rights); `log_purge`
and `PurgeTenant` refuse a tenant archived less than 30 days ago, the least retention of the class audit; the hoster
says so; `TestReviewThePoolDeletesYoungEntriesByArchiving` passes; mutations red.
