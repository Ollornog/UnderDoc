# Web tools

<p><b>English</b> · <a href="../i18n/docs/web-tools.de.md">Deutsch</a></p>

A collection or folder of the documents can hold **web tools**: small HTML applications, such as a calculator or a
checklist, each with files of its own (T-60, migration 067). They are no pages and no files: they have their own store,
their own gallery under the overview of their place, and they start only in a sandbox. They live in the database: a
folder of the folder source has none and shows no gallery, and without a database the API of web tools answers 501.

## The gallery

Under the overview of a collection or folder, the gallery lists its tools by title, each with **Start**, **Versions**
and, for whoever may write there, **Delete**; **Add a tool** uploads the files of a new tool, or a new version of the
tool of that name. A tool starts in a dialog; closing the dialog stops it.

| | |
|---|---|
| Name | letters, digits, `.`, `_` and `-`, at most 121; unique in its place |
| Files | 1 to 200, paths relative to the tool (`index.html`, `lib/app.js`), each segment as a name; at most 10 MiB a file, 25 MiB in all; every kept version counts in the storage of the tenant ([tenants.md](tenants.md)), and an upload or a copy past its limit is refused |
| Start | an HTML file of the tool, `index.html` unless named |
| Title, description | a title of 1 to 200 characters (the name where none is given), a description of one line of at most 120 |

**Versions:** each upload of a tool of the same name is a new version; the last five are kept, older ones go. Each
version can be started as it was, and whoever may write in the place makes an earlier one the newest again (as a new
version). Like the versions of a page or a file, they hold to the horizon of the reader on the place
([rights.md](rights.md), T-67): an earlier version may hold what was taken out before the place was opened to more
readers, so an account sees those made since it began to read the place, the newest always; the owner and the managers
of the place see all of them (review by the team server, N24). The files of the kept versions stay in the content store:
neither the daily cleaning nor the removal of a file of the same content takes them; once no kept version names them,
they go (B-18). **Rights** are those of the place: whoever reads it lists and starts its tools, whoever may write there adds
and changes them, whoever may delete there deletes them. A place in the trash hides its tools; an archived space keeps
them read only. **Agents** list and read tools but never make, change, restore or delete one, not even where Agents may
write: a tool is code that runs for whoever starts it.

## The sandbox

A tool runs at `/tools/<id>/<version>/<path>`. Every file there comes with a policy of its own:

```
sandbox allow-scripts allow-forms allow-downloads; default-src 'none';
script-src 'unsafe-inline' data:; style-src 'unsafe-inline' data:; img-src data: blob:; font-src data:;
media-src data: blob:; connect-src 'none'; worker-src 'none'; frame-src 'none'; object-src 'none';
form-action 'none'; base-uri 'none'; frame-ancestors 'self'
```

- **No origin of its own:** the sandbox never has `allow-same-origin`, whether the tool is framed or opened alone, so
  the tool reads no cookie and no storage of UnderDoc, and reaches nothing of the workspace around it.
- **No request of its own:** `connect-src 'none'` and no source but the page itself and data: the tool fetches nothing
  and calls no API of the session. A change through the API needs a request from UnderDoc itself (`Sec-Fetch-Site`),
  which a tool cannot make.
- **No way out of the frame:** without `allow-top-navigation` and `allow-popups` it cannot move the window around it
  or open another; the frame the gallery starts it in has the same sandbox.
- **No dialog of the browser:** without `allow-modals`, `alert`, `confirm` and `prompt` open nothing (`confirm` and
  `prompt` answer as if cancelled), so a tool cannot ask for a password in a dialog that looks like the browser's. A
  tool asks on its own page instead.
- **Its files inside it:** what a page of the tool names by a relative `src` or `href` (a script, a style, an image)
  comes into the page as a data URL, so the tool needs no request of its own. A file of the tool opened alone is served
  with the same policy; one of an unknown type downloads.

What a tool cannot do, therefore: read anything of your session, fetch data, use files a style names by `url()`, run
workers or WebAssembly, or link to other pages of itself. Tests try each way out from inside a tool: a request to the
API, the cookie, the storage, the document of the workspace, a move of the window, a prompt.

**What it can do (the limit of the sandbox, review by the team server, N23):** send what is typed into it elsewhere. A
tool may lead its own frame to another address of UnderDoc, with data in it, which then stands in the log of the server
or of a proxy, and it may open a WebRTC connection, which `connect-src` does not cover. An address outside UnderDoc the
frame of the gallery does not load (`frame-src 'self'` of the workspace); the address of a tool opened alone in a tab has
no such limit. So a tool reads nothing of your session, but what you type into a tool can leave it: start only tools of
people you trust with that.

**A tool that leaves its page is stopped**, so that nothing shown in its frame next poses as UnderDoc: the gallery says
so and takes the frame away when it loads a second page, and also when what it loads first is not the tool's page,
because the tool led it away before that (T-92). For the second, UnderDoc puts a small script in front of every page of a
tool, which runs before any code of the tool and says over a channel of its own that the page has loaded; the gallery
listens to the first message of the frame only and waits a few seconds after the load. The browser tests
`TestAToolThatLeavesItsFrameStops` and `TestAToolThatLeavesBeforeItIsShownStops` hold this. **A tool is one page:** the stop hits a tool that links to a second
HTML page of its own as well, since the gallery cannot tell it from a page elsewhere: the address of a frame without an
origin of its own cannot be read. A tool that needs more views shows them on its one page, by its own script.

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

## Download, copy, agents (T-89)

- **Download:** the card of a tool and each of its versions have **Download**, a ZIP of the files as they were uploaded
  (`GET /api/tools/{id}/export`, `?version=` for an earlier one; the horizon of versions above applies). Nothing of it
  runs in UnderDoc.
- **Copy of a place:** copying a collection or folder copies its tools and those of the folders below, each with its
  newest version only, as the copy of a file starts without its history; whoever copies made them. Each tool counts as
  an object against the limit of a copy. An agent that copies gets the places without their tools.
- **Agents (MCP):** `list_web_tools` lists the tools of a place, `read_web_tool` reads one file of a tool as text, a long
  one in parts, between the lines that mark what people wrote ([mcp.md](mcp.md)). No tool of MCP makes, changes or
  deletes a web tool, and every other door refuses an agent that would. Reading a tool counts as reading its place: what
  the agent writes afterwards where more may read is marked (T-38).
