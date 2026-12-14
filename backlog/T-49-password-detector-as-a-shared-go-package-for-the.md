---
type: Task
title: Password detector as a shared Go package for the API and MCP write paths
status: erledigt
sprint: S1
id: T-49
milestone: M-30
points: 2
created: '2026-12-14'
---
# T-49 — Password detector as a shared Go package for the API and MCP write paths

T-28 part 3 ported the editor's password rule to Go (internal/transfer looksLikePassword) for notes and summaries of imported files. Move it into a shared package and use it on the API and MCP write paths too.
