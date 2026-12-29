---
type: Task
title: Model configuration and an AI gateway
status: erledigt
id: T-112
milestone: M-13
points: 5
sprint: SA
created: '2026-12-29'
---
# T-112 — Model configuration and an AI gateway

One way out to a language model: OpenAI-compatible endpoints (also local ones and Mistral), set per tenant, the key sealed in the vault (ADR-7), off by default; every use logged (who, what kind, how much, never the text); a password typed as text never reaches the model; a test model in the tests. Write ADR-39 first. Done when: without configuration nothing leaves the server, every use is in the log, and a page with a password sends the model no password.
