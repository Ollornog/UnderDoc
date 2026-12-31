---
type: Task
title: A purged object takes its restore proposal along
status: erledigt
id: T-156
milestone: M-20
points: 1
sprint: SA
created: '2026-12-29'
---
# T-156 — A purged object takes its restore proposal along

Found with T-124 (ud-vorschlag): when a trashed object is purged for good, its restore proposal stays as a stale entry until someone takes it back. The purge removes it. Done when: test; mutation red.
