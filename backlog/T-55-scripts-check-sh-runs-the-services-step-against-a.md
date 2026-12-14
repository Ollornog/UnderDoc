---
type: Task
title: scripts/check.sh runs the services step against a real gate locally
status: erledigt
sprint: S1
id: T-55
milestone: M-30
points: 1
created: '2026-12-14'
---
# T-55 — scripts/check.sh runs the services step against a real gate locally

A contract error of B-8 (field ids of underdoc.trash.empty) showed only in the CI, because the step with the real gate does not run in scripts/check.sh.
