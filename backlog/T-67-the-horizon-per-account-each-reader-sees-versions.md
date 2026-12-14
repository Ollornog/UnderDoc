---
type: Task
title: 'The horizon per account: each reader sees versions from when it may read'
status: offen
sprint: S2
id: T-67
milestone: M-30
points: 13
created: '2026-12-14'
---
# T-67 — The horizon per account: each reader sees versions from when it may read

Decided by the maintainer on 2026-12-14 (option b). Today the horizon is per object (T-40): every widening of the readers moves it for all readers who do not manage. Since T-48 joining a group, also a group synced from the sign-in, widens; so in a large group like all staff every first sign-in of a new colleague moves the horizon of everything the group reads, and long-time readers lose the history. Change: each account gets its own horizon per object, the moment it could first read it (through an entry, a group, a link or the tenant); versions older than that stay hidden for that account only, managers and owners see all. Readers who could read before keep their history. Keep what T-40 protects: content removed before a widening never reaches the new readers. Cover T-40, T-48, M7, the sync groups, links, restore and moves, and the agents' read window; set-based like B-14 so it stays fast at 10,000 accounts; migrate the existing per-object horizons without losing protection. Remarks of the team server's review (2026-12-14) apply.
