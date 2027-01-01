# Export and import

<p><b>English</b> · <a href="../i18n/docs/export.de.md">Deutsch</a></p>

Pages live in the database as blocks (ADR-19), and Markdown stays the way in and out. `underdoc export` writes every
collection as normal files at any time (ADR-13, the way out), and `underdoc import` reads such files, or any folder of
Markdown files like the folder source, into a new collection.

```bash
export UNDERDOC_DATABASE_URL=postgres://underdoc_app@db/underdoc       # the two roles: docs/secrets.md
export UNDERDOC_MIGRATE_DATABASE_URL=postgres://underdoc@db/underdoc

underdoc export ./backup                               # a new or empty directory, nothing is overwritten
underdoc import --owner anna ./backup/Team "Team"      # a new collection owned by the account with the login anna
underdoc import --archived --owner anna ./old "Old"    # the same, archived (docs/rights.md#archived-spaces)
underdoc import --backup --owner anna ./backup         # the whole export back: groups, owners, private notes, files
```

An import of at least 500 objects brings the statistics of the database up to date after its commit (`ANALYZE`, T-80):
without them the recursive queries of the rights take the plans of empty tables until autovacuum comes by. It runs as
the role of the database URL, which owns the tables; should it fail, the import holds and says so as a warning, in the
command line, a restore and the answer of the web alike, without the cause. It runs at most once in 10 minutes per
database: anyone who may import a zip of 500 pages could otherwise make the whole database analyze again and again. A
large import within that time leaves the statistics to autovacuum, with a warning that says so.

An import into new spaces of at least 500 objects, from the command line or a restore, brings them up to date **inside**
its transaction as well, once its objects are written and again as its pages are (T-213). No autovacuum counts rows
that are not committed, and after a run that was rolled back, such as `--dry-run`, autovacuum leaves the tables of the
import counted as empty: the rights of each entry are then found by reading every object, and the database step takes
several times as long. It does so only while the planner counts fewer objects than the import makes. The role of the
application may not analyze; `import_statistics()` (migration 180) does it with the rights of the owner of the tables,
takes no argument, analyzes the four tables it names and no other, and only the role of the application may call it. An
import into a place, as the zip of the web, does not.

The web offers the same files for one collection, folder or page as a zip: "Export as files" in the right click menu of a
collection, folder or page (T-222), also for whoever may only read it, or `GET /api/objects/{id}/export`. It holds only what the viewer sees, and at most 5000 objects.

## A folder as plain Markdown

"Export as Markdown" in the same menu, or `GET /api/objects/{id}/export?format=markdown` (T-102), gives a zip to read
elsewhere: the folders and pages under the same names as above, without the records of UnderDoc, so it is not what an
import turns back into the same objects. It holds what its reader may read at that moment, and nothing else.

- Each page is one Markdown file: `title`, `description`, `tags` and `exported` in the front matter, then its blocks as
  they read, without block and part markers. A link `/o/<id>` stays as it is.
- **Pictures** of the pages, attached or in the view Files (PNG, JPEG, GIF, WebP, AVIF, SVG), go into `_pictures/` at the
  top, and the pages point at them there. Other attachments stay links.
- **Embedded parts** are written out as they read for this reader and named: an embedded page, block, section or table as
  a quote that says where it comes from, a part inside a sentence as its text; each page ends with the list. What the
  reader may not read is said to be left out, without its title.
- **Frozen data:** data tables, tables of spreadsheets and network plans are computed for this reader at the time of the
  export, written as Markdown tables and marked "Frozen data" with the date. A data table holds at most 50,000 rows.
- **Passwords** never leave: a reference reads `(password)`.
- **Limits:** at most 5000 objects, 200 MiB uncompressed and 5000 embeddings; beyond them the export answers 413 and
  sends nothing.

## Layout

```text
backup/
  .underdoc.yaml                format, and the order of the collections at the top
  .underdoc-groups.yaml         the groups, only in the export of the command line (T-75)
  .underdoc-readers.json        when each account began to read an object, only there (T-109)
  .underdoc-accounts.json       every account by login and lasting ID of the gate, only there
  .underdoc-feeds.json          the subscriptions of the module News with their entries and what was read, only there (T-120)
  Team/                         a collection
    .underdoc.yaml              id, kind, title, description, access, owner, and the order of what lies in it
    .underdoc-sources.json      where its objects came from, only where an import kept it (T-56)
    .underdoc-history.json      the versions of the blocks of its pages, only in the export of the command line (T-109)
    .underdoc-proposals.json    what agents proposed there and nobody accepted or dropped yet, only there (T-122)
    Orders/                     a list
      .underdoc.yaml
      .underdoc-list.json       its fields, rows and their history, with the hints of AI ([lists.md](lists.md)), only from the command line
    Network plan.md             a page
    Network plan/               the children of that page, beside it under the same name
      .underdoc.yaml            only the order
      Cables.md
    Archive/                    a folder
      .underdoc.yaml
  private/                      private notes, only in the export of the command line
    anna/                       one directory per login
      My notes/
        .underdoc.yaml          says private: true
```

- **Collections and folders** are directories. Their `.underdoc.yaml` holds what a directory cannot: the ID, the kind
  (`collection` or `folder`), the exact title, the description and access level where set, and the order of the entries,
  lines and spaces included, each with its ID. The access level is the role of the whole tenant on it (ADR-29,
  [rights.md](rights.md)): `read`, `comment`, `edit` or `manage`, and `none` on a shared collection at the top that grants
  the tenant nothing; `inherit: false` marks a directory or page that breaks the inheritance of roles. `rights` lists the
  other entries (T-15): a person by login, a group by name (`subgroups: false` where it holds for its direct members
  only), everyone where the tenant's entries are no preset, and the denies on Agents, each with what it allows and
  denies:

  ```yaml
  id: 7k2m9q4x1c
  kind: collection
  title: 'Team: operations'
  access: read
  rights:
      - person: bob
        allow: [read, comment]
        deny: [write]
      - group: Sales
        subgroups: false
        allow: [read]
      - agents: true
        deny: [write]
  order:
      - name: Network plan.md
      - line: 3h7k9m2x4c
      - name: Archive
      - space: 9x4c1m2k7q
  ```

- **A page** is a Markdown file with front matter: `id`, `title`, and `kind`, `description`, `access`, `rights`, `tags`,
  `width`, `contents`, `template` and `fields` ([network-plans.md](network-plans.md)) where set. `kind` is the kind of the page ([page-kinds.md](page-kinds.md)), and a board of
  quick notes says `kind: notes`. An import reads the kinds in English and German; one it does not know is a warning,
  and the page comes in without a kind. Its blocks
  follow in order, each after a marker that keeps its ID:

  ```markdown
  ---
  id: 8p3n5v2w6h
  title: Network plan
  next_block: 6
  ---

  <!-- block b1 -->
  ## Switches

  Two of them, in the tower.

  <!-- block b3 -->
  ::embed{ref="8p3n5v2w6h#b1"}
  ```

  The marker is an HTML comment on a line of its own, so every Markdown viewer, and UnderDoc itself, leaves it out. A block
  is written as it is, directives such as `::embed{…}` and the markers of parts (`<!-- part t2 -->`, [parts.md](parts.md))
  included; only blank lines at its start and end are dropped, as
  they mean nothing in Markdown and the file needs one between blocks. `next_block` is written only when a block at the end
  was deleted, so that its ID is not given out again after an import. A block aligned center or right (ADR-16) says so in
  its marker, `<!-- block b3 align=center -->`, and an import aligns it again; the alignment is not part of its Markdown.

