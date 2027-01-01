---
type: Decision
title: One small interface for modules, in the server and in the browser
status: erledigt
id: ADR-38
tags: [architecture, modules]
created: '2026-12-29'
---
# ADR-38 — One small interface for modules, in the server and in the browser

## Context

ADR-14 and ADR-25 want every module to plug into the shell through one small interface: its kinds of objects, its view
in nav1, its sections of the facts behind the gear, its search source and its routes. Until now that interface was
`module.All`, the guard of the routes and `web.ModuleOn` for jobs. Everything else was written into the core by hand: a
new kind of object changed the check `objects_kind_check` in a migration, the routes were lines in `web.go`, the scripts
were tags in `app.html`, and the view, its lists and its icon were lines in `demo.js`. A module switched off still had
its routes registered and its script loaded, only answering 404. The lists (T-107, T-108) and the later modules (M-19,
M-21 to M-26, M-29) each need a kind and a view, and each would have edited the same five places.

The maintainer's rule for modules (2026-11-23): every function is a building block of its own, and only what is on is
loaded, with no route and no code in the path of a request.

## Options

- **Keep editing the core per module:** nothing to build, but every module touches `demo.js`, `web.go` and a migration
  of the check, and off still loads its code.
- **Plugins loaded at run time** (Go plugins, scripts from elsewhere): flexible, but Go plugins are fragile, and code
  from elsewhere breaks the strict CSP and "nothing from third parties".
- **A register compiled in:** a module is a Go value with its parts, handed to the web at start; the core reads the
  register wherever it used to name a module. A module still lives in this repository and is built with it.

## Decision

The third option.

**The register (`internal/module`, no imports of the repository).** `module.Module` carries, besides its ID, name,
description and default, what it brings to the shell:

- `Kinds`: kinds of objects, each with its ID, name and icon. A kind of a module is a leaf: it holds no children (v1).
- `Views`: entries of nav1, each with its ID, name and icon.
- `Facts`: the IDs of its sections in the drawer of the gear.
- `Groups` (added 2027-01-01, T-218): its groups in the view Resources (M-14), each with its ID, name and icon; the
  script gives their entries (`resources(group, H)`), and a group without an entry does not show.

`module.ParsePolicy(value, extra...)` takes the modules of the instance besides the built-in ones; the policy carries
its list, so a test module needs no global that tests change. The core kinds (collection, folder, page, line, space,
notes, file) belong to the core, and a module cannot take their IDs.

**The web side (`web.Plugin`, given in `web.Options.Plugins`).** A plugin is a module with what only the web has:

- `Routes(r web.Router, h web.Host)`: its addresses. The shell guards each with the module, and **registers none** when
  the instance does not allow the module (`UNDERDOC_MODULES`). Where the instance allows it but a tenant has it off, the
  guard answers 404 as before: tenants share one process, so a route can only be absent per instance. Either way a path
  of the module answers 404 under every method: where the instance does not allow it, its paths are registered for
  every method with nothing but the answer 404, so no 405 tells that another method is there.
- `Assets` (an `fs.FS` of its own) with `script.js`: served below `/assets/m/<id>/` only while the module is on for the
  tenant, and the page of the workspace names the script only while the module is on and not hidden for the person.
  Off, not a byte of it reaches the browser.
- `web.Host` gives a module the person of the request and the objects only as the one check of the rights lets that
  person see and change them: `Object`, `Children`, `Objects` of its own kinds, `May`, `Create` of its own kinds, and
  the JSON answer and the log. **It never hands out the database** (a condition of the review of the draft, 2026-12-29), so a route
  of a module cannot pass the check of ADR-36; an agent gets through it only what agents may (ADR-33). A module reaches
  other modules only through their public interfaces (ADR-14).

**The search.** The search of the database finds the objects of the kinds of modules like any other, by title and tags,
typed with their kind. The query leaves out the kinds of the modules that are off or hidden for the person
(`search.Filters.NotTypes`), in the engine, so the limit and the counts hold only what may show. A module with a search
source of its own (its own content) needs a further decision.

