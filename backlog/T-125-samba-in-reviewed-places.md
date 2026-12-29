---
type: Task
title: Samba in reviewed places
status: erledigt
id: T-125
milestone: M-20
points: 3
sprint: SA
created: '2026-12-29'
---
# T-125 — Samba in reviewed places

Found with T-35: the Samba sync writes into a folder without the review mode. Settle and build: Samba is used by people, not agents, so its writes go through as a person's; a service account syncing for an agent is refused in a reviewed place. Done when: a test shows both, and docs/page-kinds.md names it.