- **Names** of files and directories are only labels; the `id` in the file is the identity. A name is the title with the
  characters that Linux or Windows refuse replaced by `_`, without a leading dot or a trailing dot or space, never a device
  name of Windows such as `CON`, at most 80 characters, and unique in its directory without regard to case: a second
  "Plan" becomes "Plan (2)". A page and its children's directory share one name.
- **Private notes** are seen in the web only by their owner (ADR-20), also not by administrators. The command line runs on
  the server, where whoever runs it can read the database anyway, so a full export takes the private notes of every
  account into `private/<login>/`, to keep a backup whole. Guard that directory like the database. The zip of the web
  holds only what the viewer sees, which never includes someone else's private notes.
- **Owners and groups** (T-75) go only into the export of the command line, which backs everything up: each collection
  says `owner: <login>`, and a folder or page whose owner is not the owner of what holds it says so too. The file
  `.underdoc-groups.yaml` at the top holds every local group with its description, the groups it lies in, its admins
  and members by login and the time of its archive, and each group taken over from the sign-in that lies in a local
  group, with those groups only (`synced: true`; who is in it the sign-in says). An entry of `rights` for such a group
  says `synced: true`, so it never lands on a local group of the same name. The zip of the web names no owner and no
  group.

  ```yaml
  format: 1
  groups:
      - name: All
        description: Everyone of the team
      - name: Ops
        parents: [All, Sales]
        admins: [carl]
        members: [bob]
      - name: Old
        members: [bob]
        archived: "2026-12-01T09:30:00Z"
      - name: Sales
        synced: true
        parents: [All]
  ```

- **The history** (T-109) goes only into the export of the command line, and always with when each account began to
  read: `.underdoc-history.json` in each collection holds every version of the blocks of its pages by the ID of the
  page, oldest first (text, or `null` where the block was taken out, the account by login, the author where it came
  from, the time, where a copy came from), `.underdoc-readers.json` at the top the horizons of the accounts (T-67:
  login, object, `since`, `null` for the whole history). A restore takes both or refuses the backup, so no reader sees
  more of the history afterwards than before. A version an agent wrote carries `"agent": true` and stays marked after the
  restore (ADR-33, migration 077): whoever writes a version may mark it, never unmark it, so an agent still writes
  nothing unmarked. A change of agents nobody checked yet (T-20) rides on the version that is its head, as `"open"`:
  `base` is the place of the version before it in the list of the page (`null` where an agent made the block), the blocks
  around a deleted one, when, the mark of narrower reading (T-38) and, for a copy, whom the agent worked for by login
  (T-110). The restore gives base and head the numbers the versions get here, so the check shows the same text before
  and now and taking it back brings the person's text (T-122); whom an agent worked for whose account is not here is
  named as imported. A head whose text could not come back, or a base that is no older version of the same block, keeps
  the hint on the newest text of the block against the text before it, and the restore names it: a hint is never lost.
  The zip of the web carries neither.
- **The subscriptions of the module News** (T-120, ADR-40) go only into the export of the command line:
  `.underdoc-feeds.json` at the top holds, for each, the login of its person, the address, the title they gave, what the
  feed said of itself and its entries as text, each with whether that person read it. A restore gives each subscription
  to the account of its login (found as all people are, below) with its entries and what was read, and fetches it again
  at once; one of a person who is not found is left out and named by its address without the query, and an address or a
  link that is no plain `http` or `https` link does not come in.
