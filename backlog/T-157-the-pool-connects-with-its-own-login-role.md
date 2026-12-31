---
type: Task
title: The pool connects with its own login role
status: erledigt
id: T-157
milestone: M-31
points: 13
sprint: SA
created: '2026-12-29'
---
# T-157 — The pool connects with its own login role

Found with M12 of T-134 (ud-kette): the pool can reach full rights today (RESET ROLE or set_config('role') in the superuser setup; in the owner setup the pool is the owner), so it can switch off the chain trigger or RLS. A separate LOGIN role for the pool (a second URL, the owner URL only for migrations) makes REVOKE, SECURITY DEFINER and RLS a hard border. Operators must change their setup: decision of the maintainer.

**2026-12-31:** built in two steps (ADR-46). First the pool logs in as a role of its own and one address stops the
start; then (migration 140, 8 → 13 points) the pool loses UPDATE and DELETE on the log and every writing on the chain,
and the retention runs in functions of the owner bound to the tenant and to at least 30 days on the clock of the
database, which closes M12 of ADR-41 for the role of the pool.
