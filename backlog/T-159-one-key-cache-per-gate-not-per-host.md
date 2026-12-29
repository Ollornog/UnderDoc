---
type: Task
title: One key cache per gate, not per host
status: erledigt
id: T-159
milestone: M-32
points: 2
sprint: S1
created: '2026-12-29'
---
# T-159 — One key cache per gate, not per host

Found in review round 6 of T-117: with many tenants each host keeps its own JWKS cache, N fetches per freshness window. One cache per gate. Load, not a hole.
