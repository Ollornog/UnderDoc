---
type: Task
title: Repair live orphans left by deletions before B-13
status: erledigt
sprint: S1
id: T-52
milestone: M-30
points: 3
created: '2026-12-14'
---
# T-52 — Repair live orphans left by deletions before B-13

B-13 stops new orphans and the trash expiry now reports them. Existing live orphans under deleted folders need a repair: put each into the trash with deleted_by of the parent's deletion and deleted_at = now() (not the parent's date, or its retention would end before the owner ever saw it), and log it. A command and an admin button per tenant, optionally once in a migration.
