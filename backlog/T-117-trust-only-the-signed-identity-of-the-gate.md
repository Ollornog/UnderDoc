---
type: Task
title: Trust only the signed identity of the gate
status: erledigt
id: T-117
milestone: M-32
points: 3
sprint: SA
created: '2026-12-29'
---
# T-117 — Trust only the signed identity of the gate

After T-39 UnderDoc believes the Remote headers of the one address of Caddy. TinySesam (next minor release) signs the identity of every request it lets through, also for API keys, OAuth agents and app passwords. Done when: UnderDoc pins that release, takes a request with Remote headers only with a valid signature bound to its host and audience, compares every header with the signed values, and the attacks of the review of T-39 (a forged header from the host, a token of another host, an expired token, a changed header beside a valid token) all fail in scripts/check-gate.sh.
