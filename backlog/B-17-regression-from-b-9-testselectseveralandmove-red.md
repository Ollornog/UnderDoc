---
type: Bug
title: 'Regression from B-9: TestSelectSeveralAndMove red, Escape does not redraw'
status: erledigt
sprint: S1
id: B-17
milestone: M-14
points: 2
created: '2026-12-15'
---
# B-17 — Regression from B-9: TestSelectSeveralAndMove red, Escape does not redraw

On the sprint head 'Escape ends the selection' failed 3/3: no redraw after Escape. Fixed in #328 (7492c2f). The browser suite was not run in full after B-9.
