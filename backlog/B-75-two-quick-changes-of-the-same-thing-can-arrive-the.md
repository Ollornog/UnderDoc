---
type: Bug
title: Two quick changes of the same thing can arrive the wrong way round
status: erledigt
id: B-75
milestone: M-14
points: 2
created: '2027-01-01'
---
# B-75 — Two quick changes of the same thing can arrive the wrong way round

Renaming, description, tags, access, width, contents and the template mark were sent without waiting for one another, so the older could win at the server. Writes of the same thing of an object now go one after the other.
