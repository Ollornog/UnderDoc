# Parts, sections and embedding

<p><b>English</b> · <a href="../i18n/docs/parts.de.md">Deutsch</a></p>

A page is a list of blocks (ADR-19), and anything of it can be embedded elsewhere by its address (ADR-18). ADR-22 adds
what can be reused below a page and how it lives on. Three units can be reused:

| Unit | Address | What it is |
|---|---|---|
| a block | `<page>#b3` | a paragraph, table, list or code block |
| a section | `<page>#b3.section` | the block `b3`, which opens with a heading, and the blocks after it up to the next block that opens with a heading of the same or a higher level; it grows with the original |
| a part | `<page>#b3.t2` | a few words inside a paragraph, a heading, a list item or a table cell of `b3` |

Every part has exactly one home, its block, and so its page: owner and rights are the page's, who wrote it comes from the
versions of the block. Nobody types IDs: marking text gives the part its ID (below).

## A part in the Markdown

A part stays where it is. Two point markers in the Markdown of its block give it an ID local to the block:

```markdown
Error 42: <!-- part t1 -->the disk is full<!-- /part t1 -->. Free some space.
VAT is <!-- part t3 name="vat" -->19 %<!-- /part t3 -->.
```

- The markers are HTML comments, so every Markdown viewer leaves them out, and the export keeps them as they are
  ([export.md](export.md)): an import gives every part its ID back.
- A part with a `name` is a **value** of M-3: the same markers, boundaries and choices, with a name to find it by.
- An opening marker pairs with the first closing marker of the same ID after it **in the same paragraph** (or heading,
  list item, table cell). A marker without its partner, a second opening marker of an ID already taken and a marker in
  code are no part. A paragraph that starts with a marker stays a paragraph, and a heading keeps its anchor.
- Parts may overlap or nest. A part ends when its text is gone. Its ID is never given out again while something still
  embeds it.

## Cutting through formatting

A part may start or end inside bold, italic, strikethrough or the text of a link. Embedded or copied, it is cut out of
the parsed paragraph (goldmark), and formatting open at its edges is closed and opened again:

```markdown
**very <!-- part t2 -->important to all** customers<!-- /part t2 -->      →   **important to all** customers
see [the <!-- part t1 -->manual](/o/7k2m9q4x1c) now<!-- /part t1 -->     →   [manual](/o/7k2m9q4x1c) now
```

The page shows the part exactly as it reads in its paragraph: the HTML of the paragraph is cut between the two markers
and the inline elements open at the edges are closed and opened (`markdown.CutPart`). The Markdown of a part on its own,
for a copy, is written the same way and checked against that HTML; where the formatting cannot be written so (two runs of
the same delimiter that would merge at the edge, such as `*!*0*0*`), it comes as its plain text. A line of the part that
would read as a heading, list or quote on a line of its own is escaped. A table test with many cases and a fuzz test
(`internal/markdown/parts_test.go`) hold this.

## Marking

Marking a stretch of a block (`markdown.MarkPart`) snaps its edges outwards to the edges of **atomic elements**, which a
part never cuts: inline code, an image, an autolink, a wiki link, raw HTML, an inline embedding and the address of a link
(`[text](address)`: the text may be cut, the address not). A part never leaves its paragraph: a selection over two
paragraphs, list items or table cells is refused; for more, embed the block or its section. The markers go where the
paragraph reads exactly as before, inside or outside a run of `**`, `_`, `~~` or `[` next to the edge, whichever keeps it.

| Call | What it does |
|---|---|
| `POST /api/pages/{id}/blocks/{block}/parts {"start", "end", "name"}` | marks the stretch as a part (with a name: a value) and keeps the change as a version; answers the new Markdown, the part, its address `ref`, its `url`, and where its text now lies (`start`, `end`). Only who may change the page. |
| `POST /api/pages/{id}/blocks/{block}/excerpt {"start", "end"}` | the Markdown of the stretch as a **copy**: plain text with formatting closed, without markers, and the address it came `from`. Whoever sees the page. |
| `GET /api/objects/{id}/uses?ref=b3.t2` | where an address is used, place by place: page, title, block, and whether the viewer may change that page; how many more places the viewer may not see. For a block, the uses of its parts and its section count too. |

Offsets are UTF-16 code units of the block's Markdown, as the browser counts them.

## Embedding

