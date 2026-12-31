---
type: Bug
title: A refused identity token answers /mcp with an HTML page a client cannot recover from
status: erledigt
id: B-41
milestone: M-30
points: 2
created: '2026-12-31'
---
# B-41 — A refused identity token answers /mcp with an HTML page a client cannot recover from

In signed mode a token UnderDoc refuses (for example a wrong UNDERDOC_GATE_AUDIENCE) is answered with the HTML page "Not signed in", without WWW-Authenticate, also on /mcp, so an MCP client cannot recover; the log names no reason. Done when: /mcp and /api answer 401 as JSON with WWW-Authenticate Bearer error="invalid_token", browser paths keep the page, the log names the reason once without any token, with a brake; tests and docs.
