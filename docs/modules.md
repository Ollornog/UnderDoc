# Modules

<p><b>English</b> · <a href="../i18n/docs/modules.de.md">Deutsch</a></p>

Every module of UnderDoc can be switched on and off ([ADR-25](../backlog/ADR-25-modules-and-profiles.md)). Today there
are ten: **Documents** (collections, folders and pages with comments, embeddings, tags, attachments, the trash and the
folder source), **Files** (the view Files of [docs/files.md](files.md): its roots, files with versions, uploads),
**Time tracking** (EightPerDay below `/time/`, [docs/time-tracking.md](time-tracking.md)), **Sources** (outside
systems searched and read through connectors, [docs/connectors.md](connectors.md)), **Lists** (native tables with typed
fields, [docs/lists.md](lists.md)), **Search learning**
(`search-learning`, synonyms and related searches learned from use, [docs/search.md](search.md#learning-from-use)),
**Bookmarks** (the kind bookmark, with an import and an export for browsers, [docs/bookmarks.md](bookmarks.md)),
**News** (feeds each person subscribes to, [docs/news.md](news.md)), **AI** (`ai`, answers with their sources from a
model the administrators set up, [docs/ai.md](ai.md)) and **Saved searches** (`saved-searches`, the kind saved search,
a query that runs again with the rights of who opens it, [docs/search.md](search.md#saved-searches)). All but the first two are off by default. The modules of the
later milestones join them; a new built-in module is off by default, and an administrator switches it on.

## Who switches what

| Who | Where | What |
|---|---|---|
| Whoever runs the instance | `UNDERDOC_MODULES` | Which modules are allowed at all, and which are on by default. |
| The hoster | Hoster administration, per tenant | Which of those a tenant may use (default: all). |
| The administrator of a tenant | Profile › Modules › Switch modules (`/admin/modules`) | Which of those are on for the tenant. |
| Each user | Profile › Modules › Hide modules for me (`/account/modules`) | Which of those that are on they do not want to see. |

`UNDERDOC_MODULES` names modules separated by commas, each allowed and on by default, or with `:off` allowed but off by
default; a module not named is not allowed. Empty allows every module with its own default. An unknown name stops the
start.

```bash
UNDERDOC_MODULES=documents          # Documents on; Files not allowed
UNDERDOC_MODULES=documents,files:off # both allowed, Files off until a tenant switches it on
UNDERDOC_MODULES=documents,files,time:off # all three allowed, Time tracking off until a tenant switches it on
```

## What off means

- **Nothing is deleted.** Switched on again, a module has everything back as it was.
- **No route:** every address of the module answers 404, as one that never was, the API included.
- **No entry:** the workspace shows nothing of it (`/api/state` lists no collections without Documents).
- **No job:** its background work does not run for that tenant (Documents: the trash does not empty itself; Files: no
  versions are thinned, no blobs collected, no uploads expire).
- **Hidden is not off:** what a user hides is gone from their workspace only; addresses and embeddings of it still
  answer, and the others see it.
- **No hit:** the search, of people and of agents, leaves out what belongs to a module that is off or hidden for the
  one who searches: with Files the files of the view Files, with Documents collections, folders, pages and their
  attachments. Without Documents the workspace has no search at all, so only hiding them leaves one.
- **Search learning hidden** keeps the searches of whoever hid it out of what is learned, and offers them nothing it
  learned. Deleting what it keeps when it expires runs even while it is off: nothing personal outlives its time.

`/api/state` lists every module with `allowed`, `on` and `hidden`.

- **Not allowed by the instance:** none of its handlers and files is registered (ADR-38). Its paths answer 404 under
  every method (GET, POST, PUT, PATCH, DELETE), in JSON below `/api/`, exactly as while it is off for the tenant, so
  no 405 tells that a path of it is there.
- **The objects of a module that is off** stay with their place, rights and history. They are gone from every list,
  `/api/doc/<id>`, `/o/<id>` and every route of the core on them answer 404, and the search leaves them out. Hidden, they
  are gone from the lists of the person only.

## A new module

A module plugs in through one small interface ([ADR-38](../backlog/ADR-38-one-small-interface-for-modules.md)), without
an edit of `objects_kind_check`, `web.go`, `app.html` or `demo.js`:

1. A `module.Module` (package `internal/module`) with its ID, name, description and default, and what it brings to the
   shell: its `Kinds` of objects (each a leaf, nothing goes inside), its `Views` in nav1, its `Groups` in the view
   [Resources](#groups-in-resources) and its `Facts`, the sections in the drawer of the gear.
2. A `web.Plugin` with that module, its `Routes(r web.Router, h web.Host)` and its `Assets` with a `script.js`. The
   shell guards each route with the module; `web.Host` gives the person of the request and the objects only as the
   check of the rights lets that person see and change them (`Object`, `Children`, `Objects`, `May`, `Create`), never
   the database.
3. One line in `cmd/underdoc/plugins.go`. The database learns its kinds at start, before anything writes.
4. Its script registers with the register of the browser, see [the script of a module](#the-script-of-a-module).
5. A built-in module (Documents, Files, Time tracking, Sources, Search learning, and those to come) lives in the package
   `web` or a package of its own with its own files and tables, and joins with one entry in `module.All` (ID, name,
   description, default, and the `Kinds`, `Views`, `Groups` and `Facts` it wants the shell to draw). Its routes come in one line
   of `web.go`, `h.<its>Routes(routes(module.<ID>))`: `routes` guards each with the module, and where the instance does
   not allow it its paths answer 404 under every method. Its script lies in `internal/web/modassets/<id>/script.js`,
   with no line in `app.html`; its jobs ask `web.ModuleOn(database, policy, id)` per tenant. It needs no `web.Plugin`.
6. Test it with the module on and off: routes, entries, script, objects, jobs, and that nothing is lost.

## The script of a module

The script of a plugin (its `Assets`) and of a built-in module (`internal/web/modassets/<id>/`) are served the same way:
below `/assets/m/<id>/` only to someone signed in whose tenant has the module on, 404 otherwise, and named in the page of
the workspace only while the module is on and not hidden for the person, after the register
(`internal/web/assets/app/modules.js`) and before the shell. A folder in `modassets` that is no module ID stops the start.
The script reaches the shell only through the register:

```js
UDModules.register({
  id: 'cards',
  sections: (view, H) => [{id: 'all', name: 'All cards', icon: 'list'}],     // nav2 of its view
  list: (view, sec, H) => cards.map(node => ({node})),                       // nav3: nodes, or {act, arg, name, icon}
  resources: (group, H) => cards.map(node => ({node})),                      // the entries of its group in Resources
  body: (d, H) => '<p>' + d.n + '</p>',                                      // the window of one of its objects (d.n is escaped)
  mounted: (el, d, H) => {},                                                 // after every draw, per window body
  badge: (view, H) => 0,                                                     // the count at its view in nav1
  facts: (d, H) => '',                                                       // its sections in the gear
  actions: {name: (arg, H) => {}},                                           // data-act="modact" data-id="cards" data-name="name"
  resolve: (sid, H) => null,                                                 // an ID of its own, after a reload
});
```

- Views and kinds of objects come from `/api/state`, never from the script: a script without its module draws nothing.
  A script may bring kinds for what is no object (`kinds: [{id, name, icon}]`, such as an entry of a feed): they are
  drawn by `body` when opened through `H.addNode` and `H.open`, never fetched from `/api/doc`, and New does not offer
  them.
- `mounted(el, d, H)` runs after every draw of the workspace for each window body of an object of its kinds: `el` is
  that body (freshly drawn, so listeners go on again each time), `d` the object.
- `body` and `mounted` get one argument more after `H`, the view (`body(d, H, view)`, `mounted(el, d, H, view)`): a key
  of the tab the object is drawn in, the same
  through every draw, another one for a tab split into a new column. A module that keeps a state per view (the grid of
  a list keeps its order and filters, T-142) keys it by the view, so one object open in two windows keeps two states.
- `badge(view, H)` gives a whole number shown at the entry of the view in nav1, 0 for none. It runs with every draw, so
  it answers from memory and never fetches.
- `resolve(sid, H)` answers for an ID of the module's own that the address holds after a reload: a promise of
  `{node, view, sec}` (the node for `addNode`, and where it lies), or null. The server has to serve the workspace at
  that address too; today it does so for the keys of News (`news:…`) only.
- `H` holds the helpers: `esc`, `icon`, `render()`, `open(id)` (a key of the workspace or the ID of an object; one not
  loaded yet opens by its address), `addNode(node)` (a node of `/api/state`, or one of the module's own with an ID such
  as `news:<feed>/<entry>`, which opens in a tab with its body and is never fetched from `/api/doc`) and `api(url, opt)`
  (fetch with the headers of the page). Every text from the server goes through `H.esc`.
- A part of the core that draws through the register, such as the inbox, registers with `core: true` and brings its views
  itself (`views: [{id, name, icon}]`); its script is named in the page like the other scripts of the core.

## Groups in Resources

The view Resources holds what has no place in a folder (M-14). A module adds groups to it by naming them in `Groups`
(ID, name, icon); the ID is unique in the instance and is none of `values`, `snippets`, `dbs` and `ext`, which belong to
the core. Its script answers `resources(group, H)` with the entries of a group, in the same form as `list`: objects as
nodes of `/api/state`, or actions. The hook runs with every draw of Resources, so it answers from memory: it asks its
own route once and calls `H.render()` when the answer is there.

- **Rights:** the route behind the entries reads through `web.Host` (`Objects`, `Node`), so an object the person may not
  read is no entry.
- **Empty or off:** a group without an entry does not show. With the module off or hidden for the person, neither the
  group nor the script is there, and its route answers 404 while it is off.
- **Values and snippets** are the two groups of the core. They belong to Documents and open as tables with what each
  value or snippet says and where it is used, which is more than a list of entries, so they do not use the hook.

## Objects of modules in exports

- **The backup of the instance** (`underdoc export`, `underdoc import`) carries them with their kind, title,
  description, tags and rights, on or off. The import brings them back where the binary knows the kind, and stops with
  the name and kind of the object where it does not, bringing in nothing.
- **The zip of the web** leaves them out and names them in `.left-out.txt`, which the import passes over.
- **The export into a wiki** leaves them out and names them in its warnings.
