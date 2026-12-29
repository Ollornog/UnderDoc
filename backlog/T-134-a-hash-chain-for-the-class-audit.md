---
type: Task
title: A hash chain for the class audit
status: erledigt
id: T-134
milestone: M-31
points: 5
created: '2026-12-29'
---
# T-134 — A hash chain for the class audit

From T-44: entries of class audit carry a hash of the entry before, so a gap or a changed entry is visible. A check command walks the chain. Done when: the check finds a deleted and a changed entry (tests), mutation red.