`cmd/underdoc` names the plugins of the binary in one list (`plugins.go`), which is the one line a new module adds to the
core. A plugin only for tests is never in that list.

**The kinds in the database.** Migration 093 replaces the list in `objects_kind_check` with a check of the form of a
kind (2 to 31 lower case letters, digits and -, starting with a letter). Which kinds there are is the register: at start
the database learns the kinds of every module of the binary (`db.AddKinds`, before the web, the command line and an
import write anything), and every insert (`insertObject`, the import) refuses a kind it does not know. A table of the
kinds was the other way; it would be the fourth table without a tenant (ADR-23) and say no more than the register. A kind
is never forgotten, so switching off or dropping a module deletes nothing. `db.CreateObject` makes an object of a kind
of a module, in a place where the person may create; `POST /api/objects` offers it to the browser while its module is
on. Nothing goes inside such an object: create, move and copy refuse it as a place.

**What off means for the objects of a module.** Its objects stay where they are, with their rights and history. While
the module is off for the tenant, they are gone from every list (`/api/state`, children, nav3), `/api/doc/{id}` and
`/o/{id}` answer 404, and the search drops them. While a person hides the module, they are gone from that person's lists
only; addresses still answer, as ADR-25 sets it. Moving, copying, the trash, restoring, rights and links treat them like
any other object without content of its own: the row and its rights move or are copied, and nothing is dropped
silently. The routes of the core on an object (`/api/objects/{id}/…` and the others with `{id}`) answer 404 for an
object of a module that is off, as its own routes do.

**Export and backup (a condition of the review of the draft, 2026-12-29).** The backup of the instance (`underdoc export`, and
`underdoc import` to restore it) carries the objects of the kinds of modules with their kind, title, description, tags
and rights, whether the module is on or not, and the import brings them back where the binary knows the kind; where it
does not, the import stops with the name and kind of the object and brings in nothing, never a folder in its place.
The exports for people leave them out and name them: the zip of the web in a note `.left-out.txt`, which the import
passes over, and the export into a wiki in its warnings.

**The browser side (`modules.js`).** A small register loaded before every other script of the workspace:
`UDModules.register({id, kinds, view, sections, list, body, facts, actions})`, with the helpers of the shell (`esc`,
`icon`, `render`, `open`) handed to it. `demo.js` reads it at its few fixed places: the type and icon of an object, the
entries of New, nav1, nav2, nav3, the body of a window, the gear and the actions. It draws a registered view only when
`/api/state` lists its module as on and not hidden, with its kinds, views and facts (`S.modules`), never from the
switches of the mockup (`S.mods`). A
view that is not built yet stays greyed out (ADR-17) until a registered view with the same ID takes its place. An object
of a kind nobody registered shows with a neutral icon and its name, never an error. Views, sections and entries are
data the shell draws, not ready HTML, so the layout of the phone (T-105) draws the same register in its own way.

## Consequences

- A new kind and view: a package with its `module.Module`, its `web.Plugin` with its routes, a `script.js`, and one line
  in `cmd/underdoc/plugins.go`. No edit of `objects_kind_check`, `web.go`, `app.html` or `demo.js`.
- Tests with the module on and off use a plugin that lives in the tests only.
- The built-in modules (Documents, Files, Time tracking, Sources, Search learning) stay in the package `web`, but register
  their routes through the same register: one function each, called only when the instance allows the module. Moving
  them into packages of their own follows when they are touched.
- A kind of a module with children, or with blocks like a page, needs a further decision.
- Migrations of a module still go into the one numbered list of the database (review of the draft, 2026-12-29).
- The draft was reviewed in the sprint of 2026-12-29 and taken with three conditions, which are part of the decision
  above: no database through the Host, the backup carries the objects of modules, one list of migrations.
