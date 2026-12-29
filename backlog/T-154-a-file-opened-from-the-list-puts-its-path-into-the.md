---
type: Task
title: A file opened from the list puts its path into the address
status: erledigt
id: T-154
milestone: M-15
points: 3
sprint: S1
created: '2026-12-29'
---
# T-154 — A file opened from the list puts its path into the address

Found by ud-fix (older than T-95): a file opened from the list is a pseudo node, never real, so neither openDoc nor syncLayout writes /o/<file>. A reload opens the previous page. Done when: browser test opens a file from the list, reloads and sees the file; mutation red.
