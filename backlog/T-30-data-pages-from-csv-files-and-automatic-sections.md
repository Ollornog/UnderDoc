---
type: Task
title: Data pages from CSV files and automatic sections
status: erledigt
sprint: S3
points: 8
id: T-30
milestone: M-31
created: '2026-11-23'
---
# T-30 — Data pages from CSV files and automatic sections

A CSV file in the files of a space shows as a table on a page (ADR-27), at most 20 rows over MCP; an export from outside replaces the file in place, by a service account limited to that file (ADR-35). Automatic sections are computed on display and never stored or exported: cases per customer and per person, pages linking here, embedded in, pages of a folder no overview links yet, a page per tag.

**Done 2026-12-14** ([docs/data-pages.md](../docs/data-pages.md)): data tables as `data` blocks (filter, columns, joined files; the format of the team wiki's data pages, kept word for word for T-28), automatic sections computed for the reader (records and links here, embedded in, embedded content, on overviews the pages not linked yet and pages per tag), MCP counts and shows them, an export replaces the CSV in place. Not here: network plans, ideas and projects tables of the team wiki (no backlog item yet).
