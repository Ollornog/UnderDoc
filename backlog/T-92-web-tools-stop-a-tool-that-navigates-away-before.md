---
type: Task
title: 'Web tools: stop a tool that navigates away before its first load'
status: erledigt
id: T-92
milestone: M-31
points: 3
sprint: S3
created: '2026-12-15'
---
# T-92 — Web tools: stop a tool that navigates away before its first load

The gallery stops a tool whose frame loads a second page (review N23). A tool that navigates away before its first load event fires only one load event and is not caught; `<iframe csp>` would close this but only Chrome supports it. Find a robust way (for example a nonce handshake from the tool page, or a server-side check of the frame's first response) and test it in the browser.
