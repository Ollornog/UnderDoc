---
type: Bug
title: A release fixes its objects only at the decision
status: erledigt
id: B-42
milestone: M-14
points: 3
created: '2026-12-31'
---
# B-42 — A release fixes its objects only at the decision

Review of T-201 (ud-review3): between the request and the decision the one who asked can move pages into the released folder and out again afterwards; the decider sees only the folder title (B-30 fixes the set at the decision). Done when: the objects of a release are those under the object both at the request and at the decision (intersection), a test shows a page moved in between the two is not released, docs en+de.
