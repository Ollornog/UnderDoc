# The workspace in the browser

`demo.js` draws the workspace, `modules.js` is the register through which the script of a module brings its views, lists, windows and facts (ADR-38, docs/modules.md#a-new-module), `theme.js` sets light or dark before the page shows, `blockdrag.js` drags a block of a page by its handle, `parts.js` shows the boundary of a part while
reading (ADR-22), `timetracking.js` lays the frames of the time tracking over their windows (docs/time-tracking.md), `filenotes.js` shows and changes the notes and the summary of a file (docs/files.md#notes-and-a-summary), `sources.js` sets up sources of outside systems, takes a person's own credential and shows the hits of sources in the
search (docs/connectors.md#in-the-browser), `kinds.js` draws
the kind of a page, its writing rules, the hints of AI changes, and the mode and proposals of reviewed folders (docs/page-kinds.md), `inbox.js` is the inbox in nav1, with the proposals to decide, the AI changes to check and the notices (docs/page-kinds.md#the-inbox), `mentions.js` offers people after `@` in the fields of the comments and in the editor (docs/page-kinds.md#mentions), `diagrams.js` has Mermaid draw
diagrams in a sandboxed frame and shows them as images (docs/parts.md#diagrams), `fields.js` shows and sets the fields
of a page (docs/network-plans.md), `exchange.js` puts the downloads under the tables of a page and imports a foreign
table as a page (docs/export.md#tables-in-and-out-a-page-as-pdf), `tools.js` shows the gallery of the web tools of a
place and starts them in a sandbox (docs/web-tools.md), `phone.js` draws the phone's screens, bar, sheets and plus
(docs/concept.md#workspace, T-105).
All are UnderDoc's own (MIT).
`editor/` holds the web editor, built from `web/editor` (docs/editor.md): its own code is MIT, and `editor/LICENSES.txt`
has the licence of every package bundled into it. `mermaid/` holds the script of that frame, built from `web/mermaid`
with Mermaid and the packages it brings, and `mermaid/LICENSES.txt` their licences.

| Part | From | Licence |
|---|---|---|
| The gear icon in `demo.js` (`settings`) | Lucide 1.25.0 | `licenses/Lucide-LICENSE.txt` (ISC) |
