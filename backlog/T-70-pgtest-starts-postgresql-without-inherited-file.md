---
type: Task
title: pgtest starts PostgreSQL without inherited file descriptors
status: erledigt
sprint: S1
id: T-70
milestone: M-30
points: 1
created: '2026-12-14'
---
# T-70 — pgtest starts PostgreSQL without inherited file descriptors

Found in sprint S1 (2026-12-14): a test PostgreSQL started by pgtest (pg_ctl daemonizes) inherited the descriptor of the suite lock; after a test died it held the lock for 35 minutes. Close inherited descriptors or start it in a session of its own, so a dead test leaves nothing held.
