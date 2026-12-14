---
type: Task
title: Show and edit notes and summaries of files
status: erledigt
sprint: S2
id: T-59
milestone: M-31
points: 5
created: '2026-12-14'
---
# T-59 — Show and edit notes and summaries of files

T-28 imports notes and summaries of files (with the SHA of the version and the AI mark) into the origin record only. Show and edit them in UnderDoc with the secret check and a stale mark when the file changed.

**Built on 2026-12-14** ([docs/files.md](../docs/files.md#notes-and-a-summary), migration 064): notes and summary in
their own table for every file (not only imported ones), shown in the window of a file with the marks *Written by AI* and
*For an older version*, changed by whoever may edit the file (browser, `PUT /api/files/<id>/notes`, MCP `file_notes` and
`set_file_notes`). The AI mark is the writer's (agents set it, a person's change drops it), every change meets the
password rule on the server, a field of the import that looks like a password stays in the record only. The export of
the wiki writes changes back into `meta.json`, the backup carries them. Mutations: 20 of 21 red, one equivalent outside
a race.
