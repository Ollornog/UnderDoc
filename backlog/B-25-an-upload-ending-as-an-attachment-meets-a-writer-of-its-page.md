---
type: Bug
title: An upload ending as an attachment meets a writer of its page in a deadlock
status: erledigt
id: B-25
milestone: M-30
points: 2
sprint: SA
created: '2026-12-31'
---
# B-25 — An upload ending as an attachment meets a writer of its page in a deadlock

Found with T-175 (ud-anhang): `finishUpload` drops the row in `uploads`, which takes the counter of the tenant's storage
(migration 021), and locks the page only after that, to number the attachment. `EditBlock` locks the page first and then
changes the size of a block, which takes the counter. Two writers in parallel transactions, in both orders, met in a
deadlock (40P01). Fixed: the end of an upload locks the page of an attachment before it counts.
