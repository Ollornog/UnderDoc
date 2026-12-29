---
type: Task
title: The start refuses an allow-list role with admin rights
status: erledigt
id: T-131
milestone: M-32
points: 2
created: '2026-12-29'
---
# T-131 — The start refuses an allow-list role with admin rights

With the role API of TinySesam (T-271, release 0.40.0) UnderDoc can ask which permissions a role carries. The start refuses when a role on UNDERDOC_GATE_ROLES (the allow list) carries underdoc.administer, so a role meant for readers never makes admins. Done when: a test with the real gate refuses such a role and starts with a clean one.
