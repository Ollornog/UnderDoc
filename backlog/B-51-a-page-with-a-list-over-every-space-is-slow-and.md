---
type: Bug
title: A page with a list over every space is slow, and its details give no loading state
status: erledigt
id: B-51
milestone: M-14
points: 3
created: '2027-01-01'
---
# B-51 — A page with a list over every space is slow, and its details give no loading state

An imported register with a table of pages of every space answered /api/doc ten times slower than another page, and the details panel looked complete before the answer had come (a probe read it then and saw no links and no dates). Done when: such a page of about a thousand objects answers below 300 ms, and the details show a loading state until the page has arrived.
