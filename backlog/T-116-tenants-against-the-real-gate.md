---
type: Task
title: Tenants against the real gate
status: erledigt
id: T-116
milestone: M-32
points: 3
sprint: SA
created: '2026-12-29'
---
# T-116 — Tenants against the real gate

T-45 takes the tenant from the gate, but its tests run against the stand-in of the gate. Done when: scripts/check-gate.sh signs in people of two tenants through the real TinySesam of deploy/gate, and neither sees a place, a search hit or a count of the other; a header Remote-Tenant sent from outside the gate is dropped by Caddy.
