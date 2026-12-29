# Modules

Every module of UnderDoc can be switched on and off ([ADR-25](../backlog/ADR-25-modules-and-profiles.md)). Today there
are eight: **Documents** (collections, folders and pages with comments, embeddings, tags, attachments, the trash and the
folder source), **Files** (the view Files of [docs/files.md](files.md): its roots, files with versions, uploads),
**Time tracking** (EightPerDay below `/time/`, [docs/time-tracking.md](time-tracking.md)), **Sources** (outside
systems searched and read through connectors, [docs/connectors.md](connectors.md)), **Lists** (native tables with typed
fields, [docs/lists.md](lists.md)), **Search learning**
(`search-learning`, synonyms and related searches learned from use, [docs/search.md](search.md#learning-from-use)),
**Bookmarks** (the kind bookmark, with an import and an export for browsers, [docs/bookmarks.md](bookmarks.md)) and
**News** (feeds each person subscribes to, [docs/news.md](news.md)). All but the first two are off by default. The modules of the later milestones join them.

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
   shell: its `Kinds` of objects (each a leaf, nothing goes inside), its `Views` in nav1 and its `Facts`, the sections in
   the drawer of the gear.
2. A `web.Plugin` with that module, its `Routes(r web.Router, h web.Host)` and its `Assets` with a `script.js`. The
   shell guards each route with the module; `web.Host` gives the person of the request and the objects only as the
   check of the rights lets that person see and change them (`Object`, `Children`, `Objects`, `May`, `Create`), never
   the database.
3. One line in `cmd/underdoc/plugins.go`. The database learns its kinds at start, before anything writes.
4. Its script registers with the register of the browser (`internal/web/assets/app/modules.js`):

   ```js
   UDModules.register({
     id: 'cards',
     sections: (view, H) => [{id: 'all', name: 'All cards', icon: 'list'}],     // nav2 of its view
     list: (view, sec, H) => cards.map(node => ({node})),                       // nav3: nodes as /api/state has them
     body: (d, H) => '<p>' + d.n + '</p>',                                      // the window of one of its objects
     facts: (d, H) => '',                                                       // its sections in the gear
     actions: {name: (arg, H) => {}},                                           // data-act="modact" data-id="cards" data-name="name"
   });
   ```

   The page names the script only while the module is on and not hidden for the person; views and kinds come from
   `/api/state`, never from the script. Every text from the server goes through `H.esc`.
5. A built-in module (Documents, Files, Time tracking, Sources, Search learning) lives in the package `web` with its own
   files and tables, and joins the register with one entry in `module.All` (ID, name, description, default). Its routes
   come in one block of `web.go`, `if h.options.Modules.Allows(id) { h.<its>Routes(mux) }`, each route behind
   `h.guard(id, …)`; its jobs ask `web.ModuleOn(database, policy, id)` per tenant. It needs no `web.Plugin`, and brings
   kinds, views and facts only if it wants the shell to draw them.
6. Test it with the module on and off: routes, entries, script, objects, jobs, and that nothing is lost.

## Objects of modules in exports

- **The backup of the instance** (`underdoc export`, `underdoc import`) carries them with their kind, title,
  description, tags and rights, on or off. The import brings them back where the binary knows the kind, and stops with
  the name and kind of the object where it does not, bringing in nothing.
- **The zip of the web** leaves them out and names them in `.left-out.txt`, which the import passes over.
- **The export into a wiki** leaves them out and names them in its warnings.
