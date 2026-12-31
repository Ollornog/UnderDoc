---
type: Bug
title: A release covers what lay below its object at the decision
status: erledigt
id: B-30
milestone: M-30
points: 3
sprint: SA
created: '2026-12-31'
---
# B-30 — A release covers what lay below its object at the decision

Found by the review of wave 1 of T-133. A release of a folder covered what lay below it when an entry was read
(log_object_under walked the tree of now): a page moved below the released folder after the decision showed its
entries by name, though the one who released never saw it there.

Done when: the objects of a release are kept at its decision (migration 168, a trigger of `log_releases`, the table
`log_release_objects` that the pool only reads and adds to); a page moved in later stays under its pseudonym, one moved
out stays released; `TestReviewAReleaseGrowsWithAMove` passes; mutation red.

Since B-42 (migration 174) the decision keeps of what lies below the object only what lay below it at the request too:
a page moved in or out between the request and the decision is not released.
