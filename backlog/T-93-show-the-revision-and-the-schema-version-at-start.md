---
type: Task
title: Show the revision and the schema version at start and in /healthz
status: erledigt
id: T-93
milestone: M-30
points: 1
sprint: S1
created: '2026-12-15'
---
# T-93 — Show the revision and the schema version at start and in /healthz

On a test system the dev slot kept running a binary from three weeks before while the image and the health check looked current; the database stayed at migration 044. The start log only says "start version 0.1.0". Log the VCS revision (debug.ReadBuildInfo) and the highest applied migration at start, and show both in /healthz (no secrets, no paths), so an old binary or an unmigrated database shows from outside. Test: /healthz carries the revision and the schema version.
