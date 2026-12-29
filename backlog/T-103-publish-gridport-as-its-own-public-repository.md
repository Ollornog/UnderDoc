---
type: Task
title: Publish gridport as its own public repository
status: erledigt
id: T-103
milestone: M-17
points: 5
sprint: SA
created: '2026-12-29'
---
# T-103 — Publish gridport as its own public repository

Maintainer decision 2026-12-29: gridport becomes its own public repository (MIT, English with a German translation), its history kept. UnderDoc uses the published module by a pinned version and keeps no copy. Done when: the repository has its first release, UnderDoc builds and tests against it, and /gridport is gone from UnderDoc.

**Done on 2026-12-29:** [Ollornog/gridport](https://github.com/Ollornog/gridport) is public with its history (the three
commits of `gridport/`), its first release [v0.1.0](https://github.com/Ollornog/gridport/releases/tag/v0.1.0), CI,
audit, Dependabot and branch protection. UnderDoc requires `github.com/Ollornog/gridport v0.1.0` (checksum from the
Go checksum database), `gridport/`, `scripts/check-gridport.sh` and their entries are gone, and the tests that read the
LibreOffice workbook read a copy in `internal/sheet/testdata/`.
