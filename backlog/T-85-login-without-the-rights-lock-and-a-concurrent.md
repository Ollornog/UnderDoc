---
type: Task
title: Login without the rights lock and a concurrent rights change can leave a reader without a read_since
  row
status: erledigt
sprint: S1
id: T-85
milestone: M-30
points: 3
created: '2026-12-15'
---
# T-85 — Login without the rights lock and a concurrent rights change can leave a reader without a read_since row

The new reader then sees the whole history. Known limit, documented; close it (G14, from T-67).

## Decision (2026-12-29)

Options: (A) the sign-in waits for the lock of the rights where its groups change; (B) it never waits, marks its
account unsettled and is settled later; (C) a short wait, then B. **B was chosen:** A would block a sign-in for as long
as a large change of rights runs (seconds at 10,000 accounts) and hold a connection of the pool the change needs, against
the rule of T-48 that a sign-in never waits and never fails as busy; C only shortens that. Marking only ever narrows,
for a moment, and nothing waits.

Built: a sign-in that finds the lock taken settles what it sees and marks the account (migration 069: when, and its
groups of the sign-in, service account and new as before the first such sign-in). While marked, the account and whoever
took one of its links see no versions from before now (`read_since_of`); owners and managers see all. The next sign-in
with the lock free, or the hourly job of the trash (`SettleSignIns`), settles it from the state kept to what holds then,
with the moment of settling; the door does not keep an unsettled account in memory. Found beside it and closed the same
way: taking a link and an unlock take the lock of the rights, Remove from my groups settles a leave. A move and a restore
from the trash wait through the way up they hold. [docs/rights.md](../docs/rights.md#known-limits).
