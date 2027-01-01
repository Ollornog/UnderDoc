---
type: Bug
title: A script with an API key gets 403 on a change without an Origin header
status: erledigt
id: B-58
milestone: M-14
points: 2
created: '2027-01-01'
---
# B-58 — A script with an API key gets 403 on a change without an Origin header

A script signed in at the gate with an API key got 403 "only from this application" on every change through the API, such as the three calls of an upload, until it sent an Origin header of its own. The check of the origin guards against pages of other sites sending a browser's cookie along, which a key in a header cannot be.

**Done when:** a request the gate signed in by a key, with no origin and no cookie, changes without an Origin header; a session, an app password, a request with a cookie or a foreign origin are refused as before, with tests; docs/files.md (en and de) shows the three calls.
