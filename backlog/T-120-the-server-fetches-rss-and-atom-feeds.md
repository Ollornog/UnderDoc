---
type: Task
title: The server fetches RSS and Atom feeds
status: erledigt
id: T-120
milestone: M-26
points: 5
sprint: SA
created: '2026-12-29'
---
# T-120 — The server fetches RSS and Atom feeds

A module news (ADR-38, off by default); the server fetches the feeds a person subscribes to on a schedule, through the target allowlist of T-99 only (ADR note first: feeds are outside addresses, so the allowlist names them or an admin opens public addresses), with time, size and count limits. Done when: private and loopback targets are refused also after a redirect, size and time limits are tested, and a feed that is down keeps its last entries.
