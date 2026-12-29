---
type: Task
title: The role check runs again before each invitation
status: erledigt
id: T-158
milestone: M-32
points: 2
sprint: S1
created: '2026-12-29'
---
# T-158 — The role check runs again before each invitation

Found in review round 6 of T-131: the gate's roles are checked at start only. A role granted later that makes administrators or auditors goes unseen until the next start. Check again before each invitation. Done when: test with a role changed after start; mutation red.
