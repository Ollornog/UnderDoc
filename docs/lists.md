# Lists

A **list** is a table of the documents with typed fields and rows ([ADR-27](../backlog/ADR-27-database-tables.md)): an
object like a page, in a collection or folder. It has its place, rights, trash and search entry by its title. Lists are
the module `lists` ([modules.md](modules.md)), which is **off by default**: an administrator switches it on.

## In the workspace

**New** in a collection or folder offers a list; it opens as a grid in its window (T-108). The grid shows 500 rows at
first and more on request.

- **Add a field** with a name and a type; for a choice field, the choices separated by commas.
- **Add a row** and **Edit** open the row in a form. Only what was changed is written; if someone else changed the row
  meanwhile, the form says so and nothing is written.
- **Delete** asks in place.
- A click on the head of a column sorts by it, a second turns the order round, a third brings back the order of the list.
- The inputs below the heads filter the rows, confirmed with Enter or by leaving them.

Whoever may only read the list sorts and filters it and is offered no way to change it. Renaming, deleting and reordering
fields is in the API only.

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

Every version of a row is kept. Deleting a row deletes its history, deleting a field takes its values out of every row
and every version, and deleting the list for good takes everything.

## Rights

The rights are those of the list ([rights.md](rights.md)): whoever reads it reads its fields, rows and the history of
the rows (from the moment they began to read it, where history is not given along), whoever may write it changes fields
and rows. **Agents read lists and change no field or row**, since such a change has no mark to check yet; making,
renaming or deleting a list follows the rules of every object. A link shares a list
only to comment or edit, with an account; a visitor without one sees no rows.

Rows and their history count in the storage of the tenant. Over its limit no row is added or changed; deleting works.

## The API

A list is made as any object of a module, and renamed, moved, copied and deleted as any object. A copy takes the fields
and the rows as they stand, without their history.

| Request | What it does |
|---|---|
| `POST /api/objects` `{"kind":"list","title":"Orders","parent":"<id>"}` | makes a list |
| `GET /api/lists/{id}?offset=0&limit=500` | title, fields, a page of rows, the total and `canWrite` |
| `…&sort=<field>&desc=1&filter=<field>:<value>` | the rows sorted by a field and filtered, `filter` once for each |
| `POST /api/lists/{id}/fields` `{"name":"Item","type":"text","choices":[]}` | adds a field |
| `PATCH /api/lists/{id}/fields/{field}` `{"name":"Article"}` | changes name or choices |
| `DELETE /api/lists/{id}/fields/{field}` | deletes a field |
| `POST /api/lists/{id}/rows` `{"values":{"<field>":"Cable"}}` | adds a row |
| `PATCH /api/lists/{id}/rows/{row}` `{"version":1,"values":{"<field>":null}}` | changes the values named; `null` takes one out |
| `DELETE /api/lists/{id}/rows/{row}` | deletes a row |
| `GET /api/lists/{id}/rows/{row}/history` | the versions of a row, the newest first |

A filter on a text keeps the rows that contain it, whatever the case; on several choices those that include it; on any
other field those that have exactly this value. A check box never ticked counts as not ticked. Rows without a value come last in either direction.

A change of a row names the version it was made against; if the row changed meanwhile the answer is 409 and nothing is
written.

## Export and backup

In the export of the command line a list is a directory with `.underdoc.yaml` and `.underdoc-list.json`
([export.md](export.md)): its fields, its rows with their history, people by their login. A restore brings all of it; a
plain `underdoc import` brings the rows as they stand, as it brings pages. Every value goes through the same checks as
in the API; a person who has no account there is left out and named. The zip of the web leaves lists out, as every
object of a module, and names them in `.left-out.txt`.
