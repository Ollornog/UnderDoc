---
type: Bug
title: The state of the workspace takes seconds with many collections
status: erledigt
id: B-44
milestone: M-14
points: 5
created: '2027-01-01'
---
# B-44 — The state of the workspace takes seconds with many collections

On a large imported wiki GET /api/state takes seconds on every load. databaseNode fetches role, children and
kinds/modules per node, recursively (N+1). Done when: the tree comes from a bounded number of queries independent of
the number of nodes, rights unchanged (a test counts the queries or bounds them), a benchmark on a fixture of that size,
docs.

Done: 22 queries instead of 1639 on the fixture, 0.72 s instead of 0.89 s on a developer machine; the rest is
`object_role`. Deciding the roles of many objects in one pass is a later point only if a larger installation stays
above 1 s.
