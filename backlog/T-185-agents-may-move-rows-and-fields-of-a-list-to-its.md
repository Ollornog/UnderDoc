---
type: Task
title: Agents may move rows and fields of a list to its trash and reorder fields, deniable per place
status: erledigt
id: T-185
milestone: M-6
points: 5
sprint: SA
created: '2026-12-30'
---
# T-185 — Agents may move rows and fields of a list to its trash and reorder fields, deniable per place

Decided by the maintainer on 2026-12-30 (from T-171), after the trash of rows and fields: an agent may reorder fields and move rows and fields to the trash, with the AI hint (Deleted by AI, not checked; Take back restores). Both are rights like any other, so a deny on the group Agents on the list or a folder above turns them off (docs/rights.md, the Agents ceiling); emptying the trash stays with a person. Done when: tests for allowed, denied by the Agents group and Take back, the MCP tool change_list and the API, docs/lists.md en/de.

Taken in on 2026-12-31 (5 SP, from 3): taking back a row or a field an agent added puts it into the trash instead of
deleting it for good (found by T-184), and door tests for web tools and page secrets in a place of agents only and of
people only (from T-187).
