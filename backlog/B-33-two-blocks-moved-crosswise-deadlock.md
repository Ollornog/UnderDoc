---
type: Bug
title: Two blocks moved crosswise between two pages meet in a deadlock
status: erledigt
id: B-33
milestone: M-30
points: 2
sprint: SA
created: '2026-12-31'
---
# B-33 — Two blocks moved crosswise between two pages meet in a deadlock

Found by the review of wave 1: a move of a block or a section into another page locked its own page and then the page
it moves to, so a block of P moved to Q and one of Q moved to P at the same moment met in a deadlock (40P01), which the
web and MCP answered as an internal error. Fixed: both pages are locked in the order of their IDs, in one statement; a
move between pages that still meets a deadlock answers *try again* (409) and moves nothing.
