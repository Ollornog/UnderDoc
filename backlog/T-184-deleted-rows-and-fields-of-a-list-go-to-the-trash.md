---
type: Task
title: Deleted rows and fields of a list go to the trash first
status: erledigt
id: T-184
milestone: M-6
points: 5
sprint: SA
created: '2026-12-30'
---
# T-184 — Deleted rows and fields of a list go to the trash first

Decided by the maintainer on 2026-12-30 (from T-171): deleting a row or a field of a list moves it to a trash of the list instead of taking its history or its values at once. Restore brings the row with every version, the field with its values in every row; the trash empties after a retention (default 30 days, set per instance) or by a person with delete rights. Done when: tests for delete, restore and expiry, the history and the AI hints survive a round trip, docs/lists.md en/de.
