---
type: Bug
title: 'Review of the B-8 and T-40 fixes: a move decides on a target chain that moved meanwhile'
status: erledigt
id: B-12
milestone: M-30
points: 5
created: '2026-12-14'
---
# B-12 — Review of the B-8 and T-40 fixes: a move decides on a target chain that moved meanwhile

Follow-up review by the team server of faa7d26 and 47534a7 (2026-12-14). Medium M6: moveOnce decides everything about the target before lockMoves (mayDo create on the target, the chain to the top with top.Private and so intoPrivate, agentNoWider of the parent) and does not check it again in the transaction; only o.Parent is read again. A move of an ancestor of the target in the meantime goes unnoticed: a page of one person lands in the private notes of another without ErrForeignBelow, endShares does not run and its grants and links stay, so what the owner later creates below inherits them; the other way round an agent gets around agentNoWider. Decision: after lockMoves read the ancestor ids of the target again in the transaction and compare them with the chain checked before; on a difference errMovedMeanwhile and decide again. Test like TestAMoveDecidesOnThePlaceItLocked with a held move of an ancestor of the target, both directions (into private notes, out of them for an agent). Low N10: a stale reorder becomes a move back to the old place after errMovedMeanwhile; if the first attempt was a reorder, answer ErrMovedAway (409) instead of retrying. Low N11 (docs only): the blob check of path 11 counts the version current at the last read; say in the text that it helps against exact copies and is no lock.
