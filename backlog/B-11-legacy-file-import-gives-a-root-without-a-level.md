---
type: Bug
title: Legacy file import gives a root without a level tenant edit rights
status: erledigt
id: B-11
milestone: M-30
points: 2
created: '2026-12-14'
---
# B-11 — Legacy file import gives a root without a level tenant edit rights

Found while building T-28 part 3 (2026-12-14): importedAccess gives a file root without a set level the access 'tenant may edit' (legacy path of 'underdoc import --files' without a level). The wiki import now always sets the level. Check whether a root without a level should get no access (owner only) instead, so an import never opens more than asked; a test that fails before the fix (mutation); note in docs if the behaviour changes.
