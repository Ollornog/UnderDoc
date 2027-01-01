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

Probe e) on the team server import (42 collections, 115 folders, 578 pages; the account sees 15): GET /api/state takes 5.3–5.9 s on every load. databaseNode fetches role, children and kinds/modules per node, recursively (N+1). Done when: the tree comes from a bounded number of queries independent of the number of nodes, rights unchanged (a test counts the queries or bounds them), a benchmark on a fixture of that size shows well under 1 s, docs.
