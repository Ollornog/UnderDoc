---
type: Decision
title: Data exchange, tables in and out as files and a view printed as PDF
status: erledigt
id: ADR-37
tags: [output, tables, rights]
created: '2026-12-14'
---
# ADR-37 — Data exchange: tables in and out as files, and a view printed as PDF

## Context

UnderDoc exchanges data; it is not a backup (decided with the maintainer on 2026-11-21, T-14). People bring tables
from Excel and LibreOffice, and take tables and pages out again: as a file to work on elsewhere, or on paper. Three
things were missing: a table that shows in UnderDoc could only leave as CSV, and only a range of a spreadsheet file; a
page could only be printed by the browser; and a foreign table came in only as a file to look at, never as a table of a
page. The spreadsheet reader became the library gridport (T-13), which was to learn writing before it is published, so
its API changes once.

What may leave and what may come in is a question of rights first: an export must hold only what its reader may read,
and an import must open nothing wider than it was.

## Options

- **Export:** (a) CSV only, the formats of others left to the programs that open it; (b) CSV, XLSX and ODS written by
  UnderDoc; (c) XLSX and ODS converted from CSV by LibreOffice (Gotenberg). (c) loses number formats and costs the Office
  module for every download.
- **Print:** (a) the browser's print with a print style only; (b) a PDF made on the server by Gotenberg's Chromium from
  the page as its reader sees it; (c) a PDF written by Go. (c) means a layout engine of our own.
- **Import:** (a) a spreadsheet stays a file and a data table (T-30) shows it; (b) its sheets become Markdown tables of a
  new page; (c) native lists (M-6), which do not exist yet.

## Decision

**Export (b).** Every table that shows downloads as CSV, XLSX or ODS, written by gridport (`WriteCSV`, `WriteXLSX`,
`WriteODS`):

- a range of a sheet of a spreadsheet file (`GET /api/files/{id}/sheets/export?sheet=&range=&format=`), the visible
  cells only, as `Workbook.Extract` takes them, number formats kept in XLSX;
- a table of a page: a data table (T-30), computed for the reader as the page shows it, all rows, and a Markdown table,
  its cells as text (`GET /api/pages/{id}/blocks/{block}/table?format=&n=`).

An export carries values only: no person, group, role or right, no comment, no hidden sheet, row or column, no
formula. A password of a page (ADR-7) never leaves: a cell that holds one is written as `(password)`. What the reader
may not read is not in the file, as it is not on the page: the export is made by the same code that shows the table.

**Print (a) and (b).** The browser's print stays. With the Office module (Gotenberg), a page also
saves as PDF on the server (`GET /api/pages/{id}/pdf`): the blocks rendered for the reader, as the page shows them,
in one HTML document that names nothing outside itself (no script, no stylesheet, no image from a URL, a Content
Security Policy that forbids loading anything), sent to Gotenberg's Chromium route. Gotenberg runs with JavaScript off
and Chromium allowed only `file:///tmp/` (deploy/compose.yml): a page cannot make the converter fetch an address.
Diagrams drawn by the browser and images show as their name, not as a picture.

**Import (b).** A CSV, TSV, XLSX, XLSM or ODS file the person sends becomes a new page under a collection, folder or
page they may create in (`POST /api/objects/{id}/import-table`): each visible sheet a heading and a Markdown table, the
first row the head, cells as they show in the reader's language, every mark of Markdown in a cell escaped, so nothing of
the file becomes a link, an embedding, a password reference or HTML. The import reads the file (at most 20 MiB) with the
limits of gridport and makes the page in one transaction; a sheet whose table does not fit one block (100,000
characters) is refused with the advice to keep the file and show it as a data table. The new page inherits the rights of its place and has its
importer as owner; nothing of the file (an owner, a protection, a hidden sheet) sets a right. The import takes only a
file of the request, never a file of the store by its ID: a page could be readable by more people than the file. Values
that look like passwords typed as text (T-49) stop the import until the person says they are none: the rule of the
editor on each cell, and on each cell under its head as `head: value`, so a column named Password counts.
Addendum 2026-12-15 (T-14, part 2): as in the editor, the person may also keep them as passwords (`keep=1`): each value
becomes a password of the new page in the same transaction as the page, so no version of its text holds it.

## Consequences

- gridport gets `FromRows`, `Workbook.Extract`, `WriteXLSX` and `WriteODS` before it is published. ODS has no number
  styles yet: a number with a format is written as the text it shows. That is noted in its README.
  Addendum 2026-12-29 (T-82): ODS writes the number styles of OpenDocument, so a number with a format stays a number;
  only a format OpenDocument cannot hold as gridport shows it is still written as its text (gridport README, Writing).
  LibreOffice opens the written files (T-83, `TestWrittenFilesAcceptedByLibreOffice`); before that it refused every ODS
  of gridport, whose mimetype entry carried a data descriptor.
  Addendum 2026-12-29 (T-103): gridport is published as a repository of its own ([Ollornog/gridport](https://github.com/Ollornog/gridport),
  maintainer decision 2026-12-29), with its history, its LibreOffice tools and its acceptance; UnderDoc requires it by
  version (v0.1.0) and keeps no copy.
- The PDF needs the Office module; without it, `GET /api/pages/{id}/pdf` answers 404 and the browser prints.
- Built in steps (T-14): first gridport's writers and the API (export, PDF, import), then the workspace (downloads
  under each table, the menu entries for import and PDF) with its browser tests.
- Native lists (M-6) will export and import through the same writers and the same rule: what the reader reads, values
  only, no rights in, none out.
