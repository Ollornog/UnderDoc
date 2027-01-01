# Lists

<p><b>English</b> · <a href="../i18n/docs/lists.de.md">Deutsch</a></p>

A **list** is a table of the documents with typed fields and rows ([ADR-27](../backlog/ADR-27-database-tables.md)): an
object like a page, in a collection or folder. It has its place, rights, trash and search entry, found by its title and
the text of its rows ([search.md](search.md#what-is-found)). Lists are the module `lists` ([modules.md](modules.md)),
which is **off by default**: an administrator switches it on.

## In the workspace

**New** in a collection or folder offers a list; it opens as a grid in its window (T-108). The grid shows 500 rows at
first and more on request.

- **Add a field** with a name and a type; for a choice field, the choices separated by commas.
- **Add a row** and **Edit** open the row in a form. Only what was changed is written; if someone else changed the row
  meanwhile, the form says so and nothing is written.
- **Delete** asks in place; the row goes to the [trash of the list](#the-trash-of-a-list).
- A click on the head of a column sorts by it, a second turns the order round, a third brings back the order of the list.
- The inputs below the heads filter the rows, confirmed with Enter or by leaving them.
- **Rename** in the head of a column gives the field a new name, and a choice field its choices (T-140); its type stays.
  **←** and **→** move it, and **Delete** asks in place first; the field goes to the trash of the list with its values.
- **Trash (n)** shows what was deleted, by whom and when, each with **Restore**; **Empty the trash** asks in place and is
  there for whoever may delete the list.
- One list open in two windows keeps its own order and filters in each (T-142); a change in one shows in both.

Whoever may only read the list sorts and filters it and is offered no way to change it, its fields included.

## Fields and values

| Type | A value in the API |
|---|---|
| `text` | a string of up to 10,000 characters |
| `number` | a number |
| `date` | `"2027-01-15"` |
| `checkbox` | `true` or `false` |
| `rating` | a whole number from 0 to 10 |
| `select` | one of the choices of the field |
| `multiselect` | a list of choices, each once |
| `person` | the ID of an account of the tenant |

A list has up to 100 fields and 200,000 rows, a select field up to 200 choices. The type of a field stays; its name and
choices can change. A choice taken away stays in the rows that have it until they are changed.

Every version of a row is kept. A deleted row or field waits in the [trash of the list](#the-trash-of-a-list), and
deleting the list for good takes everything.

## The trash of a list

Deleting a row or a field moves it into the trash of the list (T-184). What lies there is shown nowhere else: not in the
rows, their history or their hints, not in a copy, an export or a backup.

- **Restore** brings a row back with every version and its hint of AI, and a field with its values in every row and
  every version, also in the versions made while it was away, and with its hint. A field whose name another field took
  meanwhile comes back after one of them is renamed.
- **The time.** It goes for good after 30 days, which whoever runs the instance sets with `UNDERDOC_LIST_TRASH_DAYS`.
  The trash of a list in an archived space waits, and the time archived does not count; so does the trash of a list
  that lies in the trash itself.
- **Empty the trash** takes everything in it that the person sees for good, up to the moment they saw it.
- **Who.** Whoever may change the list sees the trash, deletes and restores; emptying needs the right **delete** as well,
  in the browser. An agent deletes too, with a hint of its own (see [changes by agents](#changes-by-agents)), but
  neither sees, restores nor empties the trash. Where [only agents write](rights.md#who-writes-here), a person sees the
  trash and checks and takes back what an agent deleted; what a person deleted there stays, and nobody but an agent
  deletes. Somebody who began to read the list after something was deleted neither sees nor restores it (T-67).
- **Take back.** Taking back a row or a field an agent added puts it into the trash too, as the person deleted it,
  with its hint; restoring it brings it back as it was (T-185).

## Rights

The rights are those of the list ([rights.md](rights.md)): whoever reads it reads its fields, rows and the history of
the rows (from the moment they began to read it, where history is not given along), whoever may write it changes fields
and rows. **Agents add and change fields and rows with the hint of AI** ([below](#changes-by-agents)) and delete none;
making, renaming or deleting a list follows the rules of every object. A link shares a list
only to comment or edit, with an account; a visitor without one sees no rows.

Rows and their history count in the storage of the tenant, those in the trash too until they are gone for good. Over its
limit no row is added or changed; deleting works, and emptying the trash frees what it held.

**Known limit of the search:** one list gives the index at most 1 MiB of values, its first rows first. What the rows
after that hold is not found, and nothing says so.

## Changes by agents

An agent (OAuth, a key, an app password) adds and changes rows and fields where its person may write and the space lets
agents in (T-129, [ADR-33](../backlog/ADR-33-ai-documentation-and-human-documentation.md)), as it writes blocks of a page:
through the API, or through the MCP tools `read_list` and `change_list` while the module is on (T-153,
[mcp.md](mcp.md#tools)). It also moves fields and puts rows and fields into the trash of the list (T-185).

- **The hint.** Each row and field an agent added or changed shows *Added by AI, not checked* or *Changed by AI, not
  checked*, for whom the agent worked and when, in words in the grid; a changed row names what it held before, a renamed
  field its name before. The bar of the grid counts the rows with a hint. Every version of a row knows whether an agent
  wrote it (`agent` in its history, taken from the sign-in of the request, migration 117).
- **Checked and Take back.** Whoever may change the list, in the browser, marks a change *Checked* (the hint goes, the
  values stay) or takes it back: a row gets the values before as a new version of the person, a row the agent added goes,
  a field gets its name and choices back, and a field the agent added goes while no row holds a value in it (else the
  person deletes it). Both name the change they saw (`{"version": n}`); a newer one is refused (409). Values older than
  the horizon of the person (T-67) are neither shown nor brought back. A person's own change of a row or field ends its
  hint; one that changes nothing leaves it.
- **Deleting and moving.** An agent moves a field and puts a row or a field into the [trash of the
  list](#the-trash-of-a-list) (T-185). An order carries no hint, it changes neither a name nor a value. A deletion shows
  *Deleted by AI, not checked* in the trash, the bar of the grid counts them, and the search filter *AI changes to
  check* names the list; **Checked** lets it stay in the trash with no hint, **Take back** restores it. Whether an
  agent deleted it is taken from the sign-in of the request (`deleted_agent`, migration 149). Both are writing the
  list: a deny of **write** for the group Agents on the list or a place above, a place of [people
  only](rights.md#who-writes-here) and a reviewed place keep an agent from them. An agent restores nothing and does not
  empty the trash.
- **Reviewed places.** In a [reviewed place](page-kinds.md#reviewed-folders) an agent changes no list, and a list it copies
  there with fields or rows is refused when the copy is saved.
- **Copies.** Copying is no check: the copy of a list keeps the hints, each row and field new in the copy; a copy an agent
  makes marks every row and field (T-128).
- **To check.** A list with a hint is found by the filter *AI changes to check* of the search (T-152), for whoever reads
  it, while the module is on. The [inbox](page-kinds.md#the-inbox) lists it once for whoever may change it (T-169).

## The API

A list is made as any object of a module, and renamed, moved, copied and deleted as any object. A copy takes the fields
and the rows as they stand, without their history.

| Request | What it does |
|---|---|
| `POST /api/objects` `{"kind":"list","title":"Orders","parent":"<id>"}` | makes a list |
| `GET /api/lists/{id}?offset=0&limit=500` | title, fields, a page of rows, the total, `canWrite`, `canCheck`, `marked` and the hint of AI as `ai` on rows and fields |
| `…&sort=<field>&desc=1&filter=<field>:<value>` | the rows sorted by a field and filtered, `filter` once for each |
| `POST /api/lists/{id}/fields` `{"name":"Item","type":"text","choices":[]}` | adds a field |
| `PATCH /api/lists/{id}/fields/{field}` `{"name":"Article"}` | changes name or choices |
| `DELETE /api/lists/{id}/fields/{field}` | moves a field into the trash of the list |
| `POST /api/lists/{id}/fields/{field}/move` `{"after":"<field>"}` | puts a field after another, first with `""`; not by an agent |
| `POST /api/lists/{id}/rows` `{"values":{"<field>":"Cable"}}` | adds a row |
| `PATCH /api/lists/{id}/rows/{row}` `{"version":1,"values":{"<field>":null}}` | changes the values named; `null` takes one out |
| `DELETE /api/lists/{id}/rows/{row}` | moves a row into the trash of the list |
| `GET /api/lists/{id}/trash?offset=0` | the trash: a page of rows, `rowCount`, the fields, `days`, `canEmpty` and `now` |
| `POST /api/lists/{id}/trash/rows/{row}/restore`, `…/trash/fields/{field}/restore` | brings a row or a field back |
| `POST /api/lists/{id}/trash/rows/{row}/check`, `…/trash/fields/{field}/check` | marks a deletion by an agent as checked; it stays in the trash (T-185) |
| `POST /api/lists/{id}/trash/empty` `{"before":"<now>"}` | takes for good what was in the trash at that reading |
| `GET /api/lists/{id}/rows/{row}/history` | the versions of a row, the newest first, each with `agent` |
| `POST /api/lists/{id}/rows/{row}/check` `{"version":3}` | marks the change of agents of a row checked |
| `POST /api/lists/{id}/rows/{row}/takeback` `{"version":3}` | takes it back |
| `POST /api/lists/{id}/fields/{field}/check`, `…/takeback` `{"version":1}` | the same for a field |

A filter on a text keeps the rows that contain it, whatever the case; on several choices those that include it; on any
other field those that have exactly this value. A check box never ticked counts as not ticked. Rows without a value come last in either direction.

A change of a row names the version it was made against; if the row changed meanwhile the answer is 409 and nothing is
written.

## Export and backup

The trash of a list is in no export and no backup, as the trash of objects is not. In the export of the command line a list is a directory with `.underdoc.yaml` and `.underdoc-list.json`
([export.md](export.md)): its fields, its rows with their history, people by their login. The backup also carries which
version of a row an agent wrote (`"agent": true`) and the open changes of agents (T-151): `open` on a row with `base` (the
version before, `null` where an agent made the row), `head`, `for` by login, `at` and `wider`, and `open_fields` for the
fields with `made`, `name` and `choices` before. A restore keeps them, so a person still checks or takes them back; a
version before that the backup does not hold keeps the hint on the row as it stands, and the restore names it. A restore brings all of it; a
plain `underdoc import` brings the rows as they stand, as it brings pages. Every value goes through the same checks as
in the API; a person who has no account there is left out and named. The zip of the web leaves lists out, as every
object of a module, and names them in `.left-out.txt`.
