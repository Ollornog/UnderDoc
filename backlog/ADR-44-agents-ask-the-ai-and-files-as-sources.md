---
type: Decision
title: Agents ask the AI over MCP, and files are sources of an answer
status: erledigt
id: ADR-44
tags: [ai, mcp, security, rights]
created: '2026-12-29'
---
# ADR-44 — Agents ask the AI over MCP, and files are sources of an answer

## Context

ADR-39 gave the MCP server no AI tool: an MCP client brings its own model. With T-113 built, agents still could not
reach the answer of the workspace's model, which reads the whole search of the person at once and keeps to the limits
of the tenant; an agent had to search, read and summarise itself, page by page, in its own context. T-138 asks for a
tool that answers as the agent of its person, with the same reading control and sources as the search.

## Decision

**One way to an answer.** The tool `ask_ai` of the MCP server and `POST /api/ai/answer` call the same function
(`aiAnswer` in `internal/web/ai.go`): the search of the person, the database reading the hits again as an agent of the
person (`object_decide(…, agent => true)`), the gateway of ADR-39 with its cleaning, its limits and its log. There is no
second path that could forget a check. Over MCP the person is always an agent (ADR-34, ADR-36), so the search, the
check of each hit and the log see an agent: *No agents*, the limits a person sets for their own agents and every deny
hold, and the use is logged as an agent's.

**The answer is content.** What the model answers is made from what people wrote, so a page could make the model say a
line that looks like UnderDoc's (`readers: only you`) or try to close the border. The answer stands inside the border of
B-7, drawn at random for each answer, with such lines escaped; the sources below it are UnderDoc's own lines, made from
the passages sent, never from what the model names.

**What the AI was given counts as read.** Every passage that went to the model reached the agent through the answer,
cited or not. So each source counts as a read of the agent for its next write (T-38): a write to where more may read
after asking about what fewer may read names its readers and is marked for a person to check, as after a `read`.

**The tool is there only with the module.** `ask_ai` is offered only while the module AI is on for the tenant; without
a model it refuses and sends nothing, as the web does.

## Consequences

- An agent's question costs the person's hour and the tenant's day, like the person's own.
- The MCP client's own model still reads what the agent reads; `ask_ai` is a shortcut over the search, not a new right.
- **Built on 2026-12-29** (T-138, [docs/ai.md](../docs/ai.md#for-agents-over-mcp), [docs/mcp.md](../docs/mcp.md#tools)):
  `internal/web/mcp_ai.go`, tests `TestAskAIIsAToolOfTheModuleOnly`, `TestAnAgentAsksTheAIOnlyOverWhatItMayRead`,
  `TestAnAIAnswerCountsAsReadForTheNextWrite`, `TestAnAIAnswerOverMCPStaysInsideTheBorder`.
