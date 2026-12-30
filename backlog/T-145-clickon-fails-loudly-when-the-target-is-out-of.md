---
type: Task
title: clickOn fails loudly when the target is out of view
status: erledigt
id: T-145
milestone: M-14
points: 1
sprint: S1
created: '2026-12-29'
---
# T-145 — clickOn fails loudly when the target is out of view

Found with the module test (ud-ui): clickOn clicked into the void when the link lay below the fold, so the test failed far from the cause. It fails with a clear message instead. Done when: a probe below the fold makes clickOn fail with the message.
