---
type: Task
title: Moving an attachment keeps its AI mark
status: erledigt
id: T-127
milestone: M-31
points: 1
sprint: S1
created: '2026-12-29'
---
# T-127 — Moving an attachment keeps its AI mark

db.MoveAttachment drops attachments.wider, so an attachment written by an agent loses the mark when it moves (found with the web-tool quota). Done when: a test moves a marked attachment and the mark stays; mutation red.
