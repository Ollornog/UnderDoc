---
type: Task
title: Browser tests for the tab menu and the history
status: erledigt
id: T-215
milestone: M-15
points: 3
created: '2027-01-01'
---
# T-215 — Browser tests for the tab menu and the history

Browser tests for the menu of a tab, each entry by the mouse and by the keyboard, for the history of the general tab, and for a single window without a tab row (ADR-16). Checks that fail on a fault of the workspace stay in as skipped, with the finding named; they are no pass. Done when: every entry of the menu (close, close others, close to the right and left, close all, keep or duplicate, copy path, move, close window) and the history have a browser test, and the text of M-15 matches what is built (internal/browsertest/tabmenu_test.go).
