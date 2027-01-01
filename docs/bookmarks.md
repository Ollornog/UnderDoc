# Bookmarks

<p><b>English</b> · <a href="../i18n/docs/bookmarks.de.md">Deutsch</a></p>

The module **Bookmarks** (`bookmarks`, off by default, [ADR-38](../backlog/ADR-38-one-small-interface-for-modules.md))
adds the kind of object **bookmark** to the documents (M-25, T-118, T-119). A bookmark is an object of the tree as a page
is: it has a title, tags and a place, is shared, moved, duplicated (with its address, B-49) and deleted as any object, and lies in a collection, a folder or
the private notes of a person. It holds nothing inside. What makes it a bookmark is its address and a description.

- **Nothing of the linked site is loaded**: no preview, no icon, no title fetched from it. UnderDoc keeps what the person
  typed or what the browser's file said, nothing else.
- **An address is a plain web link**: `http` or `https`, no user name or password in it, at most 4096 characters. A
  `javascript:`, `data:`, `file:` or `place:` address is refused, by the API and by the table itself. The description has
  at most 4000 characters.
- **Switched off**, bookmarks are gone from the tree, the search and their doors (404), and nothing of them is touched;
  switched on again they are there as they were.

## In the workspace

New at a collection or folder makes a bookmark (the group Modules). It opens in a tab: its address as a link that opens
the site in a new tab, without telling the site where it came from (`rel="noopener noreferrer"`, no referrer), its
description as text, and a form to change both. The gear of
a collection, folder or page exports the bookmarks below it and imports a file of a browser below it, then opens the
folder the import made (`internal/web/modassets/bookmarks/script.js`).

## The API

A bookmark is made as any object of a module, `POST /api/objects` with `{"kind":"bookmark","title":…,"parent":…}`, and
gets its address afterwards. Its title and tags change as those of any object.

| Door | What |
| --- | --- |
| `GET /api/bookmarks/{id}` | the bookmark: title, address, description, tags, when the browser made it |
| `PUT /api/bookmarks/{id}` | `{"url":…,"note":…}`: its address and description, for who may change it |
| `POST /api/objects/{id}/import-bookmarks` | a file of a browser as a form (`file`, `title`), see below |
| `GET /api/objects/{id}/bookmarks` | the bookmarks below an object as a file browsers import |

## Import and export

Every browser exports its bookmarks as one HTML file of the Netscape format. **Import** (New at a collection, folder or
page) makes one folder under that place with the folders and bookmarks of the file, in their order, with their tags and
the date they were made.

- It is refused as every import into a place is (`MayImportInto`, as for a zip of Markdown, [docs/export.md](export.md)):
  only who may create there imports, never an agent or an app password, never a visitor of a share link; the folder
  inherits the rights of its place, and nothing of the file grants a right.
- A link the person reads already as a bookmark, or that came earlier in the file, is left out and counted as known; two
  addresses are the same link if they differ only by the fragment or a slash at the end.
- A link that is no plain web link (`javascript:`, `place:`, `data:`, one with a password) is left out and named.
- A folder without a title is called "Untitled folder", a bookmark without one gets its address; control characters
  are dropped, and a tag that is none here is left out, the bookmark and its other tags are not.
- **Limits** stop a hostile file before anything is made: 20 MiB, 5000 entries, folders 16 deep, titles of 200 and
  descriptions of 4000 characters, 32 tags of 64 characters.

**Export** writes the bookmarks below an object the person reads as such a file, its folders as folders; pages and
everything else that is no bookmark are left out, a folder only where it holds a bookmark. The file is sent to be saved,
never shown as a page of UnderDoc (`Content-Security-Policy: sandbox`). Exported and imported again into an empty place,
it is the same file.

## Backup

UnderDoc's own backup (`underdoc export`, [docs/export.md](export.md#layout)) carries each bookmark as an object of its
collection, with kind, title, description and tags, and its address, description and date in `.underdoc-bookmarks.json`
beside it, in collections and private notes alike. A restore gives each its address again, also where the object gets a
new ID; one that is no plain web link comes without an address and is named. The zip of the web carries the objects
without their addresses; to take bookmarks to a browser, use the export above.
