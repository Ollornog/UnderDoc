---
type: Bug
title: A request the client gave up is logged with status 200
status: erledigt
id: B-47
milestone: M-14
points: 1
created: '2027-01-01'
---
# B-47 — A request the client gave up is logged with status 200

When the client goes away before an answer is written, the one log line of B-45 says status=200 although nothing was sent. Done when: such a line carries status 499 (client closed request) and a test checks it.
