---
type: Bug
title: The test of web tools counts the downloads as the administrator
status: erledigt
id: B-28
milestone: M-30
points: 1
sprint: SA
created: '2026-12-31'
---
# B-28 — The test of web tools counts the downloads as the administrator

`TestWebToolsExportAndMCP` (internal/web/tools_test.go) counted the logged downloads of a tool by reading the log as
the administrator. Since T-186 the class access is the auditor's to read, and an administrator reads only her own
entries there, so the test saw none of bob's opens and failed on the sprint branch. The downloads are logged as before:
read as the auditor, both opens are there. Done when: the counter reads the log as the auditor and the test passes; the
tests of web tools, opens, reads and the log pass.
