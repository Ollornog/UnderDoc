---
type: Task
title: Both sides of the chain hash leave out the time together
status: erledigt
id: T-161
milestone: M-31
points: 1
sprint: S1
created: '2026-12-29'
---
# T-161 — Both sides of the chain hash leave out the time together

Found with T-134 (ud-rechte): the time goes into the hash in SQL and in Go; a mutation that drops it on both sides at once was not tried. Try it and close what it shows.
