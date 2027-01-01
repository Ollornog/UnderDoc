---
type: Task
title: A page from a built-in template is German in the German interface
status: erledigt
id: T-203
milestone: M-14
points: 2
created: '2027-01-01'
---
# T-203 — A page from a built-in template is German in the German interface

Probe e): after T-202 the title of a page from a built-in template is German, its content stays English (Date/Present, Agenda, Notes, Decisions, To-dos; BuiltInTemplates in internal/db/templates.go). Done when: the blocks of the built-in templates follow the language of the account at creation (en stays the base, de table), API and MCP keep English where they list templates, tests en+de.
