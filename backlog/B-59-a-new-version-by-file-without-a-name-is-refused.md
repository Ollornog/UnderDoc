---
type: Bug
title: A new version by "file" without a name is refused
status: erledigt
id: B-59
milestone: M-14
points: 1
created: '2027-01-01'
---
# B-59 — A new version by "file" without a name is refused

POST /api/uploads with "file" and no name answered 400 with the rules for file names, although docs/files.md says "file" takes the place of "parent" for a new version.

**Done when:** a new version by "file" without a name keeps the file's ID and name and raises the version, a name sent with it does not rename the file, a reader without the right to write gets 403 and a stranger 404, with tests and docs (en and de).
