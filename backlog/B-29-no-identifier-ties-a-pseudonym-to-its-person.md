---
type: Bug
title: No identifier ties a pseudonym to its person
status: erledigt
id: B-29
milestone: M-30
points: 2
sprint: SA
created: '2026-12-31'
---
# B-29 — No identifier ties a pseudonym to its person

Found by the review of wave 1 of T-133. An entry the auditor read under a pseudonym could keep the ID of its actor in
its detail: maskOthers masked an ID of digits only at a place of an identifier, and "confirmed by " (the entry "log
kept" of switching reads on) and "groups of " (a lock instead of a lock) were none. And the settings of the log, which
everyone reads, named who confirmed reads with the moment, the moment of that entry.

Done when: an entry under a pseudonym names its actor by none of their identifiers, wherever they stand, IDs of digits
too; `accessConfirmed` and the profile of the log name the account to administrators only, everyone else, the auditor
too, reads the moment and the case; `TestReviewAnIDOfDigitsStaysInADetailUnderAPseudonym` and
`TestReviewLogKeptTiesThePseudonymOfWhoSwitchedReadsOn` pass; mutations red.
