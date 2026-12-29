---
type: Task
title: Module interface for document types and views
status: erledigt
id: T-94
milestone: M-14
points: 8
sprint: SA
created: '2026-12-29'
---
# T-94 — Module interface for document types and views

One register for a kind of object, its navigation view, its section of facts, its search source and its routes (ADR-25, ADR-14), in the backend and as a hook in the web. A new kind no longer edits objects_kind_check, web.go or demo.js beyond its own registration. Write ADR-38 first. Done when: a test module adds a kind and a view without touching the core; switched off it has no route and no entry.
