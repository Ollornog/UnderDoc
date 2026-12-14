# Web tools

<p><b>English</b> · <a href="../i18n/docs/web-tools.de.md">Deutsch</a></p>

A collection or folder of the documents can hold **web tools**: small HTML applications, such as a calculator or a
checklist, each with files of its own (T-60, migration 067). They are no pages and no files: they have their own store,
their own gallery under the overview of their place, and they start only in a sandbox.

## The gallery

Under the overview of a collection or folder, the gallery lists its tools by title, each with **Start**, **Versions**
and, for whoever may write there, **Delete**; **Add a tool** uploads the files of a new tool, or a new version of the
tool of that name. A tool starts in a dialog; closing the dialog stops it.

| | |
|---|---|
| Name | letters, digits, `.`, `_` and `-`, at most 121; unique in its place |
| Files | 1 to 200, paths relative to the tool (`index.html`, `lib/app.js`), each segment as a name; at most 10 MiB a file, 25 MiB in all |
| Start | an HTML file of the tool, `index.html` unless named |
| Title, description | a title of 1 to 200 characters (the name where none is given), a description of one line of at most 120 |

**Versions:** each upload of a tool of the same name is a new version; the last five are kept, older ones go. Each
version can be started as it was, and whoever may write in the place makes an earlier one the newest again (as a new
version). **Rights** are those of the place: whoever reads it lists and starts its tools, whoever may write there adds
and changes them, whoever may delete there deletes them. A place in the trash hides its tools; an archived space keeps
them read only. **Agents** list and read tools but never make, change, restore or delete one, not even where Agents may
write: a tool is code that runs for whoever starts it.

## The sandbox

A tool runs at `/tools/<id>/<version>/<path>`. Every file there comes with a policy of its own:

```
sandbox allow-scripts allow-forms allow-modals allow-downloads; default-src 'none';
script-src 'unsafe-inline' data:; style-src 'unsafe-inline' data:; img-src data: blob:; font-src data:;
media-src data: blob:; connect-src 'none'; worker-src 'none'; frame-src 'none'; object-src 'none';
form-action 'none'; base-uri 'none'; frame-ancestors 'self'
```

- **No origin of its own:** the sandbox never has `allow-same-origin`, whether the tool is framed or opened alone, so
  the tool reads no cookie and no storage of UnderDoc, and reaches nothing of the workspace around it.
- **No request:** `connect-src 'none'` and no source but the page itself and data: the tool calls no API of the session
  and loads nothing from anywhere. A change through the API needs a request from UnderDoc itself (`Sec-Fetch-Site`), which a
  tool cannot make.
- **No way out:** without `allow-top-navigation` and `allow-popups` it cannot move the window around it or open
  another; the frame the gallery starts it in has the same sandbox.
- **Its files inside it:** what a page of the tool names by a relative `src` or `href` (a script, a style, an image)
  comes into the page as a data URL, so the tool needs no request of its own. A file of the tool opened alone is served
  with the same policy; one of an unknown type downloads.

What a tool cannot do, therefore: fetch data, use files a style names by `url()`, run workers or WebAssembly, or link
to other pages of itself. Tests try each way out from inside a tool: a request to the API, the cookie, the storage, the
document of the workspace, a move of the window.

## From a team wiki

The import of a team wiki (T-28, [export.md](export.md#the-file-store-of-a-wiki)) makes each tool of the store of a
space (`tools/<name>/…`) a web tool of the collection of that space: its title and description from
`tools/.meta/<name>.json`, each earlier version from `tools/.archiv/<name>/<YYYYMMDD-hhmmss>/` at that time. It keeps
all the versions it brings; the limit of five holds from the next upload on. The export writes the tools back where they
came from, the records as they came where nothing they say changed; a version made in UnderDoc pushes the one before
into `tools/.archiv` under its time. A tool that cannot be a web tool (no `index.html`, a name or path as above not
taken, too large) comes in as files of the store, as before, and the import names it.

UnderDoc's own backup carries the tools with every version in the manifest of the files and brings them back into their
places ([files.md](files.md#backup)).

## Not yet

The export of a tool as an attachment, reading tools through MCP (list and read; agents never start or change one) and
a copy of a place with its tools follow.
