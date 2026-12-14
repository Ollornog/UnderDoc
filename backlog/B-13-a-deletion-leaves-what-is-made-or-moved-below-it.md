---
type: Bug
title: A deletion leaves what is made or moved below it at the same moment alive under a deleted folder
status: erledigt
id: B-13
milestone: M-30
points: 5
created: '2026-12-14'
---
# B-13 — A deletion leaves what is made or moved below it at the same moment alive under a deleted folder

Follow-up of B-12, found by ud-tw7, shown in code by the team server and by tests (2026-12-14). A deletion builds the subtree in a CTE at the start of its statement; an insert holds the parent only FOR KEY SHARE and a move holds the target FOR NO KEY UPDATE, so a page made or moved below at the same moment stayed alive under a deleted folder. objects.parent is ON DELETE RESTRICT: the expiry of the trash then failed as a whole with 23503, and a single purge deleted the live orphan for good. Fixed in #291: deleteObject takes lockMoves, the deletion holds its tree in rounds from the top (holdTree), an insert locks its parent FOR SHARE and checks deleted_at, the expiry leaves what has something alive below and reports it, purge answers 409, a deadlock of a deletion is ErrTryAgain, and MCP maps ErrTryAgain and ErrMovedElsewhere.
