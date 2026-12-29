---
type: Bug
title: The store sweep deletes the files of web tools
status: erledigt
id: B-18
milestone: M-31
points: 2
sprint: SA
created: '2026-12-29'
---
# B-18 — The store sweep deletes the files of web tools

Found by ud-notiz while preparing T-89: the files of web tools (T-60) are not counted in blobs, so the daily sweep of the content store (keepFiles, 24 h grace) deletes them, and CollectBlobs can take them along when a file of the same content is deleted. Lost files come back only from a backup. Done when: the sweep and CollectBlobs keep every blob a version of a web tool names, a test turns red without the fix, and a check names blobs that rows name but the store lacks.
