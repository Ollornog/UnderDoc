---
id: M-14
type: Milestone
title: "Workspace: three columns, views, hierarchy, settings and metadata"
status: erledigt
sprint: S3
rest_points: 0
rank: 9
blocked_by: [M-1]
tags: [ui, shell]
created: 2026-11-06
---

The shell that later modules plug into (ADR-14), with the model of ADR-15 and the choices of ADR-16, checked against the principles
of ADR-17. T-5 settles how it looks before anything is built. M-28 builds a first part of it with accounts and collections, and
this milestone completes it.

**Done when this is true:**

- There is no bar of its own: the name, the search field and a place for New sit above the columns, and the tabs share that row,
  which ends with a place for the AI drawer. New and the AI drawer show only when a module fills them. Nav1, at the far left, holds the views and Search, and at the bottom,
  always in sight, the profile. A module that is not built yet shows greyed out, and one switched off adds no entry.
- The same kind of click gets the same kind of reaction (ADR-17): as a rule nav1 opens nav2, nav2 opens nav3, nav3 opens into the
  active window, and where a third column adds nothing, nav2 opens straight into the window. Ctrl with a click adds without
  replacing, a click opens the object, and a double click or the arrow opens its children.
- Everything has its own right-click menu: collections, entries in the lists, sections in nav2 and views in nav1.
- Every view uses nav1, nav2 and nav3: view, section, list. What a list opens lands in the active window.
- Menus float over the lists, so opening one moves nothing below it.
- The right edge of each column can be dragged, a column pushes the ones to its right, and widths hold in every view. Nav1 and nav2 snap
  to icon, icon with text below, text, and icon with text beside it. Nav3 moves freely. Nav1 starts at the icon stage.
- In the Workspace view, nav2 holds every collection, the favorites on top, each with a star. A collection opens its overview in
  the window and can sit inside another one.
- New with a plus at the heading of a collection is easy to see.
- A click opens a collection and closes the open ones not kept open. Ctrl with a click or a double click keeps it open or stops,
  marked with a pin.
- Open collections stack in nav3, each below a small heading with a separator.
- A page can have subpages. `page.md` next to a folder `page/` appears as one document with children.
- Folders look like documents, apart from their icon. A click on an entry in nav3 opens the object, and a double click or the arrow
  opens or closes its children. Ctrl with a click or a middle click opens an entry as a tab of its own.
- Documents open by themselves up to a set number of children, and what the reader opens or closes wins. A closed entry
  shows how many children wait inside, and a hint below the stacked collections names the rule (variant A of T-5).
- The Files view shows the folder structure on disk, including images, and opening a folder lists its content with size, date
  and place in the workspace. Nav2 lists the roots: the share for now, the user's own folder once accounts exist (M-5), and more
  sources later (M-27).
- The Resources view groups what has no place in a folder. Modules fill it, and an empty group does not appear.
- A gear at the document opens a drawer with contents, width, tags and metadata.
- Contents and width are part of a document's metadata, in the front matter. Contents default to a marker with a drop-down, or
  are a side panel or hidden. Width defaults to slim, or is wide or full, where full uses all the room available and hides
  nothing else. Whoever may change the document stores the width from the gear; whoever may not tries another one there,
  marked "Trying …, stored: …", which changes nothing stored and ends with the next load.
- Content starts at the left, next to the navigation, with a fitting margin, whatever its width.
- The heading is not part of the content. It shares a bar with the breadcrumbs: the tags to the right of the breadcrumbs, the title
  below them with the description. Created and changed are metadata.
- Tags from the front matter show at the document and behind the gear, and a click lists every document with that tag.
- One search field in the top bar shows hits in nav3 while typing, with the matching text, and Enter opens the first. Filters by type
  and tags stay behind a button.
- The profile holds the account and the settings, and, set apart for administrators, the administration. Settings hold the theme
  with dark mode, the page scale, how far lists open by themselves, and the column views. Until accounts exist (M-28), the browser
  keeps them.
- The profile shows who is signed in and offers signing out.
- The metadata shows name, type, place in the workspace, path on disk, last change, external links, internal links and backlinks.
- Modules add document types, views and metadata sections through one small interface, proven by a test module.
- A module switched off in the configuration disappears for everyone, and no data is touched.
- The phone has its own layout, variant A of T-10 (screens and a bottom bar, T-105), with the same objects, addresses and
  meaning of each action (ADR-17).
- **Acceptance: the chosen variant runs on real content, and a browser test with real pointer input covers dragging the columns on
  the desktop and the phone layout.**

**Chosen on 2026-12-29:** variant A of T-5 for the workspace and variant A of T-10 for the phone (ADR-16). T-104 builds
what the workspace still lacked of it, T-105 the phone. The phone was built on 2026-12-29 (T-105); its browser tests run at 390×844 and
360×740.

**Settled on 2026-11-16 (talk with the maintainer, sprint of that day):** For the sprint, only what works matters (module interface, metadata, settings); the look of the shell waits for the maintainer's pass. Pages follow Docmost and Confluence.
