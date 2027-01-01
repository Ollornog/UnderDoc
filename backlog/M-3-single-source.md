---
id: M-3
type: Milestone
title: "Single source: values, snippets, embedding"
status: erledigt
sprint: SA
rest_points: 0
rank: 7
tags: [spot, mermaid]
created: 2026-11-06
---

One change appears everywhere. Everything is still maintained as files.

**Done when this is true:**

- Values, which are named parts of a page (ADR-22), and named Excel cells render inline.
- Snippets, which are blocks, sections or parts of a page (ADR-22), can be embedded on any number of pages.
- Blocks of a page are embedded by ID since M-28. Here, pasting a block as a copy joins that, with new IDs and no tie to the source.
- Marking text offers copy or embed, for a block, a section or a part inside a paragraph, and a part may cut through
  formatting (ADR-22).
- Boundaries of parts, sections and values show on hover and with the cursor inside (ADR-22).
- Deleting something in use offers delete everywhere, a copy for every use, or a new master picked from the list, with
  nothing chosen in advance; moving rewrites every reference and keeps a redirect (ADR-22).
- Excel tables can be embedded in pages.
- Mermaid diagrams render, also with values and snippets inside.
- Every object shows where it is used, and a list names all broken references.
- Adds the Resources tab with values and snippets (ADR-15).
- The facts panel adds the values, snippets and tables a document uses.

**State 2026-11-17:** parts, sections and values in the Markdown, their addresses, embedding them (also inside a
paragraph), cutting through formatting, marking and copying through the API, where each is used and broken references
are built ([docs/parts.md](../docs/parts.md)). Next: the three ways of deleting, moving with redirects, the boundaries
and marking in the editor and in reading, the Resources tab. **Later the same day:** the three ways of deleting with the
placeholder, restoring, copies, new master, redirects and notices; marking, copying and embedding from the editor, the
boundaries in the editor and while reading, values by name. Open: the Resources tab of the workspace with real values and
snippets (it is still a mock-up of the first build), Excel tables in pages, Mermaid (T-3), the facts panel.

**State 2026-11-19:** the Resources tab with real values and snippets (with how often each is used), the facts panel
with what a page embeds, moving a block to another page from its menu while reading and editing, and the fix of a part
that came back twice when a page left the trash after its part got a new master. Open: Excel tables in pages (with M-2),
Mermaid (T-3), the origin of a text copied through the clipboard in the version of the block it is pasted into, and
"every object shows where it is used" for files and tables once they can be embedded.

**Settled on 2026-11-20:** [ADR-31](ADR-31-spreadsheets-as-tables.md) says how a table of a spreadsheet is embedded: a
sheet, a range, a defined name or an Excel table gets an ID local to its file (`<file>#x3`), kept by UnderDoc with what it
points at; `::embed{ref=…}` embeds it as a block, a name of one cell inline as a value; a new version of the file is
followed by names, and a range by its first row, with a notice where it cannot be followed, never quietly wrong. The
file and its tables show where they are used.

**Built on 2026-11-20 (ADR-31, [docs/tables.md](../docs/tables.md#tables-in-pages)):** Excel tables in pages: sheets,
ranges, defined names and Excel tables with IDs local to their file, embedded as blocks, a name of one cell inline as a
value, followed through new versions with a notice where they cannot be, rights and read links as for the file, where
each is used for files and tables, and the problems. Open: choosing a table in the workspace (the table view), Mermaid
(T-3), the origin of a text copied through the clipboard.
Choosing a table in the workspace built the same day (the table view of a file: a marked range, a sheet, a name or an
Excel table, Embed). Open in M-3: Mermaid (T-3), the origin of a text copied through the clipboard.

**Built on 2026-11-24 (T-3, [docs/parts.md](../docs/parts.md#diagrams)):** Mermaid diagrams render under the production
policy, also with values and parts inside: Mermaid draws in a sandboxed frame, the workspace shows the result as an image.
Open in M-3: the origin of a text copied through the clipboard (T-41).

**Built on 2026-11-24 (T-41, [docs/parts.md](../docs/parts.md#where-a-copy-came-from)):** a text copied through the
clipboard notes where it came from in the version of the block it lands in, and stays a copy. Nothing is left to build
in M-3; open is the maintainer's acceptance.

**Closed on 2027-01-02:** the criteria on `_values.yaml` and `_snippets/` were reworded, because the parts of ADR-22
replaced those files.
