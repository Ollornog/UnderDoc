---
type: Bug
title: The import keeps a ref to a page its owner may not read
status: erledigt
id: B-43
milestone: M-14
points: 1
created: '2026-12-31'
---
# B-43 — The import keeps a ref to a page its owner may not read

Review of T-200 (ud-review3): importRefs (T-195) keeps a ref to an id from outside the import when it exists, without checking that the owner of the page may read it (same pattern as fixed for participants in 05ce31d0: the import does what the browser does). The browser (checkNewRefs) sets a reference to a readable page in any space, so the import holds no rule of the space, unlike participants, whose browser check asks for the same space, and a restore of one space next to others names pages of other spaces. Done when: such a ref loses its id and keeps its name, with the same warning whether the page is not there or not to be read, a red test before, docs.
