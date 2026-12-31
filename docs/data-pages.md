# Data pages and automatic sections

<p><b>English</b> · <a href="../i18n/docs/data-pages.de.md">Deutsch</a></p>

A page can show the rows of CSV files and other spreadsheets of the files as a table, and every page shows what links to
it and where it is used (T-30, ADR-27). Both are computed when the page shows, for whoever reads it, and never stored in
its text or exported: what a reader may not read is in neither.

## A data table

A data table is a block of its own, a fenced code block of the language `data`. Each line is a key and its value, kept
word for word, so an import and an export give back what they read (T-28):

````markdown
```data
source: underdoc:7k2m9q4x1c
title: Routers
filter: Typ=Router | Standort Name="Haus | C" & Typ!=Switch
columns: Name, Standort Name
```
````

| Key | Holds |
|---|---|
| `source` | the file, by its address (`underdoc:<id>`, also `<id>` or `/o/<id>`); `file:<name>` is a file an import has not found yet; a space, folder or page, or `pages`, for its pages ([below](#pages-as-a-source)) |
| `title` | the caption of the table |
| `filter` | which rows show, in one line (below); all without it |
| `columns` | the columns, apart by commas, in their order; all columns of the file without it |
| `sort` | the order of the rows that pass, before the limit: columns apart by commas, the first deciding first; `Column` rising, `-Column` falling, `Column=value` those rows first; numbers as numbers, else text without case, empty cells last (T-196); in the order of the file without it |
| `key` | the column whose cells are the keys of the records of an outside system that a column `<system>:<field>` reads; the first column without it |
| `sources` | instead of `source`: several files joined into one table (below) |

Other keys are kept as they are and written back, so a later version or an importer can add its own.

**The file:** a CSV or TSV file (UTF-8 with or without a byte order mark, else Windows-1252; the separator, comma,
semicolon or tab, from the first line), or a workbook (`.xlsx`, `.xlsm`, `.ods`): its first visible sheet, the first row
the head ([tables.md](tables.md)). Column names are matched as a team wiki matches them (T-189): in lower case and by
their letters a to z and digits alone, so `Raum-Nr.` finds `raum nr`; a name with none of them is matched in lower case
as it is.

**The filter** is one line:

| Condition | Holds when the cell |
|---|---|
| `Column=value` | is the value |
| `Column!=value` | is not the value |
| `Column~value` | holds the value |
| `!Column` | is empty |
| `Column` | is not empty |

`|` is or, `&` is and, and `&` binds closer: `A=1 | B=2 & C` is `A=1`, or `B=2` and `C` not empty. Case and the spaces
around a cell do not count. A value with `|`, `&`, `=` or `~` stands in double quotes, `""` is a quote inside them.

**Columns** are names of columns of the file, a fixed text in double quotes (`"Office"`, the same in every row), or a
field of an outside system as `<system>:<field>`: the field of the record whose key stands in the column `key` of the
row, read from the source of that name for the reader of the page ([connectors.md](connectors.md), T-31). A reader sees
only the values of records the outside system names them for; a source they may not use, and one that is not there,
leave the column empty with the same sentence; one that does not answer in its time says so. Only the rows that show
are asked for, once per column. With the module Sources off, the column stays empty and the table says that the system
is not connected. A filter takes the columns of the file only, so it cannot name such a column; the table says the file
has no column of that name.

**Joined files:** `columns` names the columns of the table, and each entry of `sources` names its file, its filter and
its columns in the same order, so files with other names for the same thing make one table:

````markdown
```data
title: All devices
columns: Device, Address, Place
sources:
  - source: underdoc:7k2m9q4x1c
    filter: Status!=retired
    columns: Hostname, IP, "Office"
  - source: underdoc:2b8n5r6w3d
    columns: name, ip, "Store"
```
````

At most 9 files join one table. Each entry orders its own rows with its own `sort`.

**What shows:** the title, the table (at most 1000 rows in a page, as a team wiki shows, at most 20 through MCP), how many rows pass in all, and
a word for what is missing: a column the file does not have, a column of an outside system, a source the reader cannot
read. A file the reader may not read shows **no row and the same words as a file that is not there**, so a table never
tells whether a file exists. The rows show as text, never as HTML.

**An export from outside** replaces the file in place: a service account (ADR-35) that is allowed only that file uploads
a new version of it (`POST /api/uploads` with `"file": "<id>"`). The old version stays among the versions of the file,
and every data table that names the file shows the new rows. Allowed only the file, the account reads no page and makes
no other file.

## Pages as a source

A data table whose source is a space, a folder or a page, by its address, lists the pages below it, down to 20 levels;
`source: pages` lists the pages of every space the reader reads, the archived ones left out (T-196, ADR-47). Each page
is a row, its fields the columns ([network-plans.md](network-plans.md#fields)):

| Column | Holds |
|---|---|
| `title` | the title, a link to the page (through MCP its address behind it) |
| `owner`, `progress`, `next_step`, `status`, `category`, `by` | the fields of the page |
| `plus`, `plus_names` | how many back the page, and who |
| `description`, `kind` | the description and the kind of the page |
| `folder`, `space` | the title of the folder or page it lies in, and of its space, where the reader reads them |
| `changed` | the day it last changed (UTC) |
| `place` | where it stands in the tree, as text that sorts as the tree does: to order by (`sort: -place`, the last first), not to show |
| *a reference field*, such as `customer` | the pages the page names by that field ([below](#reference-fields)), apart by commas: the title of each the reader reads, else the name the page wrote |

Without `columns` the table shows all of them. A reference field no page the reader reads holds yet is an empty column,
not a note. The filter, the order and the columns are those of every data table;
a blank, `_` or `-` in a name does not count, so `next step` is `next_step`. Who does what, across every space, without
what is done:

````markdown
```data
source: pages
title: Who does what
columns: title, owner, progress, next_step
filter: owner & status!=done
sort: owner, title
```
````

`status!=done` lets pages without a status pass too; `status & status!=done` leaves them out.

**Rights:** the database decides every page for the reader of the page, before the limit and before any count, with
the rights of every other way (an agent where Agents may not read, or that its person lets read nothing, gets nothing;
another tenant never). A page the reader may not read is in no row and in no count, also in a folder the reader reads,
and the title of a folder the reader may not read stays empty. A place the reader may not read gives the same words as
one that is not there. A page by its link (share) shows no list of pages, only a sentence: the link would show the
maker's pages to whoever holds it.

**Limits and cost:** one query looks at the first 2,000 pages by title the reader reads; more says so, and a folder as
the source narrows it. The table is computed on every showing, nothing is kept (ADR-47). The pages an agent gets listed
count as read for its next write (T-38).

**Through MCP** the tool `query_pages` takes `source`, `filter`, `columns`, `sort` and `offset` and answers the same
rows, 20 at a time with the total, for whom the agent acts ([mcp.md](mcp.md)).

## Reference fields

A page names other pages by a field of its own (T-195, ADR-48): a case its customer and its region, say. Which fields
there are is not UnderDoc's to say; a field is any short name of lower case letters, digits and `_` that is no column of
its own above (`customer`, `region`, `site`). The fields of a page keep them as `refs`, each with its `key`, the page it
names by its ID (`to`) and the name as the page wrote it (`name`), which stays alone where no page was found. They are
set with the other fields (`PUT /api/pages/<id>/fields`, MCP `set_front_matter`); a list not named keeps the stored
one, an empty list removes them. Who sets them names anew only pages they may read; what the page named before stays,
whoever changes another field. No name is taken from a title.

- **On the page named:** a section *Pages that name this as customer* per field lists the pages that name it, the last
  in the tree first (a wiki keeps its cases in folders by year and files by number, so the newest first; a change of a
  page does not reorder them), each with its status and description, at most 200 per field. Only the pages the reader
  may read, decided before the limit, so none is counted that the reader may not read.
- **All of them:** a data table of pages with the field as its filter, such as the list of every case:

  ````markdown
  ```data
  source: pages
  filter: customer
  columns: title, customer, status, description
  sort: -place
  ```
  ````

- **The check:** the code `REF` names on the page and in the list of problems a reference that finds no page at all:
  one with a name alone, or one whose page is gone, not even in the trash. One that names a page the reader may not read
  is no finding, so the check tells nothing of that page ([page-kinds.md](page-kinds.md#the-check-at-write-time)).
- **The import** of a team wiki reads them from the front matter as its manifest says ([export.md](export.md#reference-fields)).
  A reference by ID to a page outside the import stays only as the browser sets one, a page the owner of the imported
  page reads, in any space; otherwise only its name stays, with a warning (B-43).

### The cases of a person

The page of a person lists the cases the person takes part in (T-200, ADR-48): the cases that name the person's short
name or link the page. Its field `participants` says how: `code`, the short name (letters and digits of any script, no
space, at most 40); `cases`, the folder of the cases as `underdoc:<id>`, in the same space as the page, one the writer
reads; and `depth`, how many levels below that folder a case lies (2 for cases in folders by year). It is set as the
other fields (`PUT /api/pages/<id>/fields`, MCP `set_front_matter`) and, like `refs`, stays when not named; an empty one
`{}` removes it. An import keeps it only so too: a folder of the import itself, or one that is there, that the owner of
the page reads, in its space (review of T-200).

- **What a case is:** a page at that depth. A large case is a folder at that depth: it counts by its first page, its
  overview, and not by the pages after it or below a page. A page one level too high or too deep is no case.
- **Names the short name:** the short name as written, upper and lower case as they are, with no letter or digit of
  any script right before or after it, anywhere in the title, the description, the fields or the text of the case,
  code blocks, link texts and addresses included. `(ABCD)`, `ABCD_` and `ABCD-x` name ABCD; `XABCD`, `ABCD2` and `ÄABCD`
  do not.
- **Links the page:** any link of the case to the page of the person, as *Links here* counts them.
- **The section** *Cases with participation* says under its heading which short name it looks for, and lists each case
  once, the last in the tree first, with status and description, at most 200, decided for the reader before the limit:
  no case the reader may not read is in a row or a count. It is computed whenever the page shows, so a case written
  after an import counts as one that came with it. Without a case there is no section.
- **The import** of a team wiki marks the person pages as its manifest says ([export.md](export.md#people-and-their-cases)).

## Automatic sections

Below its text, a page shows sections the server computes for its reader, each named with *(automatic)* and left out
when empty:

| Section | Lists |
|---|---|
| Network plan | on a page whose fields name the files of a network plan: tables and a diagram, the target against the actual plan ([network-plans.md](network-plans.md)) |
| Records that link here | pages of the kind record that link to this page: the cases of a customer or a person |
| Pages that name this as *field* | the pages whose reference field names this page, the last in the tree first ([above](#reference-fields)) |
| Cases with participation | on the page of a person: the cases that name its short name or link it, the last in the tree first ([above](#the-cases-of-a-person)) |
| Links here | the other pages that link to this page |
| Embedded in | the pages that embed this page or a part of it |
| Embedded content | what this page embeds |
| More pages in this folder | on a page of the kind overview: the pages beside it that it neither links to nor embeds |
| Pages per tag | on a page of the kind overview: the pages with tags below its folder, by tag |
| *the name of a folder* | on a page of the kind overview or register whose field `lists` turns them on: a table per folder below of its pages with category, by, plus and status, the ideas and projects of a team wiki ([network-plans.md](network-plans.md#tables-of-ideas-and-projects)) |

A link is `/o/<id>` or `underdoc:<id>` in the text of a block, after a bracket, an angle bracket, a space or the start of
a line, also with the scheme and host before `/o/` (`page_links`, migration 049). A trigger of the database keeps them for
every way a block is written, and the migration found those of the blocks there were. A page that links to itself is
not listed.

Through MCP, `read` counts the data tables and the automatic sections of a page in one line; with `automatic: true` it
adds them, inside the border, as they hold what people wrote, at most 20 rows or entries each ([mcp.md](mcp.md)). The
rows of a data table read so count as read for the next write (T-38).

An import drops the automatic sections a wiki wrote into its pages, and an export never writes them (T-28).

## Finding the way (T-29)

The workspace is the base: the tree of collections, folders and pages in the second and third column, and the document
in its window. Around it:

- **The path** above the title links each place above a page, from its collection down; a click opens that place.
- **A folder or collection shows its overview on top**: the page of the kind `overview` inside it, read only, with its
  description and a link to open it, then what lies inside. Without one, it says that a page of the kind overview would
  show there (the check of a folder with two pages and none warns, `OVERVIEW`, [page-kinds.md](page-kinds.md)).
- **The description** of a page shows below its title as its summary; front matter and IDs stay out of the page (the
  source view shows the file as it is).
- **The contents** beside a page (*Contents: side* in its settings) indent sub sections and mark the section the reader
  is in: the last whose heading passed a line a little below the top of the window, as C22's table of contents does; the
  menu of sections marks it too.
- **Used in:** a page lists where it is embedded and who links to it in its automatic sections; a file lists below its
  versions the pages that embed its tables, link to it or read it as a data table, among those the reader reads.
