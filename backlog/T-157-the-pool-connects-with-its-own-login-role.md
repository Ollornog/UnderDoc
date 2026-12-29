---
type: Task
title: The pool connects with its own login role
status: offen
id: T-157
milestone: M-31
points: 8
sprint: später
created: '2026-12-29'
---
# T-157 — The pool connects with its own login role

Found with M12 of T-134 (ud-kette): the pool can reach full rights today (RESET ROLE or set_config('role') in the superuser setup; in the owner setup the pool is the owner), so it can switch off the chain trigger or RLS. A separate LOGIN role for the pool (a second URL, the owner URL only for migrations) makes REVOKE, SECURITY DEFINER and RLS a hard border. Operators must change their setup: decision of the maintainer.