- What lies in the trash is not exported. The zip of the web is the current state, without versions.
- **Objects of modules** ([modules.md](modules.md#objects-of-modules-in-exports), ADR-38) go into the backup with their
  kind, title, description, tags and rights, also while their module is off; `underdoc import` brings them back where the
  binary knows the kind and stops with the name and kind of the object where it does not. The zip of the web leaves them
  out and names them in `.left-out.txt`; the export into a wiki names them in its warnings.
- **Passwords in the text never leave** ([secrets.md](secrets.md), ADR-7): a page keeps its references
  `::secret{id="…"}`, and no value is written. Imported, a reference shows "not available here", since a secret belongs to
  its page in the database it was made in.

## Import

- The directory becomes a new collection at the top, with the title given on the command line, owned by the account given
  with `--owner` (it must have signed in once). Its `.underdoc.yaml`, if any, gives the description, access level, order
  and, where it says so, privacy: imported private notes stay private to their new owner.
- **Rights** (T-15): each entry of `rights` goes onto the object it stands at, its person found by login and its group
  by name (the local group, else one taken over from the sign-in; none is made). An entry whose holder is not here, an
  allow for Agents, an action there is not, or an entry on something private is left out, and the command names each
  (`rights: …`): nobody here holds it, so nobody gets more than the export says. The files of `underdoc export` carry
  the same `rights` per folder and file in `files.yaml`.
- **The archive** (T-34): an archived space is exported with `archived: true` in its `.underdoc.yaml`, and imported it is
  archived again ([rights.md](rights.md#archived-spaces)); `underdoc import --archived` archives the new space whatever
  the directory says. Only the top of an import is archived, never a folder below it.
- **Reviewed places** (T-35, T-122): a reviewed collection or folder is exported with `reviewed: true` in its
  `.underdoc.yaml`, by the zip of the web and by the command line alike, and a subtree that lies in a reviewed place has
  it on its top, so the place stays reviewed where it comes in. An import switches it on last, once everything is in,
  so nothing it writes waits as a proposal; no agent imports. The proposals of agents go only into the export of the
  command line (`.underdoc-proposals.json`, beside the history): each with the place of the version it was made on, which
  the restore turns into the version it is there, so a proposal is stale exactly where it was and accepting it writes
  its text; one whose version is not in the history comes back stale and is named, so accepting it is refused. Links in
  them and the place of a move follow the new IDs. Every other export names the proposals it leaves out, only to whoever
  may see them, and the export of a wiki names a reviewed place, which a wiki cannot hold. The access level `members` (the
  preset Members) is read like the others.
- Directories become folders, or collections if their `.underdoc.yaml` says so. A directory beside a page with the same
  name, without a kind of its own, holds the children of that page. Entries starting with a dot, symbolic links and
  anything that is not a regular file are left out. Files that are not Markdown are named in the warnings and left out
  for now: files that are files come with the content store.
- **IDs:** an object keeps its ID where it has the form of ADR-18 and nothing in the database has it yet, the trash
  included; otherwise it gets a new one, and the import names each. Nothing that exists is ever changed. So an export
  imported into an empty database comes back with every ID, and imported into the same database again it becomes a copy.
  IDs of the folder source such as `network-plan` do not have that form and get new ones.
- **Links follow the pages** (2026-11-09): a relative link to a Markdown file of the tree and a link `[[page]]` by ID,
  path, file name or title become a link `/o/<id>` to the page it became, with its anchor; `/o/<id>` links and
  embeddings of objects of the tree that got a new ID follow it too, the inline `:embed` of a part as well. A link that finds nothing, and anything in fenced
  code, stays as written, and the list of problems names it. **Anchors of headings** (T-57): a link to a heading by the
  anchor GitHub gives it (`plan.md#switches--cables`, also `[[plan#switches--cables]]` and `(#last-words)` within the
  page) gets the anchor of that heading in UnderDoc (`#h-switches-cables`), counted as GitHub counts headings of the same
  text (`-1`, `-2`), the heading of level 1 left out as the title included; an anchor of UnderDoc stays, and one that
  names no heading stays as written. A link to that title, which is no heading in UnderDoc, links the page without an
  anchor, and one within the page stays as written (T-22a). A page of UnderDoc's own export keeps its links within the page as they are.
- **Blocks:** the markers give the blocks and their IDs. An ID is kept where it is valid and not used before in the same
  page; every other block gets the next number after the highest, and the next block of the page after that comes later
  still, never before `next_block`. A marker inside fenced code is text. A page without markers is split before each
  heading of level 1 to 3 outside fenced code, and a first heading of level 1 that only repeats the title is left out,
  since the page shows its title. A block longer than 100000 characters is cut, at blank lines where it can.
- The title of a page is its `title`, else its first heading of level 1, else its file name. Tags come from `tags` in the
  front matter or the `.underdoc.yaml`, as a list or a line with commas, and are kept as the database keeps them; tags it
  cannot keep are named in the warnings and left out. The export writes them the same way (2026-11-09).
- The whole import is one transaction: it comes in whole or not at all. The import of one collection gives everything to
  the account of `--owner`, whatever owners the files name.

## A zip of Markdown folders

"Import Markdown or HTML…" in the menu of a collection, folder or page, or on the command line, makes a new
folder of pages below that place (T-111), for documentation that comes from outside. It reads the zip as the import
above reads a directory, links between the pages included.

```
underdoc import [--tenant <id>] --into <object> [--plain] --owner <login> <zip> [<title>]
POST /api/objects/{id}/import-zip      form fields file (the zip), title, plain
```

- **Who:** a person who may create in the place; an agent imports nothing. On the command line the account of `--owner`
  must be allowed to create there, and it owns what comes in.
- **The folder:** a zip whose pages all lie in one folder is that folder and takes its name; otherwise the title comes
  from the form, or from the name of the file. So the zip of [a Markdown export](#a-folder-as-plain-markdown) comes back
  as it was, with the pictures beside its folder. Collections in the zip become folders.
- **Rights:** everything inherits the rights of the place. Nothing in the zip counts: rights, `access`, privacy, owners,
  IDs, checks and records of a source are left out. A link by an ID the zip brings follows the page to its new ID.
- **Pictures:** a picture a page shows by a relative address inside the zip (PNG, JPEG, GIF, WebP, AVIF or SVG, by its
  content) becomes an attachment of that page. They count against the quotas like any upload. An instance without the
  Files module takes no zip with pictures. Other files are named in the answer and left out. A picture may be named
  inline, by a reference (`![a][1]`, the definition anywhere in the page) or by HTML (`<img>`); the last two come in as
  inline pictures, because every block is drawn on its own and raw HTML is not shown. An `<img>` inside a longer block of
  HTML stays unshown, as that block is.
- **Text:** a password typed as text stops the import, as in the editor; the files are named, never the values, and the
  person may say that none of them is a password (`plain`). A text that a writing rule blocks stops it too. Nothing is
  imported then.
- **Limits:** the upload at most 100 MiB; unpacked at most 200 MiB, 5000 entries and 16 folders deep. A name that leads
  outside its folder, a symbolic link, a name twice or a size the zip does not tell truly refuses the whole zip.

### HTML pages

A zip may hold HTML files (`.html`, `.htm`) beside or instead of Markdown files: each becomes a page (T-208). One HTML
file alone, in the same dialog, becomes one page below the place:

```
POST /api/objects/{id}/import-html     form fields file (the HTML file, at most 8 MiB), title, plain
```

- **What stays:** headings, paragraphs, line breaks, bold, italic, struck and code text, lists (nested and numbered from
  their start), tables (the first row is the head, a cell over several columns is followed by empty ones), quotes,
  preformatted code, rules, links and pictures. The page is cut into blocks before each heading of level 1 to 3, as a
  Markdown file without markers. Its title is the `<title>`, else its first heading of level 1, else the name of the
  file. The encoding is found as a browser finds it (byte order mark, `<meta charset>`), else UTF-8.
- **What goes:** every attribute but the address of a link or picture and the text of a picture (so no `style`, no
  `onclick` or `onerror`), and with all they hold: `script`, `style`, `template`, `noscript`, frames, `object`,
  `embed`, `svg`, `math`, `canvas`, audio and video, form fields and the head. Any other element gives its text.
- **Addresses:** a link stays only to `http`, `https`, `mailto`, `tel`, a relative address or a heading; any other
  (`javascript:`, `vbscript:`, `data:`, `file:` …, also written with tabs, entities or in capitals) leaves only its
  text. A relative link to another page of the zip leads to it. A picture of the zip by a relative address becomes an
  attachment, as in Markdown. **Nothing is loaded from elsewhere:** a picture of another site becomes a link to it, a
  picture inside the file (`data:`) and one of any other kind give only their text. An HTML file alone brings no
  pictures, so its relative pictures give only their text too. The answer names what was left out.
- **Text stays text:** what the file shows as text comes in escaped, so it becomes no Markdown, no tag, no link to a
  page, no embedding, no password and no marker of a block. A line of preformatted code that would embed another page
  gets an invisible word joiner. A password typed as text stops the import as in Markdown (`plain`).
- The import of a directory (`underdoc import` of a folder) reads Markdown only, as before.

## A whole backup

`underdoc import --backup --owner <login> <dir>` brings back what `underdoc export <dir>` wrote (T-75), in this order:

1. The groups of `.underdoc-groups.yaml`, every collection in the order of the root `.underdoc.yaml`, the private
   notes below `private/<login>/` and the subscriptions of `.underdoc-feeds.json`, all in one transaction. Each collection and object belongs to the owner it names.
2. The files below `files/` ([files.md](files.md#backup)), with `UNDERDOC_STORE_DIR`. A backup that has `files/` is
   refused before anything changes when there is no store. A page that got a new ID in step 1, as in a restore beside
   the stock, gets its attachments there, and the addresses of its pictures name it (T-177).

- **People** are found once, the same way for owners, groups, private notes, versions and horizons: by the lasting ID of
  the gate that `.underdoc-accounts.json` names (ADR-35), and only where that account has the same login here; else, for
  a local account, by a login one account alone has here. Their accounts must be there before, as for every import
  (signed in once, or made with `underdoc account add`). A login that names two accounts here (accounts of the gate may
  share one) or two in the backup names neither, and an ID whose account has another login here gives it nothing; the
  command names each. What belongs to an account that is not found belongs to the account of `--owner`, which must name
  exactly one account; the private notes of such an account are left out and named, never given to someone else. An
  admin or member of a group who is not found is left out and named.
- **Groups** come back as they were: a group in each group it lay in, its admins as admins only (an admin is no member
  unless the file says so, review M9), its archive at its time. An archived group is archived at the end, after the
  entries of rights, so its denies keep holding and none of its entries is lost. A local group of the same name that is
  here already stays as it is, and the command names it. A group goes only inside a group the restore made itself:
  never inside one that was here already, even where the backup names it too, since its members would read what that
  group reads; the command names it, and an administrator puts it there. A group of the sign-in is never made: it goes
  into the groups the restore made where the sign-in brought it already, and the command names it where not.
- A directory at the top that the order of `.underdoc.yaml` does not name is no collection of the backup: it is left
  out and named.
- Private notes that an account got at its first sign-in stay as they are; those of the backup come beside them, and the
  command names it.
- **The history** comes back with the pages: every version by the account that wrote it where it is here (else by the
  owner of the page, with the login of its writer shown as its author, so their text is still not the owner's), at its time, with the links in it following the objects that got a new ID, and no version of its own of
  the restore where the history ends with today's text. Who began to read an object when comes back for the accounts
  that are found (T-67); every other account here reads the restored objects from the restore on, so nobody reads more
  of the history than before.
- Everything else is as in the import of one collection: IDs are kept where they are free, entries whose holder is not
  here are left out and named (`rights: …`).
- The export warns about a block that would not come back exactly, for example one that holds a line like a marker or a
  code fence it never closes.

## Tables in and out, a page as PDF

Data exchange, one table or page at a time (ADR-37, T-14). An export carries values only: no person, group, role or
right, no comment, no hidden sheet, row or column, no formula; it holds what its reader may read, made by the same code
that shows the table.

In the workspace:

- **Below each table of a page** stand its downloads: **CSV**, **XLSX** and **ODS**. A table of an embedded part or block
  belongs to another page and has none here; automatic tables (fields, network plans) have none either.
- **Below an embedded table of a spreadsheet file** (`::embed{ref="<file>#x3"}`, [tables.md](tables.md)) stand the same
  downloads: the table as it stands in the current version of the file, all its visible rows (not only the rows the page
  shows), for whoever reads the file; a download is logged as opening the file. A table that no longer shows has none.
- **A spreadsheet file** in its table view downloads the marked range, or the sheet, as **CSV**, **XLSX** or **ODS**.
- **Import a table…** in the menu of a collection, folder or page (right click) asks for a file and a title and makes the
  new page below. Cells that look like passwords are named by sheet, row and column, never by value, by the rule the
  editor has for a table (T-84): a cell under a head such as Password, a cell after a cell such as Password, or
  `label: value` within a cell; the first row holds the heads and counts as values only in a table of two columns
  whose first head names a password (`Password | hunter2`), which then also heads its column. The dialog asks
  as the editor does: **Keep it as a password** makes each value a password of the new page, **It is not a password**
  takes them as text. Nothing is imported before the answer.
- **Copy to…** in the menu of a page, folder or collection (right click, on a phone a long press) copies it with
  everything below it into another place, as a drag with Ctrl held does (T-214). A search over the places opens, each with
  its path: every collection, folder and page you may change, never the entry itself or what lies below it; a collection
  that lies inside something may also go to the top of the workspace, where you may make one. The copy goes to the end of
  its new place and is marked "(copy)". Only what you may read is copied; an entry you only read can be copied too.
- **Save as PDF** in the menu of a page, only where the Office module prints; without it the entry is not there and the
  browser prints.
- **Save with its pages as PDF** in the menu of a collection or folder, also only with the Office module (T-209): one
  PDF of it and everything below it in the order of the tree, each page on a sheet of its own as its own PDF shows it.
  It holds only what the person who saves it may read; a page they may not read is not in it and not named. Lines,
  spaces and objects of modules are left out; past 16 MiB of HTML the answer is 413, save a folder below instead.

| Call | What it does |
|---|---|
| `GET /api/pages/{id}/blocks/{block}/table?format=&n=` | a table of a block as `csv` (the default), `xlsx` or `ods`: a data table ([data-pages.md](data-pages.md)) with the rows its reader may read, at most 50,000; or the `n`-th Markdown table of the block (from 0), its cells as text |
| `GET /api/files/{id}/sheets/export?sheet=&range=&format=` | a range of a sheet of a spreadsheet file ([tables.md](tables.md)), the visible cells only, number formats kept in XLSX |
| `GET /api/files/{id}/tables/{table}/export?format=` | a table of a spreadsheet file by its ID (`x3`, [tables.md](tables.md)) where it stands in the current version; 409 with the reason when it no longer shows |
| `GET /api/pages/{id}/pdf` | the page as PDF, as its reader sees it, made by the Office module (Gotenberg's Chromium); 404 without the module, then the browser prints |
| `GET /api/objects/{id}/pdf` | a collection, folder or page with everything below it as one PDF in the order of the tree, as its reader sees it (T-209); 404 without the module, 413 when it is too large |
| `POST /api/objects/{id}/import-table` | a CSV, TSV, XLSX, XLSM or ODS file (form field `file`, at most 20 MiB; `title`, `keep`, `plain`) becomes a new page under the collection, folder or page |

- **A password** of a page (ADR-7) never leaves: a cell that holds one is written as `(password)`, and the PDF shows the
  same badge as the page, never the value. An embedded part shows as the text its reader may read of it, or the words
  that say why not.
- **CSV** is defused as every CSV of UnderDoc ([tables.md](tables.md#csv-without-formulas)). XLSX and ODS write every
  text as text, so a text that starts with `=` is never a formula there. ODS writes a number with the number style of
  its format (T-82), so it stays a number in LibreOffice; a format OpenDocument cannot hold as UnderDoc shows it (a
  condition, `?` or literals among the digits, a date before 1 March 1900) is written as the text it shows
  ([gridport, Writing](https://github.com/Ollornog/gridport#writing)).
- **The PDF** is one HTML document of the rendered blocks that names nothing outside itself: scripts, frames, styles,
  links to stylesheets and pictures are taken out (a picture shows as its alternative text), and a Content Security
  Policy forbids loading anything. Gotenberg runs with JavaScript off and Chromium allowed local files only
  (`deploy/compose.yml`); an operator who runs a Gotenberg of their own keeps those flags. Diagrams drawn in the
  browser do not show in it.
- **Frozen data** (T-210): what the page computes for its reader when it is printed, a data table, an embedded block or
  an embedded value, is frozen into the PDF. Each block that holds some starts with "Frozen data as of DAY: …" naming
  it, and the end of the PDF lists all of it with the day (UTC), as the Markdown export does. What the reader may not
  read shows as on the page, as not to be found, and is not named as frozen.
- **The import** needs the right to create in the place, which it reads before the file. Each visible sheet becomes a
  heading (with more than one sheet) and a Markdown table, the first row the head, the cells as they show in the
  reader's language, every mark of Markdown escaped, so nothing of the file becomes a link, an embedding, a password
  reference or HTML. The page inherits the rights of its place; nothing of the file sets a right. A sheet whose table does
  not fit a block (100,000 characters) is refused: keep the file and show it as a data table. A cell that looks like a
  password typed as text (T-49), by itself or under its head as `head: value`, stops the import with its sheet, row and
  column (422, never the value) until the form says `keep=1` or `plain=1`. `keep=1` makes each such value a password of
  the new page (ADR-7) in the same transaction as the page, so no version of its text ever holds it; the rest of the cell
  stays text, and without the secret key of the instance it answers 503 and imports nothing. `plain=1` takes the values
  as text. The import takes only a file of the request, never one of the store: a page could be read by more people than
  the file.

## A Git Markdown wiki

A team that keeps its wiki as Markdown files in Git moves in and out without losing anything (T-28). Such a wiki has one
repository per space, pages with flat front matter, a title as the first heading, links between files, and links across
spaces with the name of the space in front (`team:Wiki/x.md`, `abt:<code>:Wiki/x.md`).

```bash
underdoc import --wiki --owner anna ./wiki                        # the spaces underdoc-wiki.yaml names
underdoc import --wiki --ref team --owner anna ./team "Team"      # one repository as one space
underdoc import --wiki --dry-run --owner anna ./wiki              # what the import would do, nothing changes
underdoc import --wiki --compare ./wiki                           # what this instance holds of it, against the wiki
underdoc export --wiki ./out                                      # every space that came from a wiki, as it was
underdoc export --wiki --history --as anna ./out                  # with the versions as Git commits, as anna may read
```

- **Once per database** (T-189): an import only makes new spaces, so a second run would make each space twice. A
  space of the wiki whose `ref` a space here has already, one that came from a wiki and is not in the trash, stops the
  import and its dry run before anything changes, with the spaces it found. A move is rehearsed on a fresh database:
  import, then [compare](#compare-an-import-with-its-source). One repository without `--ref` has no name to be found by.
- **Timed:** the import and the dry run end with the time they took in all and per step (reading the wiki, the content
  store, the database), so a move can be planned by it.

- **A dry run** (`--dry-run`, T-22a) runs the whole import with every check in one transaction and rolls it back: it
  names the spaces it would make, the links and embeddings that would break (a page, a file of the store, a part or a
  heading that is not there, an `id:` that several pages use), the entries of rights and groups it would leave out, the
  other warnings, and counts objects, spaces, groups, files and locked accounts. Nothing changes: no space, group or
  lock is left, and no file goes into the content store, which it does not need. What would make the import fail (an
  owner who is not here, a quota) makes the dry run fail with the same reason. The import itself never changes what
  is there, so this is all it would do.
- **The Git history** (T-109) of each repository comes along as the versions of its pages, read from its `.git` (a
  directory of its own, never a link, nothing above it), with no git installed. The import walks the commits from
  `HEAD` along the first parents: each state of a page in a commit is read as the page is read today and split into
  blocks, and its blocks are matched back, state by state, onto today's blocks by the longest common subsequence over
  their text, their heading and an edit that kept at least half of a text; today's blocks keep their IDs, a block of the
  past that is not there today gets a number after the highest. A page follows its renames as git detects them (a file
  deleted and one added in the same commit that keep at least half of their text), and a move of `.umzuege` where git
  saw none; a page deleted beside an unrelated one added is no rename, the new one brings nothing of it. **A move never
  crosses a border of the rules of paths** (`paths:` in [the rights](#rights-of-a-wiki), `only` above all): a page that
  came from under another rule, or from under one into none, brings its history only from that move on, and the
  warnings name the commit and the old path. Its older versions would show its readers today what the rule where it lay
  kept from them. A move within the same rule keeps the whole history. A deleted page brings nothing. At most the newest 2000 states of a page come along, `--versions <n>` another count and
  `--versions 0` all of them (T-189); the warnings name how many older ones were left
  out, and where a commit misses its parent (a shallow clone) that the history ends there. What of a repository cannot
  be read never stops the import: a state whose content is missing (a partial clone) is left out, a head or commit that
  is broken ends the history there, and a block whose old text is no text in UTF-8 brings its history only up to
  that state, each named. A repository without `.git` has no history.
- **Who wrote it gets no right:** every version belongs to whoever imports (`--owner`), with the name of its author in
  Git beside it, or the name the map of `authors` gives its mail address ([below](#rights-of-a-wiki)), shown as
  "Name (imported)", one line, at most 200 characters, never the mail address. Nothing of the
  history makes anyone a reader, writer or author here, also not an account of the same name; an agent reading such a
  page is told the text is by others. A version carries the time of its commit, never later than the import, so a
  commit dated in the future does not stay visible to readers who come later. Who reads the space by the rights of the
  wiki at the import reads all of its history; who becomes a reader later reads it from then on, as the tenant sets it
  (T-67). The texts of the versions are kept as the wiki wrote them, links to files of the wiki included; only today's
  text gets its links turned into links to objects. The dry run counts the versions too. `export --wiki` writes the
  current state; the history goes out with `--history` (below).
- **The history on the way out** (T-123): `underdoc export --wiki --history --as <login> ./out` writes the current state
  and beside it a `.git` in the repository of each space, its commits the versions of the pages, so that an import of
  the export brings the same versions with their authors and times. It is an export for one person, named with `--as`:
  - Only what that person may read goes out; how many objects stay behind is said. A page has a history only where the
    person may change it, and only from when they read it (T-40, T-67), as in UnderDoc itself. Earlier versions of
    files and web tools go by the same rule.
  - What the import kept of a space beside its content (files that are no pages, the front matter as it came, the
    records of files and tools, former names) goes out only where the person manages the space and nothing of it is left
    out; else its pages go out as ones UnderDoc made itself. The file of rights needs that of every space and an
    administrator of the tenant besides.
  - **No mail address goes out.** A commit names its author and the address `history@underdoc.invalid`; the map of
    `authors` stays behind, and a name or login that reads as an address loses it.
  - A commit is one author in one second: several changes of the same block within it show as the last one. An old
    version that looks like a password typed as text is left out. Git cannot say that an agent wrote a version: after an
    import those are not marked as of an agent. The warnings count both.
  - The last commit holds the files as they go out, where they differ from the last version.
  - An import splits a page as the wiki does, at its headings: a block added here without a heading of its own comes
    back as part of the block above it. No position of a block is stored, so in a past state a block taken out since
    stands at the end of its page, with the same effect where it has no heading.

- **Several spaces** come from a directory with `underdoc-wiki.yaml`, which the export writes the same way, each space
  in `spaces/<dir>/repo/` (a checkout of its repository with its `.git`, [below](#a-git-markdown-wiki)) beside its file store in
  `spaces/<dir>/store/` ([below](#the-file-store-of-a-wiki)):

  ```yaml
  format: 1
  spaces:
      - dir: firma
        ref: firma
        title: Company
        description: One sentence.
        tab: ""
        created: "2025-01-01"
      - dir: abt-XY
        ref: abt:XY
        title: 'Department: XY'
        archived: "2026-10-01"
      - dir: ich-AB
        ref: ich:AB
        title: Notes of AB
        private: true
  ```

  `ref` is the name the other spaces link it by, `title` and `description` those of the space, `archived` the day it
  went into the archive ([rights.md](rights.md#archived-spaces)), `private` a space of its owner alone. `tab` and
  `created` are kept and written back; UnderDoc shows neither yet. One repository without that file is one space, with
  the title, `--ref` and `--archived` given on the command line. All spaces come in one transaction, so links between
  them find their pages. `refs` names the keys of the front matter that name other pages
  ([below](#reference-fields)).
- **Nothing is wider to read than before:** without rights the new spaces are visible to their owner only. The command
  line has no session, and the database refuses an import in the request of an agent.
- **Folders and pages:** directories become folders, `.md` files pages; a directory and a file of the same name stand
  side by side. A link to a folder means its `übersicht.md`. The directory `.git` is left out; every other file of the
  repository (`.umzuege`, `.gitignore`, `.github/…`) is kept as it is and written back, up to 4 MiB each and 11 MiB per
  space.
- **What a page keeps:** its front matter exactly as written, with values read line by line as the wiki reads them
  (`daten_spalten: "fixed", name` is a value there, though not YAML): each line trimmed, a key of ASCII letters,
  digits, `_` and `-` that begins with a letter or `_`, its colon with or without a blank, the value trimmed at both
  ends; in double quotes only `\"` stands for a quote and every other backslash stays, in single quotes two stand for
  one; a key twice gives its last value; `geprüft` counts as a key too; a line that is none of these is no value and
  stays (T-189). What the export
  puts in quotes it writes so that this reading gives it back. Then the heading that gives its title, the line
  `Tags: #a #b`, which gives its tags where UnderDoc can keep them as they are, the blank lines between the blocks, line ends
  (CRLF where all were), a byte order mark, and Latin-1 where the file was not UTF-8. `type` and `art` give the kind
  (`pagekind.FromTeamWiki`, [page-kinds.md](page-kinds.md)), `description` the description, `geprüft: <code> <date>`
  marks every block checked. `id` stays in the front matter as it was. `kategorie`, `von`, `plus` (names apart by
  commas), `status`, `owner`, `fortschritt`, `naechster-schritt`, `netzplan`, `netzplan_soll`, `lists` and `lists_sort` become the fields of the page ([network-plans.md](network-plans.md#a-team-wiki)); an
  `übersicht.md`, and a `start.md` at the top or in `Wiki/`, without a kind of their own become overviews.
- **Tables** (`daten`, `daten2` to `daten9` with `_titel`, `_filter` and `_spalten`, `daten_zusammen` with
  `daten_zusammen_titel`) become data blocks at the end of the page ([data-pages.md](data-pages.md)), one per table or
  one for the tables joined, each value as written; a `datei:` before the name goes. A file of the store of the space is
  named by its ID (`underdoc:<id>`), else it stays `file:<name>`, which shows as not found. The front matter keeps its
  lines, and the export never writes those blocks into the text: unchanged, the front matter goes back as it came;
  changed or deleted, its keys of tables are written anew from the blocks, each value as it is, a file by its name. A
  data block made in UnderDoc, and one that now holds what the front matter cannot (such as `key` of an outside system,
  T-31), stays a block in the text.
- **Sections the wiki computes** (a heading of level 2 that ends on ` (automatisch)`, up to the next heading of level 1 or
  2) are left out on import, named in the warnings, and never written.
- **Links and embeddings:** a relative link to a page, a link to a folder, a link with the name of a space in front and a
  link `[[…]]` become links to the objects; the moves in `.umzuege` are followed, ten steps at most. `::embed{ref="<id>"}`
  and `:embed{ref="<id>#t2"}` by the `id:` of a page become embeddings of the object and of its part (`#b3.t2`); the
  `id:` and the `ref` are read by NFKC, so an id in full width is found by the plain letters, and an `id:` that mixes
  Latin with Cyrillic or Greek letters names no page and is named. A link
  that finds nothing, links to files (`datei:…`) and anything in fenced code stay as written; the warnings name what finds
  nothing. An anchor of a heading by GitHub's slug, to another page or within the page, becomes the anchor of the
  heading in UnderDoc as in the import above, the heading that gave the title counted; a link to the title links the
  page; one that names no heading stays as written and is named. The export writes each such link back as the wiki wrote it; where the page or its target
  moved, and for a link made in UnderDoc, an anchor of a heading goes out as GitHub's slug of that heading.
- **The export** writes each link the import made as it was written, while the page and its target lie where they came
  from; a moved page or target, and a link made in UnderDoc, get a relative path, or the name of the space in front. A
  page that moved gets a line `old<TAB>new` in `.umzuege`. Something new gets a lower-case name with hyphens; folders and
  pages keep the name they came with. A changed title, description, kind or tags changes only its line. A page with
  children gets a directory of its name for them.
- **The import checks itself:** it writes every page back as the export would and names each that would not come back
  byte for byte. Mixed line ends are named too; they come back as LF.
- What a page came from is kept in the table `import_sources` with its object. The export of UnderDoc's own format
  carries it (T-56): each collection gets a file `.underdoc-sources.json` with the record of every object in it by its
  ID, `.underdoc-files.yaml` has `source:` per file and `space:` per root, so a wiki that went through a backup and a
  restore (the collections in the order of the root `.underdoc.yaml`, each for its owner, then the files) comes back out
  byte for byte. The zip of the web never holds these records: they name the people of a wiki and keep its files.
- The export writes the rights back into `underdoc-rights.yaml` ([below](#the-rights-on-the-way-out)).

### Reference fields

A wiki that names, on a page of a case, the customer of the case by the key of the customer's page, and lists on each
customer page the cases that name it, comes in with that key as a reference field of the cases (T-195, ADR-48,
[data-pages.md](data-pages.md#reference-fields)). Which key it is, where the pages it names lie and which pages count
belongs to the wiki, so the manifest says it:

```yaml
refs:
    - key: client                 # the key of the front matter
      field: customer             # the reference field it becomes
      folder: Wiki/clients        # its values name pages below this folder
      prefix: region              # a value a/b also names the page of a, as this field
      pages:                      # the pages that count (any of these patterns); all where none
        - Wiki/cases/*/*.md
        - Wiki/cases/*/*/übersicht.md
      list: Wiki/cases/übersicht.md   # this page gets the table of all of them
```

- **A value** is the path of a page below `folder`, without `.md`: `client: alpha-pool` names `Wiki/clients/alpha-pool.md`,
  or the overview of `Wiki/clients/alpha-pool/`. Quotes and slashes at the ends, the folder in front (as a whole or by
  its last name), `.md` and `/übersicht` at the end are read as the wiki reads them. Several go apart by commas, in
  square brackets or not. The front matter is read line by line as always, so a colon in a description needs no quotes.
- **A value that finds no page** keeps its name alone, and the warnings name it; the check `REF` names it later on the
  page. A page that names itself names nothing.
- **A reference by ID to a page outside the import** (a restore of one space next to others) stays only as the
  browser sets one: a page not in the trash that the owner of the imported page reads, in any space. Otherwise the ID
  goes and the name stays, and the warnings say so in the same words whether the page is not there, not to be read, in
  the trash or no page, so an import tells nothing of a page its owner may not read (B-43).
- **`prefix`:** `client: north/alpha-pool` names `north/alpha-pool` as the customer and, where `Wiki/clients/north` has a
  page, that page as the region. A folder above it without a page names nothing and is no warning.
- **`pages`:** a pattern by path in the space (`*` stops at a slash). A large case in a folder of its own counts by its
  overview; the pages below it keep their key in the front matter only and name nothing.
- **`list`:** that page gets one data table of every page with the field at the end, the last in the tree first
  (`source: pages`, `filter: customer`, `sort: -place`). No page is made for it.
- **Sections the wiki computes** on the customer pages are left out as every such section; the section of UnderDoc
  takes their place. A section written by hand stays.
- **The export** writes the front matter back as it came, the manifest with its `refs`, and leaves the table of `list`
  out while it is as the import made it; one a person changed stays in the text. A reference changed in UnderDoc does
  not change the key in the front matter yet.

### People and their cases

A wiki that shows on each person page the cases that name the person's short name or link the page comes in with its
person pages marked so that UnderDoc lists them the same way, computed whenever the page shows (T-200,
[data-pages.md](data-pages.md#the-cases-of-a-person)). The manifest says where they lie:

```yaml
participants:
    - folder: Wiki/team/people        # the person pages lie directly in it; its overview is none
      code: ^[A-Z][A-Z0-9]{1,11}$     # the short name, the file name in upper case, must match this
      cases: Wiki/cases               # the folder of the cases, in the same space
      depth: 2                        # Wiki/cases/<year>/<case>.md, and a large case <year>/<case>/übersicht.md
```

- **A person page** is a page directly in `folder`, not its overview. Its short name is its file name without `.md` in
  upper case (`abcd.md` is ABCD); one that does not match `code` is named in the warnings and lists nothing.
- **The cases** are the pages `depth` levels below `cases`, and a folder there by its overview: the same pages as
  `Wiki/cases/*/*.md` and `Wiki/cases/*/*/übersicht.md`, never the pages below a large case. Only the space of the
  person page counts.
- **Names:** the short name as a word of its own in the case, upper case as written, in its text, title, description
  and fields. What the wiki kept in keys of the front matter that UnderDoc holds in no field is not searched; the
  front matter as it came is kept for the export only.
- **The section the wiki computed** (`## Vorgänge mit Beteiligung (automatisch)` and the like) is left out as every
  such section; the section of UnderDoc takes its place. The export writes the manifest back with its `participants`
  and the person pages as they came.

### The file store of a wiki

`spaces/<dir>/store/` holds the files of a space as the wiki keeps them: `meta.json`, the folders `dateien`, `rohdaten`,
`skripte` and `tmp`, earlier versions in `.archiv/<folder>/<YYYYMMDD-hhmmss>[a-z]-<name>` each with a sidecar
`<same name>.json`, and the web tools in `tools/`. It needs the content store (`UNDERDOC_STORE_DIR`, [files.md](files.md)):
every content goes there first, checked against its hash, then everything comes in the one transaction of the import.

- The store becomes a collection of the view Files, linked as the files of its space, read and changed by whom the space
  gives it; a rule on `ablage/<folder>/<name>` holds for that file. Each folder is a folder, each file a file.
- **Earlier versions:** an archived version of a file that is there becomes an earlier version of it, oldest first, with
  the author and time of its sidecar; one without a sidecar keeps the time of its name, is by whoever imports, and is
  named. The archive itself is no folder in UnderDoc.
- **Deleted files** (B-23): the wiki keeps a file it deletes in `.archiv`. Archived versions whose file is not there come
  in as one file at its place, with all of them as its versions and the description, tags, notes and summary of its last
  sidecar (B-26), in the trash of the store: nobody sees it as a file, and
  the owner of the space finds it in their trash, as deleted by them, and brings it back to its folder (whoever imports
  owns it as every file of the import and finds it too, where they read the space). Its time in the trash runs from the
  import, so it is not purged the first night for its old day. The export of the server writes it back to `.archiv` as
  it came; an export for a person (`--as`) carries no trash. No backup carries the trash, so after a backup and a
  restore it is gone, as anything else in the trash.
- **Derived text** in `.text/` is drawn anew here and left out; the comparison leaves out the same by the same rule
  (B-22).
- **meta.json** gives each file its description and tags, and its notes and summary, with the hash the summary was
  written for and the mark that an AI wrote it (T-59, [files.md](files.md#notes-and-a-summary)): shown and changed in
  UnderDoc, and written back into `meta.json` as they are there. The author, the day it expires and the fields the wiki
  derives are kept in the record of the file. Notes and summaries go through the rule of the editor for a password typed
  as text ([secrets.md](secrets.md)); a hit is named and that field stays in the record only, never shown, and goes back
  as it came. A file the list does not name, an entry without a file and an archived version without a sidecar are named
  and kept as they are.
- **Links:** `[text](datei:<name>#page=3)` becomes a link to the file at its page, `![alt](datei:<name>)` shows its
  content; the export writes them back as they were.
- **The export** writes every file at its place, earlier versions in `.archiv` under the names they came with and their
  sidecars as they came, and `meta.json` as it came where nothing it says changed. Otherwise it writes `meta.json` anew
  as the wiki does: Go's `encoding/json` with the fields in the order of the wiki, indented by one space, no line end at
  the end, sorted by the bytes of `<folder>/<name>`; a version new in UnderDoc goes to `.archiv` under the time it was
  made, with a sidecar written the same way, compact.
- **Web tools** (T-60, [web-tools.md](web-tools.md#from-a-team-wiki)): each tool in `tools/<name>/` becomes a web tool
  of the collection of its space, its title and description from `tools/.meta/<name>.json`, each earlier version from
  `tools/.archiv/<name>/<YYYYMMDD-hhmmss>/` at that time, oldest first; all of them are kept, the limit of five holds for
  uploads. The export writes them back where they came from, the records as they came where nothing they say changed. A
  tool that cannot be a web tool (no `index.html`, a name or path UnderDoc does not take, too large) comes in as files
  of the store at its paths and is named.

### Rights of a wiki

The repositories hold no rights, so they come in `underdoc-rights.yaml` beside the manifest, read on import and written
by the export. Each space comes in with what this file gives it and nothing more.

```yaml
format: 1
people:
    AB: {id: "1001", name: A B, invited: "2026-11-02 CD"}
    CD: {id: "1002", locked: true}
groups:
    - {id: sales, name: Sales, parent: all, leaders: [AB], members: [CD]}
    - {id: all, name: All}
    - {id: old, name: Old, archived: "2026-01-01"}
spaces:
    firma:                                  # the ref of the space
        owner: AB
        moderators: [CD]
        write: [EF]
        read: [GH]
        groups: [{group: sales, role: manage, subteams: true}]   # manage, write or read
        everyone: read                      # read or write
        paths:
            - {path: Wiki/personal, only: [AB, CD]}
            - {path: Wiki/feedback, write: ["*"]}
            - {path: Wiki/plan.md, readonly: [EF]}
authors:                                    # the authors of the Git history, by mail address
    a.b@example.org: AB
```

- **People** are named by their code and bound by `id`, the lasting ID of the gate (Remote-Id), alone; a name never
  stands in for one. Their accounts are made before, with `underdoc account add <id> <login> <name>` (T-33), or by
  the import itself where the person has a `login` (T-189): `EF: {id: "1003", login: ef, name: E F}` makes the
  account in the same transaction, bound to the `id` as `account add` binds it, and the dry run names the accounts it
  would make. The login and the name stand in until the first sign-in, which keeps the account and brings the login
  and the name of the gate. A login another account has here stops the import. Whoever imports (`--owner`) may be one
  of these people on a fresh database (B-21): the import makes the account and the spaces belong to it. The binding holds only for the same
  gate: another gate needs a list that maps the IDs, a decision for the move itself. A code without an account and
  without a login gets nothing and is named. `locked` locks the account. `admin` makes nobody an
  administrator: the import names the line `underdoc admin grant <id>` for a person to run, since an administrator
  passes every rule. `invited` is read only.
- **Authors** (T-109) map the mail address of an author in Git, in any case, to the code of a person, so the versions of
  the history show the name the person has: `name` in people, else the login of the account its `id` binds. A mail
  mapped to two codes, or to a code people do not hold, names nobody and is named. The map only names: the versions
  stay those of whoever imports, shown as imported, since anyone writes any mail address into a commit; it gives no
  right and an agent is still told the text is by others. The export writes it back under the codes it gives, for the
  persons the file names.
- **Roles:** `owner` owns the space (where it has no account, or the space names none, whoever imports owns it, and
  the warnings say so); `moderators` and groups that `manage` get the preset Members, `write` Edit, `read` Read,
  `everyone` the whole tenant with Read or Edit ([rights.md](rights.md)). A group holds for the groups inside it only
  with `subteams: true`. Whoever is in several lists has the strongest, as UnderDoc unites what is allowed.
- **Groups** become local groups with their leaders as admins and members; `parent` puts one inside another, `archived`
  archives it, and an archived group goes inside nothing. A local group of the same name is kept as it is. `parent`
  puts a group only inside one the same import made: inside a local group that is here already it puts none (its
  members would read what that group reads), and the import names it for an administrator.
- **A rule on a path** (a folder or page relative to the repository) holds for it and everything below it; the longest
  rule holds alone. UnderDoc breaks the inheritance there and writes the rights in full, worked out from the roles of
  the space, never from a rule further out. In a rule `only` comes first: only these persons see it, each with the role
  the space gives them (directly, through a group or as everyone), nobody without one; then `readonly` takes create,
  write and delete from whom it names; then `write` lifts whom it names from Read to Edit, never giving access. `"*"`
  means everyone there in each list, and `readonly` beats `write`.
- **A private space** (`private: true`) belongs to the owner the file names, with no other rights; without an owner it
  stays out, since it would show someone's notes to whoever imports. **An archived space** keeps its owner only: in the
  wiki nobody sees it. Rights of either are named as left out.

#### The rights on the way out

`underdoc export --wiki` writes `underdoc-rights.yaml` again, in the same format 1, so that an import of the export holds
the same rights: every action of every account on every folder, page and file, the groups with their places, admins,
members and the day of their archive, the locked accounts and the owners of the spaces
(`internal/transfer/wiki_rights_out.go`, the test `TestWikiRightsRoundTrip`).

- **People** keep the code the wiki gave them, found by their lasting ID; an account that came from no wiki gets one
  made of its login in capitals. An account without a lasting ID is named: an import binds nobody to it. The file names
  each person the rights name, and for whoever administers the tenant also every person the wiki had and every locked
  account. `admin` is set where the account is an administrator here.
- **Groups**: every local group the exporter administers, with the id the wiki gave it (else its name in lower case
  with hyphens), its first parent (more parents are named), its admins who are in it as `leaders` and the others as
  `members`, and `archived` as the day in Berlin. The import keeps that day too. An admin who is not in the group is
  named and left out: a leader comes in as admin and member and would read what the group reads (review by the team
  server, M9).
- **A space** gives its owner, its persons and groups with the strongest preset whose actions they hold (Members
  `moderators`, Edit `write`, Read `read`), and `everyone` from the role of the tenant. **A rule on a path** is written
  for each folder, page or file (`ablage/<folder>/<name>`) whose rights differ from what it would inherit there; the
  export tries `only`, `readonly`, `write` and `"*"` and reads each rule back with the reader of the import, so the rule
  it writes gives exactly what the object holds.
- **What the form cannot say** goes out narrower, never wider, and is named in the warnings: a deny per action, a role
  that is no preset of the wiki (Comment, Manage), a person given access on a path who has no role on the space, a
  group taken over from the sign-in, denies on Agents, share links, a folder or page with an owner of its own, a group
  inside several groups. A deny of a group or of the tenant takes its actions from every grant of that object, since it
  may hold for anyone. A private space goes out with its owner only, an archived one as well.
- **Only what one manages:** the command line runs as whoever runs the server, who manages everything. The database
  hands a person in a request only the spaces they manage in full and whose groups they administer (an administrator
  every shared one), and refuses an agent, a key and an app password (`db.RightsOut`): leaving a rule or a group out
  would open the space wider on the way back. Who is in a group goes out only where the exporter administers it.
- A wiki of one space has no manifest, so no file of rights either: rights beyond its owner are named as left out. A
  wiki that came without rights gets no file as long as nothing beyond the owner was granted and one account owns
  every space.

### Compare an import with its source

`underdoc import --wiki --compare <dir>` (T-190) tells whether this instance holds the wiki in `<dir>` as it came. It
needs no owner and changes nothing. A wiki of one repository is named as for its import, with its title and `--ref`.

- **How:** it writes the spaces of a wiki with `export --wiki` into a directory of its own below the directory for
  temporary files (`TMPDIR`), with the files of the stores from the content store, and puts that next to `<dir>`; the
  directories `.git` belong to neither side. Every page is compared with what the import keeps of it, without its
  automatic sections; every other file of a repository and of a store, every earlier version in `.archiv`, every file of
  a web tool and every `meta.json` byte for byte by its SHA-256. What the import leaves out of a store on purpose
  (`.text/`) is no difference (B-22).
- **The spaces** of both manifests by their directory: one missing here, one only here, and a `ref`, title,
  description, day of the archive or private mark that differs.
- **The rights** person by person: the id and the lock of each person of either file, the owner of each space, and what
  each person may do on each place (the space, each folder and page of its repository, each file of its store), worked
  out from either file by the reader of the import (`only`, `readonly`, `write`, groups with their subteams,
  `everyone`). A private or an archived space is its owner's alone on either side. A difference of one person in one
  space is named once, with the first places it holds for.
- **What the export names** counts as a difference: it is what the file cannot carry as the instance holds it, a right
  on an archived space beyond its owner, say, or a deny.
- **The answer:** the files of each kind per space, how many persons on how many places were compared, every
  difference by its path (`missing here`, `only here`, `differs` with both hashes, never the content), and the time in
  all and per step. Any difference makes it fail (exit 1), so a rehearsal stops on it.
- **A rehearsal of the move:** freeze the wiki, take a fresh database, import, compare, and note the times.
- `underdoc-addresses.yaml` goes into the database alone (below) and is not compared.

### Old addresses of a wiki

A wiki that moves in keeps its old addresses (T-192): `underdoc-addresses.yaml` beside the manifest names each path the
spaces had, the space by its `ref` and the page or folder it leads to there, the space itself without `page`, a file
or folder of its store by its path in the store (`file`, `.` for the files of the space), and, for a path that means
another place for each person (their own private space), the code of the person it holds for:

```yaml
format: 1
addresses:
    - {path: /old/company/Wiki/start.md, space: company, page: Wiki/start.md}
    - {path: /old/company/, space: company}
    - {path: /old/files/company/plan.pdf, space: company, file: dateien/plan.pdf}
    - {path: /old/mine/Wiki/notes.md, space: "me:AB", page: Wiki/notes.md, only: AB}
```

- **The import** resolves each to the object it makes, in its own transaction, so the dry run checks them too: a path
  is kept decoded, as a request names it (`%20` and a blank are the same); a page moved by `.umzuege` is found where it
  moved; one that finds no space, page, folder, file or account is named and left out, as is a second one for the same path
  and person. An anchor (`#…`) never reaches the server, so the file names none: an old address leads to the page.
- **A request** for a path no route answers looks it up: 301 to `/o/<id>`, never kept by the browser (`no-store`),
  where the reader may read the object; an address for one person alone leads only them. Everything else, an address
  nobody knows, one whose object the reader may not read and one in the trash, gets the same page not found, with the
  same status, headers and words, so an old address tells nobody what they may not see.
- **Routes come first:** an old path that a route of UnderDoc answers, `/mcp`, `/api/…`, `/files/…` or
  `/tools/<id>/<version>/…` among them, leads to that route, never to an old place.
