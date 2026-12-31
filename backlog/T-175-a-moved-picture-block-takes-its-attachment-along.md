---
type: Task
title: A moved picture block takes its attachment along
status: erledigt
id: T-175
milestone: M-30
points: 5
sprint: SA
created: '2026-12-30'
---
# T-175 — A moved picture block takes its attachment along

Found with the attachment horizon of T-67 (ud-horizont): after MoveBlockTo the path still points to the attachment of the first page, where it is history; a reader who comes later sees the picture on neither page. Known limit in rights.md, test TestAPictureMovedAwayIsHistoryOnItsFirstPage. Move the attachment and rewrite the path.
