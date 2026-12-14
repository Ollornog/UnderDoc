---
type: Task
title: 'The horizon per account: each reader sees versions from when it may read'
status: erledigt
sprint: S1
id: T-67
milestone: M-30
points: 13
created: '2026-12-14'
---
# T-67 — The horizon per account: each reader sees versions from when it may read

Decided by the maintainer on 2026-12-14 (option b). Today the horizon is per object (T-40): every widening of the readers moves it for all readers who do not manage. Since T-48 joining a group, also a group synced from the sign-in, widens; so in a large group like all staff every first sign-in of a new colleague moves the horizon of everything the group reads, and long-time readers lose the history. Change: each account gets its own horizon per object, the moment it could first read it (through an entry, a group, a link or the tenant); versions older than that stay hidden for that account only, managers and owners see all. Readers who could read before keep their history. Keep what T-40 protects: content removed before a widening never reaches the new readers. Cover T-40, T-48, M7, the sync groups, links, restore and moves, and the agents' read window; set-based like B-14 so it stays fast at 10,000 accounts; migrate the existing per-object horizons without losing protection. Remarks of the team server's review (2026-12-14) apply.

**Decided by the maintainer on 2026-12-14:** whether a later reader through a tenant entry or a link gets the history is a setting per tenant; a choice stored on the entry by its giver (grants.history, share_links) overrides it where present. Resolve both at the event, never at lookup (changing the setting later gives no history back to earlier readers). Only owners and managers may store history=true; on a link the stored choice counts only while its creator still manages. The tenant setting is a deliberate exception (an administrator decides for objects they do not manage): say so in docs/rights.md and log every change in the audit.

**Model** (proposed by the team server, 2026-12-14): store per event in `read_since (account, object, since)` instead of deriving from time stamps of every rights table; write it at the level of the event; look up upward to the first level that does not inherit. A brute-force reference model over random sequences of rights operations is the main test. Without a productive instance with horizons, drop the per-object horizons instead of migrating them; the team wiki import writes no rows.
