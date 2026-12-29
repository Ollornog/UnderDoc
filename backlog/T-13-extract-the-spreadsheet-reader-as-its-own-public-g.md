---
type: Task
title: Extract the spreadsheet reader as its own public Go library (gridport)
status: erledigt
sprint: S5
points: 5
id: T-13
milestone: M-17
created: '2026-11-22'
---
# T-13 — Extract the spreadsheet reader as its own public Go library (gridport)

The reader for xlsx, xlsm, ods, csv and tsv (ADR-31) becomes its own public Go repository, gridport, under the MIT license, and UnderDoc takes it as a dependency.

- Reading now; writing (creating new xlsx, ods and csv files) later in the same repository, together with the data-exchange decision (T-14).
- Editing existing files is not a goal: that stays with Excel or LibreOffice over the share (ADR-30).
- The package depends only on internal/files. The cache, HTML(), anchors and SearchText stay in UnderDoc.
- Extract only after writing is designed, so the public API does not change twice.

Done when gridport is public with its own tests and UnderDoc reads spreadsheets through it.

**Moved to M-17 on 2026-11-24:** this text says to extract only after writing is designed (T-14, M-17), and a new public repository needs the maintainer's yes. M-2 is done without it.

**Done on 2026-12-14 (sprint of that day), as far as the repository goes:** gridport is a module of its own in
`gridport/` (`github.com/Ollornog/gridport`, MIT, standard library only, its own README in English and German, licence,
changelog and tests with the attack cases), and UnderDoc reads spreadsheets through it, `go.mod` replacing the module
with that folder. Writing (`WriteXLSX`, `WriteODS`) comes with T-14 before anything is published. Publishing it as a
repository of its own is the maintainer's decision and not part of this task; the steps of the move are in
the README of gridport. **Published on 2026-12-29 (T-103):** [Ollornog/gridport](https://github.com/Ollornog/gridport).
