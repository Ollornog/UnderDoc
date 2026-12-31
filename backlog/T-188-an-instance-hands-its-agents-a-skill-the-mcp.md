---
type: Task
title: 'An instance hands its agents a skill: the MCP instructions name its version and a tool returns
  its files'
status: erledigt
id: T-188
milestone: M-13
points: 5
sprint: SA
created: '2026-12-31'
---
# T-188 — An instance hands its agents a skill: the MCP instructions name its version and a tool returns its files

An operator puts the files of an agent skill (a SKILL.md and its pages, plus a block for the user's CLAUDE.md) beside the instance, outside the repository. The answer to initialize names the version in its instructions and says which tool to call when the local copy is older; the tool returns the files to write into the client's skill folder. A client with an older skill of another server that names a different tool must still find the way from the instructions alone. Done when: tests for no skill, a newer and the same version, the tool's answer, docs/mcp.md en/de, a test client with an outdated skill updates.
