---
type: Bug
title: The details of a collection or folder log an opening that did not happen
status: erledigt
id: B-55
milestone: M-14
points: 2
created: '2027-01-01'
---
# B-55 — The details of a collection or folder log an opening that did not happen

The panel fetched the whole object, so showing details or changing rights wrote an opening into the log of access. Done when: the facts come by a read without content and without a log entry, limited to collections and folders and to readers, and opening a page still logs one.
