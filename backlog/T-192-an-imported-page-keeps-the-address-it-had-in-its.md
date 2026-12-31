---
type: Task
title: An imported page keeps the address it had in its source
status: erledigt
id: T-192
milestone: M-31
points: 8
sprint: SA
created: '2026-12-31'
---
# T-192 — An imported page keeps the address it had in its source

A wiki that moves into UnderDoc leaves bookmarks and links in mails behind. An import may bring a list of the old addresses (path, optionally an anchor, optionally for one person only, such as a private area that every person reached under the same path); a request to an old address answers 301 to the object and block, only if the person may read it, otherwise exactly as an unknown address (same status and headers), and a real route always wins. Done when: a table filled by the import, the web fallback after the routes, tests with mutations for rights, the leak, precedence, one-person entries, trash and archive, docs/export.md en/de.
