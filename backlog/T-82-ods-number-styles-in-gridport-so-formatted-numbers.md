---
type: Task
title: ODS number styles in gridport so formatted numbers stay numbers
status: erledigt
sprint: S3
id: T-82
milestone: M-17
points: 3
created: '2026-12-15'
---
# T-82 — ODS number styles in gridport so formatted numbers stay numbers

Found in T-14 (G11).

**Done on 2026-12-29:** `WriteODS` writes number styles of OpenDocument (gridport `odsstyle.go`); LibreOffice opens
the written files with each formatted number as a number with its value (`TestWrittenFilesAcceptedByLibreOffice`,
T-83). What OpenDocument cannot hold as gridport shows it stays text, listed in gridport/README.md (Writing).
