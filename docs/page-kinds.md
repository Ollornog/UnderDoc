# Page kinds and writing rules

<p><b>English</b> · <a href="../i18n/docs/page-kinds.de.md">Deutsch</a></p>

Every page names its kind, and the kind decides who the page is written for (T-20,
[ADR-33](../backlog/ADR-33-ai-documentation-and-human-documentation.md)). Agents may write every kind; their changes to
human documentation stay visible until a person checks them ([Changes by agents](#changes-by-agents)), and in a
[reviewed folder](#reviewed-folders) they wait as proposals. The rules of each
kind are checked at every write, through every door: the web editor, the API, and later the MCP access (T-21) and the
import (T-28). The rules live once, in `internal/pagekind`; the database runs them at write time.

## Kinds

| Audience | Kinds | Rules |
|---|---|---|
| **Structure and records** | `overview`, `register`, `record`, `plan`, `source` | no kind required; the check looks at structure only |
| **Agent documentation and reference** | `reference`, `agent-notes` | short and dense is fine; one fact in one place; every section has a stable heading or part ID |
| **Human documentation** | `how-to`, `explanation`, `tutorial` | style first: an opening sentence for people, numbered steps, the image at its step, one heading per error; values are embedded, never copied |

- The audience follows from the kind. There is no field of its own for it.
- **A page without a kind counts as human documentation**, the stricter side. It gets a warning, never a refusal.
- A board of quick notes has no kind and no rules.
- Kinds are written in English. The settings of a page offer them in three groups, and `PUT /api/pages/<id>/kind`
  `{"kind": "how-to"}` sets one (empty for none). A new page takes `kind` in `POST /api/pages`, or the kind of its
  template: How-to and Runbook are how-tos, Decision an explanation, Meeting notes a record.
- The kind is written as `kind:` in the front matter of an export, as a board of quick notes says `kind: notes`, and an
  import reads it back ([export.md](export.md)).

### Names an import reads

`pagekind.Parse` reads the English names in any case, with spaces, underscores or hyphens (`How-to`, `agent notes`), and
the German names of a team wiki:

| German | Kind |
|---|---|
| `anleitung` | `how-to` |
| `erklärung`, `erklaerung` | `explanation` |
| `tutorial` | `tutorial` |
| `referenz` | `reference` |
| `agentennotizen`, `agent-notizen` | `agent-notes` |
| `übersicht`, `uebersicht` | `overview` |
| `register` | `register` |
| `datensatz` | `record` |
| `plan` | `plan` |
| `quelle` | `source` |

A team wiki that keeps two axes, `type:` and `art:`, comes to one kind through `pagekind.FromTeamWiki`, for the import
(T-28):

| `type:` | `art:` | Kind |
|---|---|---|
| `Register` | any | `register` |
| `Plan` | any | `plan` |
| `Quelle` | any | `source` |
| `Regeln` or `Thema` | `anleitung`, `referenz`, `erklärung`, `tutorial` | the kind the art names |
| `Regeln` | none | `agent-notes`: rules there are conventions and instructions agents follow, which is what agent notes are; people may still edit them |
| `Thema` | none | none, so human documentation with a warning |

Part addresses of such a wiki name a part as `#tN`; UnderDoc addresses it as `#bN.tN`. The import has to rewrite them.

## The check at write time

Every write of a block runs the rules. **Errors block the write**; **warnings come back with the answer**, each with a
code, the block it is in, what is wrong and how to fix it:

```json
{"code": "COPY", "level": "warning", "block": "b3",
 "message": "The value backup.example.com is copied from Network.",
 "fix": "Embed instead of copying: mark the value as a part there and embed it with :embed{ref=…}.",
 "source": "abcdefghjk#b1.t1"}
```

A refused write answers 400 with `error` and `findings`. The answer of every block that was written
(`POST /api/pages/<id>/blocks`, `PUT …/blocks/<block>`) carries the warnings of the whole page in `findings`. The page
shows them folded above its text to whoever may change it.

| Code | Level | Kinds | What it finds |
|---|---|---|---|
| `KIND` | error | all | a kind that is not one, when it is set |
| `FRONT-MATTER` | error | all | a block that starts with front matter (`---`, a key such as `kind:` or `title:`, `---`) |
| `ID` | error | all | a part ID opened twice in one block |
| `KIND-MISSING` | warning | none | a page with text and no kind |
| `START` | warning | how-to, explanation, tutorial | the first thing is not a paragraph of at least three words |
| `STEPS` | warning | how-to | no numbered list anywhere |
| `COPY` | warning | how-to, explanation | an address, e-mail, URL, path or host name that also stands in a reference or a record the writer reads, with its source |
| `IMAGE-LINK` | warning | human documentation | a link to an image (`[plan](plan.png)`) instead of showing it |
| `ERROR-TABLE` | warning | human documentation | a table whose header names errors, with three rows or more |
| `STABLE-HEADINGS` | warning | reference | no headings or parts in a page of several blocks, or a heading twice |
| `EMBED` | warning | all | an embedding that finds nothing for the writer |
| `DESCRIPTION` | warning | all | a description longer than 120 characters |
| `OVERVIEW` | warning | folders | a folder with two pages or more and no page of the kind overview (list of problems only) |
| `FOLDER-SIZE` | warning | folders | more than 25 pages directly in a folder (list of problems only) |
| `PAGE-SIZE` | warning | all | a page of more than 25 KB of text (ADR-34) |
| `LINK` | warning | all | a link to an object of UnderDoc (`/o/<id>`, `underdoc:<id>`) that finds nothing for the writer: "link to nowhere" (ADR-34) |
| `UNLINKED-FILE` | warning | all | a file attached to the page that no block shows or links to: "file nobody links to" (ADR-34) |
| `REF` | warning | all | a reference field that names no page at all, such as a customer without a page: a name alone, or a page that is gone; never one the writer may not read (T-195, [data-pages.md](data-pages.md#reference-fields)) |

**Why so little blocks:** by default nothing waits (ADR-33). A page is written block by block, so a rule over the whole
page (an opening sentence, numbered steps) cannot hold while the first block is written. The heuristics (copied values,
error tables) can be wrong, and a person must never be stopped by a guess. An error is only what is broken for certain
and can always be fixed in the same write: a kind that does not exist, front matter in the text where it means nothing,
and a part ID that is no longer unique.

**Copied values:** values are what changes (addresses, ports with their host, paths, mail, URLs). They are compared
with the references and records the writer may read, so a hidden page never shows through a warning. Where the value
stands inside a part, the source is the part, ready to embed. Links to other pages of UnderDoc do not count.

### Codes of the team wiki

| Team wiki | UnderDoc |
|---|---|
| `ART-FEHLT` | `KIND-MISSING` |
| `ID` | `ID` (a part ID twice; page IDs are made by UnderDoc) |
| `ANFANG` | `START` |
| `EINBETTUNG` | `EMBED` |
| `ABSCHRIFT` | `COPY` |
| `BILD-LINK` | `IMAGE-LINK` |
| `UEBERSICHT` | `OVERVIEW` |
| at most 25 pages in a folder | `FOLDER-SIZE` |

## For people and for agents

- **People** see the description on top as a summary, the kind and side under the title, and the text without front
  matter or IDs.
- **Agents** read the raw page: `GET /api/pages/<id>/raw` answers the page as its Markdown file, with its front matter
  (`id`, `kind`, `title`, `description`, `tags` …) and the marker `<!-- block bN -->` before each block, as an export
  writes it. It needs the right to read the page.

## Changes by agents

Every version of a block records whether an agent wrote it (`block_versions.agent`, migration 034). It is taken from
the sign-in of the request as the gate's client checked it (`account.User.Agent`, ADR-32, ADR-36), by a trigger in the
database, never from anything a client sends. The list of versions marks such a change with `(AI)`.

**On human documentation** (how-to, explanation, tutorial, or no kind):

- Every block an agent changed and nobody checked carries the hint **"Written by AI, not checked"** under its text, for
  everyone who reads the page, with whom the agent works for and when. A block an agent made says "Added by AI", and a
  block an agent took out or moved to another page is listed under the page.
- Further changes of an agent extend the hint: what a person sees in the diff is everything since a person last saw
  the block. A block an agent made and took out again before anyone checked it leaves nothing to check.
- Whoever may change the page opens the change as a **diff** (Review) and either sets **Checked** or **takes it back**:
  the text before comes back, a block an agent made goes, a deleted block comes back where it stood with its ID. A block
  an agent moved away is moved back from where it went, so only Checked is offered for it.
- A check names the change it saw (`{"version": n}`); an older change, the change of another block or one an agent
  followed up meanwhile is refused (409), so a click is never blind. Changes are checked one at a time: there is no
  "check all".
- The page shows **"Checked by … on …"** for its last check, and the log keeps each check and each taking back.
- **When a person edits a block themselves, its hint goes**, since they have just read it.
- **What was deleted everywhere keeps its hints** (T-170): restored, or kept as a copy in place of an embedding, a block
  that nobody had checked asks to be checked again.
- **An agent never checks**, not even on behalf of its person: checking and taking back refuse every request that is
  not a session (the ceiling of the group Agents, ADR-36). An agent also may not change the kind of a page that people
  wrote to a kind of the agent side, which would hide its hints; a page only agents wrote it may class freely.

**On the agent side** (reference, agent notes) the page says once **"Maintained by AI"** and carries no hint per change,
but one: a change written after reading what fewer may read than read the page.

**After reading what fewer may read** (T-38, [mcp.md](mcp.md#who-reads-what-an-agent-writes)): a change of an agent that
read, shortly before, something fewer may read than read the page carries a second mark beside its hint, on every kind of
page, and the page is among the changes to check. It stays until a person checks the block, also when a later change of an
agent comes without it. Each space switches the mark (on by default where more than one person uses the instance).
People may still edit it. Structure pages carry neither.

| Door | What |
|---|---|
| `GET /api/doc/<id>` | `blocks[].ai` (`version`, `by`, `at`, `added`), `removed`, `checked`, `maintainedByAI` |
| `GET /api/pages/<id>/blocks/<block>/change` | the diff: `before`, `now`, `version`; for whoever may change the page |
| `POST /api/pages/<id>/blocks/<block>/check` | `{"version": n}`: Checked |
| `POST /api/pages/<id>/blocks/<block>/takeback` | `{"version": n}`: take back; a block in use needs a way, as a deletion does |
| `GET /api/search?check=ai` | the filter **AI changes to check**: pages with open hints the reader may read, with or without words, and lists with a row or field an agent changed and nobody checked (T-152, [lists.md](lists.md#changes-by-agents)) while their module is on |

**For the import (T-28):** a team wiki keeps its check as `geprüft: <KÜRZEL> <JJJJ-MM-TT>` in the front matter of a
page. `pagekind.ParseChecked` reads it, and `db.MarkPageChecked` gives the mark to every block of the page and ends its
hints. It has no door in the API, and agents may not call it.

The [inbox](#the-inbox) lists these hints for every page the person may change, next to the proposals of [reviewed folders](#reviewed-folders).

## Reviewed folders

A collection, space or folder can be **reviewed** (T-35, M-20, migration 086). There a change of an agent to human
documentation is not saved but **waits as a proposal**, until a person accepts it or takes it back. Readers see the page
as it was, and so do search, exports, embeds and the versions: a proposal is no version.

**The mode.** `objects.reviewed` on a collection, space or folder; it holds for everything below, and nothing below
switches it off. The files a space names (the root of the view Files linked as "files of this space", `space_files`)
hold the mode of the space as well, and an agent may not change which root a reviewed space names. Only who manages
the place switches it, in the browser (`PUT /api/objects/<id>/reviewed`
`{"reviewed": true|false}`): never an agent, a key or an app password, also not on a page or in private notes. Switching it
off applies nothing: what waits keeps waiting. The settings of the space or folder show the switch, and the head of each
page below says **Reviewed** and, if it holds from above, from where.

**Beside who writes here.** A place also says who writes it ([rights.md](rights.md#who-writes-here), T-187): people
only, together or agents only. The two settings are separate. In a place of people only an agent's change is refused
and does not wait as a proposal. In a place of agents only that is also reviewed, an agent's change waits, and a person
accepts or drops it; people do not write there themselves. A switch of either applies nothing to what waits.

**What waits, and what does not.** Of an agent (`account.User.Agent`: OAuth, keys, app passwords, every MCP request):

| Change | In a reviewed place |
|---|---|
| Text of human documentation (how-to, explanation, tutorial, no kind): a block added, changed, deleted or moved within the page; `write` and `replace` | waits as proposals, one per block |
| Title, tags, kind, description, fields, search terms alone (T-124) of such a page; its move to another place; its trash | waits as a proposal of the page |
| A new page of human documentation (`create_page`, `POST /api/pages`, from a template) | waits as a proposal of its place: no object is made, nothing shows in the tree |
| Agent side (reference, agent notes) and structure (overview, register, record, plan, source), folders | changes at once (ADR-33) |
| Making a page of the agent side human documentation | waits (the kind is the proposal) |
| Files: a new file, a new version (also one through the one-time link of MCP `upload_link`), file notes; an attachment of human documentation | waits as a proposal with its bytes (see [proposals of files](#proposals-of-files)) |
| Files: rename, tags, trash, a move within the place | **refused**: a person does it |
| Lists: a field or a row added or changed (T-129) | **refused**; also a list copied in with fields or rows |
| Human documentation moved into the place, or a folder holding some moved in or out; a block or section moved to or from another page (`move` with a block or section) | waits as a proposal of what moves (see [proposals of moves](#proposals-of-moves)) |
| Human documentation (or a folder holding some) brought back from the trash into the place; what was deleted everywhere brought back into such a page, or kept there as a copy | waits as a proposal (see [proposals of moves](#proposals-of-moves)) |
| A folder holding human documentation put into the trash; copy into the place; align, parts, width, template, converting | **refused**: a person does it |
| Comments | free, as everywhere |

**A proposal** lies in its own table (`proposals`), never in `blocks`, `block_versions` or `objects`. It names its
object, what it changes (`op`: block, title, tags, kind, description, fields, move, trash, page; since T-124 also file,
version, attach, notes), for a block the version of the block it was made against (`base`), for the rest what it changes
as it stood then (`was`, migration 123), and whose agent made it. One proposal per object, kind of change, block and
person: a newer one of the same person's agents takes the place of the older under a new ID, so a person never accepts
what they did not see. New pages are the exception: each `create_page` is a proposal of its own. A new block gets the ID it will have and the block it comes after. At most 500 wait per person and
object. Proposals count in the storage of the tenant with their text and value (`tenant_storage`, migration 088): past the limit of the hoster a proposal is refused (`ErrQuota`) and nothing is kept, and taking one back gives its room back.

**Accepting ("Checked") and taking back.** Whoever may change the page (for a new page: create in the place) sees the
proposals in the head of the page (**"n proposals by agents wait"**), opens them as diffs, and accepts or takes back
each one. Accepting replays the change through the normal door **as that person**, with their rights and the checks of
the kind: the version is theirs (origin "proposal of … by an agent, accepted"), the block is checked by them, and a new
page belongs to them. Accepting names the version of the block as shown (`{"version": n}`); if the block changed
meanwhile the proposal says so (`stale`) and accepting the older view is refused (409). A change that fails as it is
made, also one whose request the browser broke off, leaves the proposal waiting as it was (N11). Taking back deletes the
proposal and changes nothing. Only a person in the browser accepts or takes back: agents, keys and app passwords never, also not
their own proposal. A reader who may not change the page sees no proposal. A proposal made, or against a version,
before the horizon of the viewer (T-67) shows them no text (`older`) and only its owner or whoever manages the page
accepts it. Both are logged (`proposal accepted`,
`proposal dropped`), as is switching the mode (`reviewed`).

### Proposals of files

Since T-124 (migration 123) an agent's file waits as a proposal, as text does (until then it was refused: leaving files
free would have let an agent change what a reviewed page shows through its attachments).

- **Where the bytes are.** In the content store the files use, under their hash, as the bytes of any version: the
  proposal names them (`proposals.blob`, with `size`, `name`, `content_type`) and holds them in `blobs`, so the cleaning
  of the store (B-18, `blobRefs`) keeps them while it waits and frees them once it is taken back. They count in the
  storage of the tenant (`tenant_storage`, the trigger of migration 088 extended by 123) and, while they wait, in the
  quota of the root of the files they go into and in the quota of the whole tenant (`UNDERDOC_FILES_QUOTA`), as a
  running upload does: an agent fills a reviewed folder no further than any other (M13). Accepting checks the root
  again; the proposal leaves the count first, so it is not counted twice. No second store, no copy.
- **What waits.** A new file in a folder (`file`, a proposal of the folder; one of the same name becomes a proposal of a
  new `version` of that file), a new version of a file (`version`), an attachment of a page of human documentation
  (`attach`, with the ID it will have, `a<n>`), the notes and summary of a file (`notes`). The upload through MCP's
  one-time link waits the same way: the link answers 202 with `proposed`.
- **Who sees the bytes.** `GET /api/proposals/<id>/content` serves them to whoever may decide the proposal, in the
  browser, never to an agent, and only within their horizon (T-67), sandboxed as any file (`?download=1` as a download).
- **Accepting** makes the file, the version or the attachment as the person, in one transaction with the bytes: a new
  file belongs to them. It is stale (409) where the name was taken meanwhile, the file has a newer version than the one
  the agent saw, the ID of the attachment is taken, the notes changed since, or the folder, the file or the page went to
  the trash meanwhile (N10). Their text goes to the search after the accept, not before.
- **Still refused:** renaming a file, its tags, its trash and a move within the reviewed place, its text read in the
  browser (M14) and a new ID of a table in it (N9; an ID it has reads as anywhere): a person does it.

### Proposals of moves

Since T-124 what an agent moves across the border of a reviewed place waits as a proposal too (until then it was
refused):

- **Into or out of the place.** A page of human documentation moved into a reviewed place, or a folder holding some
  moved in or out (`move`, a proposal of what moves). What moves in lies free until it is accepted, so the agent could
  still change it: the proposal remembers where it lay and a digest of it and everything below it (blocks, versions,
  attachments, file versions and notes, the fields and rows of lists). Anything of that changed since, it is stale, also when the digest is checked
  once more inside the move, with all of it locked. To or from the top of the workspace stays refused.
- **A block or a section between pages** of which one is human documentation of a reviewed place (`blockmove`,
  `section`, a proposal of the page it leaves; through MCP's `move` and the browser's move of a block). It shows the
  text it takes and the page it goes to, and is stale once one of the blocks changed or the place it goes to is gone.
- **Accepting** makes the move through the same door, as the person: they need the rights of the move themselves (to
  delete where it leaves, to create or write where it arrives), else it is refused and keeps waiting.
- **Back from the trash** into a reviewed place, what holds human documentation (`restore`, a proposal of the place,
  naming what comes back). It is stale once it came back meanwhile or was deleted again since the agent proposed it;
  while its place is in the trash too it stays refused. What goes for good, purged, with the trash emptied or as the
  trash expires, takes its proposals of a restore along (T-156).
- **What was deleted everywhere** brought back into human documentation of a reviewed place (`removed`, a proposal of
  the page, showing the blocks, as old as their removal for the horizon), and a copy of it kept there in place of its
  embeddings (proposals of the blocks that embed it, as any change of a block).

**The guard of the database.** Every write of the application checks the mode in Go (`mayDo`, the doors of blocks and
pages). Behind it, constraint triggers on `blocks`, `objects`, `attachments`, `file_versions`, `file_notes`,
`page_secrets`, `page_secret_versions`, `page_secret_readers` and `space_files` refuse at
commit, with SQLSTATE `UD035`, every change an agent's connection would make to human documentation of a reviewed place
(`request_agent()`), so a door that forgets the check refuses as well. A trial that is rolled back (a dry run, the
simulated write a proposal is made from) passes. Switching the mode and the decision of an agent's change take one lock
(`pg_advisory_xact_lock`), so a change decided on a free place never lands after the switch.

**Export and backup** (T-122): every export keeps the mode (`reviewed: true` in `.underdoc.yaml`), and an import
switches it on once its contents are in; the proposals go only through the backup of the command line, and every other
export names those it leaves out ([export.md](export.md#import)).

**Known limits:**

- A reviewed page that embeds a part of a free page shows that part as it is now.
- Boards of notes are not reviewed.
- Proposals check that what they change is still what the agent saw (T-124): a block its version, a kind the text of
  the page, a title, tags, a description, fields and a move the value as it stood (`was`), a new file that its name is
  free, a version the latest version, an attachment its ID, notes their last change, a move into the place what it
  holds, a block that moves its version; else it is `stale` and accepting
  is refused (409). A trash and a new page have nothing to compare. Proposals made before T-124 have no `was` and are
  not checked. A title, tags, a description, fields, search terms and a kind are checked twice: before, and in the
  transaction of the door that makes the change, with the row of the page locked, so a change a person commits in the
  moment between is not set over blindly (N8 of review round 8); the proposal is then stale and back.
- Files saved over the Samba share (ADR-30, T-125) come in as the person who saved them, since people use the share:
  a reviewed place takes them at once. A service account is an agent wherever it writes, so in a reviewed place its
  changes over SMB are refused, not proposed: a save, a rename, a move and a deletion go back on disk, a new file or
  folder stays there without becoming an object ([samba.md](samba.md#the-working-copy)). That holds for a move across
  the border too, which an agent elsewhere proposes (T-124): no change over SMB is kept as a proposal.
- Agents reach no password of a page at all; the guard of the database also holds `page_secrets` and their versions and
  readers.
- A proposal of a restore shows only to whoever may bring it back themselves (its owner, or who deleted it), as the
  trash does; another who may create in the place neither sees nor counts it.
- UnderDoc's own backup carries no proposal of a file (its bytes are in no file of the backup), and none of a block or
  section moved between pages, a restore from the trash or what was deleted everywhere (they name blocks, removals and
  objects of the trash by what a restore gives anew): `underdoc export` warns of each one it leaves out, per page or per
  object of the view Files, and a restore skips and names one it finds. A move into a reviewed place goes through it
  with what it saw, so it comes back stale where its page changed or got new IDs, never unchecked.

| Door | What |
|---|---|
| `GET /api/doc/<id>` | `review`: `here`, `held`, `from`, `fromTitle`, `maySet`, `proposals[]` (`id`, `op`, `block`, `body`, `deleted`, `new`, `after`, `now`, `version`, `stale`, `value`, `current`, `page`, `file` (`name`, `type`, `size`, `attachment`, `url`), `by`, `at`, `wider`, `older`) |
| `GET /api/objects/<id>/reviewed` | the same `review`, for any object |
| `PUT /api/objects/<id>/reviewed` | `{"reviewed": bool}`: who manages the place, in the browser |
| `GET /api/objects/<id>/proposals` | the proposals the viewer may decide |
| `POST /api/proposals/<id>/accept` | `{"version": n, "ways": {…}}`: accept as the person; `ways` settle the uses of what it takes away, as a deletion does |
| `POST /api/proposals/<id>/drop` | take it back |
| `GET /api/proposals/<id>/content` | the bytes of a proposed file, for whoever may decide it, in the browser (T-124) |
| any write of an agent | `202 {"proposed": [ids], "message"}` instead of the change; MCP answers "Proposed, not saved: …" |

The [inbox](#the-inbox) lists them for every place the person may decide; `db.Proposals` decides for one object what the
viewer may see, and `AcceptProposal`/`DropProposal` are the only ways to end a proposal besides the deletion of its
object.

## The inbox

**Inbox** in nav1 (T-97, T-36) is what waits for the person, its count at the entry: the proposals of agents to decide,
the changes of agents to check and the unread notices. It has three sections, newest first:

- **Proposals**: the proposals in [reviewed folders](#reviewed-folders) of the objects the person may change (a new
  page: of the places they may create in), with the place, whom the agent works for, and whether it is `older` than
  the [horizon](rights.md) of the person or `stale`. Its text shows only on its page, with Checked and Take back; a
  proposal of a file (a new file, a version, notes; T-124) opens the proposals of its file or folder at once, as those
  have no page.
- **To check**: the open [hints of AI changes](#changes-by-agents) on pages the person may change, one entry per
  block: human documentation, or a page of agents marked as written after reading narrower content (T-38). A
  [list](lists.md#changes-by-agents) the person may change with a hint on a row or field is one entry, while the module
  Lists is on (T-169).
- **Notices**: what was told to the person (a page moved into theirs, something embedded
  [deleted or moved](parts.md#when-something-in-use-goes), a [reply](#replies) to their comment), only of pages they
  still see. Opening one marks it read.

Each entry opens its page; the decision happens there, as always. The workspace reads the list when it starts, every
minute after, and after the person checks, takes back, accepts or drops something or opens a notice. The inbox is the
person's own: only in their browser session, never for an agent, a key or an app password (403, `GET /api/notices` as
well), and it names only what the person may read and change. It belongs to the documents: with Documents off for the
tenant its paths answer 404 and nav1 shows no entry. Each list shows at most 200 entries; the counts say how many there
are.

| Door | What |
|---|---|
| `GET /api/inbox` | `{"notices", "toCheck", "proposals", "counts": {"notices", "unread", "toCheck", "proposals"}}` |
| `POST /api/inbox/notices/<id>/read` | marks a notice of the person read |

A notice is `{"id", "kind", "page", "ref", "text", "by", "title", "agent", "at", "read"}`: `text` says it in words,
`by` and `title` name who and which page, and `agent` says that an agent wrote what it is about, for `by`. A notice of
something [deleted or moved](parts.md#when-something-in-use-goes) has `source`, the title of the page it was in or lies in
now, and lacks `ref`, `by` and `source` for who could not read it. The notice of a copy that could not be written
(`copy`) lacks `ref` and `by` for them the same way.

## Replies

A reply to a comment (T-216) tells everyone who wrote in that thread: the author of the first comment and those who
answered before, on a page or a file. Nobody is told of their own reply. What an agent writes for a person is not that
person's own answer, so they are told too, as "an agent for …".

Only those who may read the page at that moment are told, each judged as the person, whatever their agents may do.
A notice holds no title and no text, and it shows only while the page does: who loses the reading sees neither the
notice nor its count, and while the page is in the trash nobody does (it shows again once restored).

While a notice is unread, a further reply on the same page counts into it: one line in the inbox, with the number
("3 times"), the time and the writer of the last one. A flood of comments stays one line and pushes nothing else out.
Replies and mentions are counted apart, so a person has at most one unread line of each per page. The number counts what
was told since the notice was last read and never goes down: a notice that stands for one reply goes with that reply, one
that stands for more stays, as which others it stands for is not kept.

## Mentions

`@login` in a comment or in the text of a page (T-217) tells that person in their inbox. A login that holds signs other
than letters, digits, `.`, `_`, `+` and `-` (or an address) is written as `@"login"`. Only running text mentions: not
code or the line that opens a code block, not HTML, its comments or what stands in `<code>` and `<pre>`, not the address
of a link, an address of mail or a path, and not a formula (`$…$`, `$$…$$`). A login two accounts share mentions nobody.

One text tells at most 50 names; who writes in the browser hears that the others are not told.

Typing `@` in a comment field of a page or in the editor offers people to choose by arrows and Enter. Offered are only
those of the tenant who may read that page; the one writing, locked accounts and service accounts are not offered. Only
a person in the browser who may comment or write there can ask. A name typed by hand of someone who cannot read is said
to the writer ("… cannot read this"), and nothing of it is kept. A comment on a file, which the API takes, mentions the
same way.

A mention gives no right. Only those who may read at that moment are told. Saving again or changing other words tells
nobody twice; a name cut out in one save and pasted in another, after its notice was read, can tell once more. The
notice holds no title and no text, and it shows only while its page or file does. Taking the name out again removes the
notice as long as nobody has read it and it stands for that mention alone, so a half-typed name saved on the way leaves
nothing. Unread mentions of one person on one page are one line, counted as replies are. A reply that names someone of
its thread tells them once, as a mention. Text that is brought in (imports, pages from a template, copies, removed
content restored, changes taken back) tells nobody.

Agents may mention, by the API or by MCP: what they may write follows their rights and their mode, and a mention opens
nothing. The notice then says "an agent for …", and the agent's own person is told too. A change that waits in a
reviewed place tells on acceptance, in the name of who accepted it. An agent has no list of people to choose from and
cannot ask whom a text mentions. The answer to its write says only how many of the names it newly wrote were notified
("1 of 2 notified"), and no name. A write that newly names a single person does show whether that one was notified. A
name nobody has counts like one of somebody who may not read. The same holds for any caller that is not a person's
browser session.

| Door | What |
|---|---|
| `GET /api/objects/<id>/mentionable?q=` | browser only: up to 8 people to choose: `login`, `name`, `insert` |
| `POST /api/objects/<id>/mentions` | browser only: `{"text": …}`: `mentioned` and `cannotRead`, by name; `more` past 50 names |
| `POST` and `PATCH` of a comment | browser: `mentioned`, `cannotRead`, `more`; else `notified`: `told`, `of` |
| `POST` and `PUT` of a block | other than the browser: `notified`: `told`, `of` |
| MCP `write`, `replace`, `create_page` | a line "Mentions: k of n notified." |

## Favorites

A star marks a collection, a folder, a page or a file as a favorite (T-219): in the head of the document (on a phone in
its menu ⋯) and in the menu of an entry. The favorites stand at the top of nav2, and the view **Favorites** in nav1 lists
them all. They belong to the account and follow it from browser to browser; at most 500.

A favorite gives no right. One the account may not read any more, or that lies in the trash, is not shown, and it returns
when the reading returns. No other account sees them, administrators included. At the limit, setting one more of one's
own first removes those no longer shown, as nobody could take them off by hand.

A program with a key of the account, an agent, may read them, and set and remove them: it changes no content and no
right, and what it may read is decided as for everything else. An agent whose person keeps it to **read** (profile, what
your agents may do) sets and removes none (`403`): reading only means reading only. Setting one is not written into the
log. The list **Recent** is closed to agents altogether
([log-and-co-determination.md](log-and-co-determination.md#recently-viewed)).

| Door | What |
|---|---|
| `GET /api/favorites` | `id`, `title`, `kind`, `area` of each |
| `PUT /api/favorites/<id>` | marks; `404` for what cannot be read, is in the trash or is not there |
| `DELETE /api/favorites/<id>` | takes the mark off; `204` also without one |

## The list of problems

**Problems** in the workspace lists, next to what does not resolve, every page and folder the viewer sees that breaks a
rule of its kind (`GET /api/problems`, `rules`). It checks at most 2000 pages and folders and reads at most 5000 blocks
of references and records for copied values; `more` says when there was more.
