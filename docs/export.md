# Export and import

Pages live in the database as blocks (ADR-19), and Markdown stays the way in and out. `underdoc export` writes every
collection as normal files at any time (ADR-13, the way out), and `underdoc import` reads such files, or any folder of
Markdown files like the folder source, into a new collection.

```bash
export UNDERDOC_DATABASE_URL=postgres://underdoc@db/underdoc

underdoc export ./backup                               # a new or empty directory, nothing is overwritten
underdoc import --owner anna ./backup/Team "Team"      # a new collection owned by the account with the login anna
underdoc import --archived --owner anna ./old "Old"    # the same, archived (docs/rights.md#archived-spaces)
```

The web offers the same files for one collection, folder or page as a zip: "Export as files" in the right click menu of a
collection, or `GET /api/objects/{id}/export`. It holds only what the viewer sees, and at most 5000 objects.

## Layout

```text
backup/
  .underdoc.yaml                format, and the order of the collections at the top
  Team/                         a collection
    .underdoc.yaml              id, kind, title, description, access, and the order of what lies in it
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
  `width`, `contents` and `template` where set. `kind` is the kind of the page ([page-kinds.md](page-kinds.md)), and a board of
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
- What lies in the trash is not exported. Versions of blocks are not exported either: an export is the current state.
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
  the directory says. Only the top of an import is archived, never a folder below it. The access level `members` (the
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
  code, stays as written, and the list of problems names it.
- **Blocks:** the markers give the blocks and their IDs. An ID is kept where it is valid and not used before in the same
  page; every other block gets the next number after the highest, and the next block of the page after that comes later
  still, never before `next_block`. A marker inside fenced code is text. A page without markers is split before each
  heading of level 1 to 3 outside fenced code, and a first heading of level 1 that only repeats the title is left out,
  since the page shows its title. A block longer than 100000 characters is cut, at blank lines where it can.
- The title of a page is its `title`, else its first heading of level 1, else its file name. Tags come from `tags` in the
  front matter or the `.underdoc.yaml`, as a list or a line with commas, and are kept as the database keeps them; tags it
  cannot keep are named in the warnings and left out. The export writes them the same way (2026-11-09).
- The whole import is one transaction: it comes in whole or not at all.
- The export warns about a block that would not come back exactly, for example one that holds a line like a marker or a
  code fence it never closes.

## A Git Markdown wiki

A team that keeps its wiki as Markdown files in Git moves in and out without losing anything (T-28). Such a wiki has one
repository per space, pages with flat front matter, a title as the first heading, links between files, and links across
spaces with the name of the space in front (`team:Wiki/x.md`, `abt:<code>:Wiki/x.md`).

```bash
underdoc import --wiki --owner anna ./wiki                        # the spaces underdoc-wiki.yaml names
underdoc import --wiki --ref team --owner anna ./team "Team"      # one repository as one space
underdoc export --wiki ./out                                      # every space that came from a wiki, as it was
```

- **Several spaces** come from a directory with `underdoc-wiki.yaml`, which the export writes the same way:

  ```yaml
  format: 1
  areas:
      - dir: company
        ref: firma
        title: Company
      - dir: dept-xy
        ref: abt:XY
        title: 'Department: XY'
        archived: true
  ```

  `dir` holds the repository of a space, `ref` is the name the other spaces link it by, and `archived` brings the space
  into the archive ([rights.md](rights.md#archived-spaces)). One repository without that file is one space, with the title,
  `--ref` and `--archived` given on the command line. All spaces come in one transaction, so links between them find
  their pages.
- **Nothing is wider to read than before:** the new spaces are visible to their owner only, until rights are given. The
  command line has no session, so no agent ever imports.
- **Folders and pages:** directories become folders, `.md` files pages; a directory and a file of the same name stand
  side by side. A link to a folder means its `übersicht.md`. The directory `.git` is left out; every other file of the
  repository (`.umzuege`, `.gitignore`, `.github/…`) is kept as it is and written back, up to 4 MiB each and 11 MiB per
  space.
- **What a page keeps:** its front matter exactly as written, with values read line by line as the wiki reads them
  (`daten_spalten: "fixed", name` is a value there, though not YAML), the heading that gives its title, the line
  `Tags: #a #b`, which gives its tags where UnderDoc can keep them as they are, the blank lines between the blocks, line ends
  (CRLF where all were), a byte order mark, and Latin-1 where the file was not UTF-8. `type` and `art` give the kind
  (`pagekind.FromTeamWiki`, [page-kinds.md](page-kinds.md)), `description` the description, `geprüft: <code> <date>`
  marks every block checked. `id`, the fields of data pages, network plans, ideas and projects stay in the front matter
  as they were: UnderDoc does not show them yet.
- **Sections the wiki computes** (a heading of level 2 that ends on ` (automatisch)`, up to the next heading of level 1 or
  2) are left out on import, named in the warnings, and never written.
- **Links and embeddings:** a relative link to a page, a link to a folder, a link with the name of a space in front and a
  link `[[…]]` become links to the objects; the moves in `.umzuege` are followed, ten steps at most. `::embed{ref="<id>"}`
  and `:embed{ref="<id>#t2"}` by the `id:` of a page become embeddings of the object and of its part (`#b3.t2`). A link
  that finds nothing, links to files (`datei:…`) and anything in fenced code stay as written; the warnings name what finds
  nothing.
- **The export** writes each link the import made as it was written, while the page and its target lie where they came
  from; a moved page or target, and a link made in UnderDoc, get a relative path, or the name of the space in front. A
  page that moved gets a line `old<TAB>new` in `.umzuege`. Something new gets a lower-case name with hyphens; folders and
  pages keep the name they came with. A changed title, description, kind or tags changes only its line. A page with
  children gets a directory of its name for them.
- **The import checks itself:** it writes every page back as the export would and names each that would not come back
  byte for byte. Mixed line ends are named too; they come back as LF.
- What a page came from is kept in the table `import_sources` with its object. The export of UnderDoc's own format above
  does not carry it yet, so a wiki that went through such a backup comes back in UnderDoc's own form.
- Still to come (T-28): the rights of the wiki and its groups, the files of its store with their descriptions, tags,
  notes and summaries, and the data pages as blocks of UnderDoc.
