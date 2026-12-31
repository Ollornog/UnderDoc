---
type: Bug
title: A file over Samba and an upload into the same folder meet in a deadlock
status: erledigt
id: B-32
milestone: M-30
points: 3
sprint: SA
created: '2026-12-31'
---
# B-32 — A file over Samba and an upload into the same folder meet in a deadlock

Found by the review of wave 1: `ShareNewFile` locks the folder and then takes the counter of the tenant's storage
(migration 021) with the first version of the file; `finishUpload` took the counter as its row in `uploads` went and
locked the folder after. A file over Samba and an upload ending in the same folder at the same moment met in a deadlock
(40P01). The same cycle on the way of a proposal: accepting an attachment took the counter as the proposal went and
locked the page after, while a person writing the page held it and waited for the counter.

Fixed in the order of B-25 and T-198, the object before the counter: an upload ending as a new file locks its folder
before its row goes, and accepting an attachment or a new file locks its page or folder before the proposal goes. A new
version of a file keeps the order of every writer of versions, the counter before the file.
