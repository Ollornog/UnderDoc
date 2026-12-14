---
type: Task
title: OpenSearch in the Compose file locks its memory as the ulimit intends
status: erledigt
sprint: S1
id: T-74
milestone: M-30
points: 1
created: '2026-12-14'
---
# T-74 — OpenSearch in the Compose file locks its memory as the ulimit intends

deploy/compose.yml gives OpenSearch ulimit memlock but no bootstrap.memory_lock=true, so the limit locks nothing and the heap can be swapped out in production. Set it, or drop the ulimit and say why; check the effect on a host with little memory first.
