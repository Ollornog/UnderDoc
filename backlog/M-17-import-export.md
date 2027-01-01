---
id: M-17
type: Milestone
title: Import, export and save as
status: offen
sprint: S5
rest_points: 0
rank: 13
blocked_by: [M-2]
tags: [output]
created: 2026-11-06
---

Documents come in and go out one at a time, from the web. Data exports and the API stay in M-7.

**Done when this is true:**

- Folders of Markdown, Word and HTML files can be imported, keeping the structure, images and internal links.
- Other formats, such as exports from OneNote or Confluence, only after their real export format has been checked.
- A document or folder can be exported as Markdown, PDF or Word.
- Save as creates a copy in another place, or a template.
- An export says which embedded data it froze, and passwords never leave (ADR-7).

**State 2027-01-02:** open is the acceptance of written XLSX and ODS files (T-83).

Waits for the maintainer: Word import and export, exports from OneNote or Confluence.
