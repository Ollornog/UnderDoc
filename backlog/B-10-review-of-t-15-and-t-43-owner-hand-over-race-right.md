---
type: Bug
title: 'Review of T-15 and T-43: owner hand-over race, rights lock without timeout, veto list per session,
  veto by spelling'
status: erledigt
sprint: S1
points: 8
id: B-10
milestone: M-5
created: '2026-11-26'
---
# B-10 — Review of T-15 and T-43: owner hand-over race, rights lock without timeout, veto list per session, veto by spelling

Findings from the team server review of T-15 and T-43 (2026-11-24), all medium, nothing high:

- Owner hand-over checks the owner only before taking the lock. Two concurrent hand-overs can leave the wrong owner.
- The rights mutex has no context or timeout.
- The %U veto list may be wrong when several sessions share one connection.
- Can a veto be bypassed by a different spelling (case, Unicode form) or an 8.3 short name?

Each finding needs a test that fails before the fix (mutation).

**Closed on 2026-12-14, point by point:**

- Owner hand-over race: real. The owner is read again under the lock of the rights (`FOR UPDATE`); of two transfers at
  once the second is refused, and the former owner who keeps edit is the one of that moment
  (`TestTwoTransfersOfOwnershipAtOnce`).
- Rights mutex without context or timeout: real. The mutex of the process and the lock of the database give up when the
  context ends or after 30 seconds; the change is refused as busy (`503`) and nothing of it is made
  (`TestAChangeOfRightsWaitsOnlySoLong`, `TestABusyChangeOfRightsSaysSo`).
- %U veto list with several sessions on one connection: real (a terminal server). The list per user is now
  `veto files : S-1-22-1-<uid> = …`, decided per session ([ADR-30](ADR-30-samba-share.md),
  `TestSambaPassageHoldsForEverySessionOfAConnection`, red with the include).
- Veto by another spelling: no gap. Case, the 8.3 name and a decomposed umlaut were probed against real Samba
  (`TestSambaPassageHoldsForEverySpelling`, `TestSambaDomainPassageTellsNoGuessedNames`).

Mutations: 12 red; one equivalent (the SID of the user's own group, whose GID equals the UID). A second check of the
owner's rights under the lock stayed green against its removal and was left out.
