---
type: Task
title: Login without the rights lock and a concurrent rights change can leave a reader without a read_since
  row
status: offen
sprint: S1
id: T-85
milestone: M-30
points: 3
created: '2026-12-15'
---
# T-85 — Login without the rights lock and a concurrent rights change can leave a reader without a read_since row

The new reader then sees the whole history. Known limit, documented; close it (G14, from T-67).