- A line `::embed{ref="<page>#b3"}`, `…#b3.section` or `…#b3.t2` on its own embeds a block, a section or a part as a box
  with a link back. A part shows as a paragraph there.
- Inside a paragraph, `:embed{ref="<page>#b3.t2"}` embeds a part in the flow of the text, as a value of M-3 shows. It
  reads as the text around it; where it comes from shows on hover. In code it stays text.
- An embedding is rendered for each viewer each time: live, never wider than the viewer may see (concept: embedding
  bypasses nothing). What cannot be shown says so in place: not to be found, a block or part no longer there, a block that
  opens no section, a loop, nesting deeper than five.
- Every embedding is kept in `refs` with its target (`b3`, `b3.t2`, `b3.section`), so each block shows where it, its
  parts and its section are used (`parts`, `sectionUsedIn` of a block in `/api/doc`), and the list of problems names every
  embedding that does not resolve.
- The markers of a part show in the HTML of its own page as empty `<span data-part-open="t2">` and
  `<span data-part-close="t2">`, so the page can show the boundary of a part; they never travel into an embedding.

## When something in use goes

Deleting a block that something embeds, deleting the text of a part in use (the part ends when its text is gone), or
deleting a page of which something is embedded elsewhere always asks first. The workspace asks before it saves (`POST
/api/pages/{id}/blocks/{block}/lost {"md": …}` or `{"delete": true}` says, without changing anything, what would go and
where it is used), and the server refuses such a change without a way with 409 and the same list. A dialog names each
thing with every place of use and offers three ways, with nothing chosen in advance and nothing deleted before each thing
has its way; with more than one, "The same for all" takes the first choice; "Keep it" gives up, and the block or its text
comes back:

| Way | What happens |
|---|---|
| **Delete everywhere** | It goes (`removed`), and every embedding shows "Removed by … on … from …" in its place, never a quiet gap. **Restore** on the placeholder (for who may change its page) puts it back, blocks with their IDs where they were, a part as a paragraph at the end of its block, and every use shows it again. A page in the trash shows the same placeholder until it is restored. |
| **A copy in every use** | Each embedding in a page the viewer may change becomes plain text in its place, without markers; the version of that block says `copy of <address>`, and a copy an agent writes carries the hint of a change by an agent (T-128); whoever copies, an open hint of what is copied goes along (T-150). Every other page keeps a placeholder, its owner gets a notice, and **Keep a copy here** on it writes the copy there. |
| **New master** | The viewer picks one use in a page they may change. The content moves there in place of its embedding (a part with a new part ID in that block, a block or section as blocks of that page; the rest of a section leaves the old page with it), every other reference in `refs` is rewritten to the new address in the same transaction, and the old address answers with a redirect (`redirects`, `GET /api/redirect?ref=`), also for embeddings written later with it. The owner of that page gets a notice. By an agent the blocks it lands in carry the hint of changes by agents, and an open hint of what moves goes along whoever moves it (T-149, [mcp.md](mcp.md#who-reads-what-an-agent-writes)). |

A block that goes takes its parts and its section with it, one way for all. A whole page has no place inside another, so
its own embeddings get everywhere or copies. The page of a viewer who may not see the source tells them nothing of it.

An agent's copy or new master that would write into documentation in a reviewed place is refused, also where only an
address there would be rewritten, and so is its move of a block embedded there: nothing changes, and the answer says to
ask a person, or to delete everywhere. No
proposal can stand for it, as the original would be gone while the other page waits.

**The owner of a page that embeds it is told** (T-223), in their [inbox](page-kinds.md#the-inbox), never of what they did
themselves; what an agent did for them is not their own doing, so they are told of it, as with replies and mentions:

- **Delete everywhere**, of a block, a part or a whole page, folder or collection (also from a program or the network
  share, where no way is chosen): a notice of the kind `removed` to each owner of a page that embeds what goes. Pages
  that go with it count for nothing.
- **A move** (to another page, or to a new master) rewrites the references also in pages the mover may not change: their
  owners get a notice of the kind `moved`.

The notice names what was deleted (for a move, where it lies now) as an embedding shows it, "Errors · #b2", and who did
it, only where the owner could read it at that moment: for a move that is the page it leaves, not the one it lands in.
The notice of the kind `copy`, where a copy could not be written, follows the same rule. The title is looked up when the notice is shown: once the owner may
no longer read the page, or it is gone for good, the notice names the address alone. Otherwise it says no more than that something their page embeds was deleted or moved. One
unread notice of each kind stands per owner and page; what comes after counts into it ("3 times").
The pages that get a copy or the new master are locked before anything changes, in the order of their IDs, also all of
them at once when a page or a space goes to the trash (T-198): someone writing one of them at that moment waits, or is
waited for, instead of a deadlock. A page that came to embed it meanwhile and is held by someone else is not waited
for: the change answers 409 *try again* and keeps nothing.

- API: `PUT …/blocks/{block} {"md", "ways"}`, `DELETE …/blocks/{block} {"ways"}`, `DELETE /api/objects/{id} {"ways"}`,
  with `ways` keyed by the target (`b3.t2`), the address, or `*` for all: `{"way": "everywhere" | "copies" | "master",
  "master": "<page>#<block>"}`. `POST /api/removed/{id}/restore`, `POST /api/removed/{id}/copy {"page"}`.
- Notices (`notices`, `GET /api/notices`) show in the [inbox](page-kinds.md#the-inbox) of the owner, who marks them
  read by opening them; the dialog says that owners are told.
- The version history notes where a copy came from and where moved text went (`origin` of a version), also for a text
  copied through the clipboard ([below](#where-a-copy-came-from)).
- **Moving a block into another page** (`POST …/blocks/{block}/move {"page", "after"}` or `{"page", "end": true}` for behind its last block, who may change both pages) takes
  its parts and its section along under a new block ID there, and copies of the pictures and attachments it shows under
  new IDs of that page (T-175, [rights.md](rights.md)); every reference is rewritten in the same transaction and
  the old addresses redirect. Both pages are locked in the order of their IDs, so two moves the other way round wait for
  each other; a move that still meets a deadlock answers 409 *try again* and moves nothing (B-33). The pages that embed
  what moves are locked before anything changes (T-183); one that came
  to embed it during the move and is held by someone else at that moment keeps its text, and the redirect leads its
  embedding to the new place. The menu of a block offers it while reading and while editing (**Move to page**,
  then a page of the database): it goes to the end of that page. While editing, the page is saved first and the editor
  opens again on what is left. The menu turns into a search over the pages, each with its place as a second line, that
  finds by name or place: the arrows choose, Enter takes the chosen page (never one that was not chosen), Escape closes
  the menu, and the button beside the field leads back to it.
- **A page in the trash** keeps nothing that moved to a new master when it went: a block goes, a part leaves its block
  with its markers, and the version of the block says where it went. Restoring the page does not bring it a second time.

## In the editor and while reading

- **Marking:** with text marked inside one paragraph, the bar offers **Copy** (plain text with no tie, through the
  excerpt above; over several blocks the Markdown as it stands, without markers), **Embed** (the text becomes a part, or
  stays the one it is, and its address goes to the clipboard) and a field **Name it as a value** with its button (the same,
  with a name). The editor saves first, then the server snaps the edges and writes the markers, and its answer becomes
  the block's text.
- **Pasting** the address of a part into a paragraph embeds it there (`:embed{ref=…}`); alone on a line, any address
  embeds as a block, a section (`#b3.section`) or a part.
- **Markers** of parts are hidden in the editor and atomic: the cursor jumps over them, and a marker cannot go on its own
  while text of its part is left (it is put back). When all text of a part is gone, both markers go, and saving asks what
  happens where the part is used.
- **Boundaries only when needed:** with the cursor in a part, the editor draws a light outline round its text and a
  label, "Used in N places" or "Not used elsewhere", with "Value <name>" in front for a value. While reading, the pointer
  over the text of a part, or a finger on it on a touch screen, shows the same outline and label (`parts.js`, over the
  boxes of the range between the two markers, so parts that cut through formatting or overlap show whole).
- **Values:** `GET /api/values` lists every part with a name in the pages the viewer sees, with its text, its address
  and how many places use it (`uses`, counted in pages the viewer sees).
- **Snippets:** `GET /api/snippets` lists the parts without a name, sections and blocks that pages the viewer sees embed,
  with a short text and the same count. Pages the viewer may not see are neither counted nor named.
- **The Resources tab** (ADR-15) shows both with a database: Values and Snippets list them, and each opens with its page.
  A group with nothing in it does not show; modules can add groups of their own ([modules.md](modules.md#groups-in-resources)).
  Databases and external sources are not built yet (M-4); their made-up groups show only under `/dev/ui` (T-106).
- **The facts panel** of a page names what it embeds in a list of its own, each entry headed by its kind: value, part,
  section, block or whole page (`embeds` of `GET /api/doc/{id}`). Values come first, then the others in the order of
  the blocks; a value is named by its name and the page it lives in. The panel lists what the page links to as well: pages and files by their titles, only those the viewer reads (`links`), and the addresses
  elsewhere as the text has them (`ext`).

## Tables of spreadsheets

A sheet, a range, a defined name or an Excel table of a spreadsheet file is embedded the same way, by an address local
to its file, `<file>#x3`, and a name of one cell inside a paragraph as a value: [tables.md](tables.md#tables-in-pages).

## Diagrams

A fenced block with the language `mermaid` is a diagram (T-3). The server marks it (`figure[data-mermaid]`) and keeps its
text; a value or another part embedded in it with `:embed{ref="…"}` becomes its text, as in a paragraph, so one change
of a value shows in every diagram that uses it. The browser draws it with Mermaid 12, bundled from the lockfile in
`web/mermaid` and served by UnderDoc itself.

- **Under the strict policy.** Mermaid writes inline styles, which the policy of the workspace forbids (no
  `unsafe-inline`), and it reads text anyone may have written. So it draws in a frame of its own,
  `/assets/app/mermaid/frame.html`: sandboxed without an origin of its own (`sandbox allow-scripts`, in the attribute and
  in its own policy), its script only from UnderDoc, inline styles allowed, no inline script, no connection, and only
  UnderDoc may hold it (`frame-ancestors 'self'`). The workspace sends the text of a diagram and gets the SVG back, as XML
  with its own size, and shows it as an image (`img-src data:`), where nothing in it can run. Its script is the one asset
  that may be fetched from no origin (`Cross-Origin-Resource-Policy: cross-origin`); it holds nothing but Mermaid.
- **Strict Mermaid:** `securityLevel: strict`, labels as SVG text, at most 50,000 characters.
- **Layouts:** Mermaid's ELK layout (elkjs, EPL-2.0 or GPL-3.0) is left out, as Mermaid's own tiny build does; a
  diagram that asks for it, or takes it by default, is laid out with dagre.
- A diagram Mermaid cannot read says why and shows its text. The theme of the workspace decides the colours.
- D2, which renders on the server, stays the way back should the frame ever not do.

### Mind maps

A mind map is a diagram too: the block starts with `mindmap`, and the indentation gives the levels. Text in double
brackets, `((…))`, draws the root as a circle. A value or another part stands in a node as in every diagram, on a line of
its own.

````markdown
```mermaid
mindmap
  root((Site network))
    Routers
      :embed{ref="<page>#b1.t1"}
    Switches
      core switch
      access switch
```
````

An icon named with `::icon(…)` shows only if its font is there; UnderDoc loads no icon font, so leave icons out.

## Where a copy came from

A text copied from a page of UnderDoc and pasted into a page notes its origin in the version of the block it lands in
(T-41, ADR-22): `copy of <page>#b3, version 4`, several places separated by `;`. A copy stays a copy: nothing ties it
to its source, the source does not count it as a use, and a change of the source does not reach it.

- **Copying** while reading (the marked text lies in blocks of one page of the database), in the editor (Ctrl+C or
  Ctrl+X) or with **Copy** of the marking bar puts, beside the text, the page and its blocks on the clipboard
  (`application/x-underdoc-origin`, `{page, blocks, text}`). In the editor only blocks as they are saved count; a copy
  from a block with changes not saved yet carries no origin.
- **Pasting** into the editor notes the stretch the text landed in, when the origin's text is the text pasted. Saving
  sends the places with the block the stretch lies in, `PUT …/blocks/{block}` or `POST …/blocks` with
  `{"copied": ["<page>#b3", …]}`.
- **The server** names only blocks of pages the writer sees, that are there, with the number of versions each has now,
  at most 20; anything else is left out, and nothing left is no origin. Text from anywhere else, or an origin beside
  another text, notes nothing.
- **The versions** (`GET /api/pages/{id}/versions`) show an origin with links to the pages the reader sees (`places`,
  each with `ref` and `title`); an address of a page the reader does not see reads "a page you do not see", for every
  origin that names addresses (`copy of`, `moved from`, `moved to`).
