---
type: Bug
title: A cancelled request fills the log with errors
status: erledigt
id: B-45
milestone: M-14
points: 1
created: '2027-01-01'
---
# B-45 — A cancelled request fills the log with errors

Probe e): when the browser cancels GET /api/state (reload), the server logs ERROR 'role/children/modules/hidden modules failed: context canceled' for every remaining node plus 'archive check failed' — 3 cancels gave 503 ERROR lines. Done when: a cancelled request stops the walk and logs at most one line below ERROR, other errors stay ERROR, a test.
