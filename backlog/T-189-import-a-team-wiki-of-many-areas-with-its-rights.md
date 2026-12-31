---
type: Task
title: Import a team wiki of many areas with its rights, file stores and web tools in one run
status: erledigt
id: T-189
milestone: M-31
points: 8
sprint: SA
created: '2026-12-31'
---
# T-189 — Import a team wiki of many areas with its rights, file stores and web tools in one run

The import of a Git Markdown wiki (T-28) takes one repository. A team wiki keeps one repository per area (a company area, collections, some archived, and private areas), a file store per area (meta, files, raw data, archive, web tools) and its rights in a file of its own. One run brings all of it: each area as a collection (archived stays archived, a private area is its owner's alone), the rights and groups from the rights file, the stores with notes and summaries, the web tools, and the accounts bound by their lasting gate ID before their first sign-in. A dry run names what comes, what is left out and which links break. Done when: tests with a fixture of several areas, dry run and real run, docs/export.md en/de.
