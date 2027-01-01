---
type: Bug
title: A duplicated bookmark keeps its address
status: erledigt
id: B-49
milestone: M-12
points: 1
created: '2027-01-01'
---
# B-49 — A duplicated bookmark keeps its address

Duplicate in the tree (db.Copy) copied a bookmark without its row in bookmarks: the copy had no address, description or date. Found with T-207, where a saved search lost its query the same way. Done when a copy, also inside a copied folder, has the address, and a change to it leaves the original; TestADuplicatedBookmarkKeepsItsAddress is red before the fix.
