---
type: Bug
title: An overview table lists every page below it that has a status
status: erledigt
id: B-19
milestone: M-31
points: 5
sprint: SA
created: '2026-12-31'
---
# B-19 — An overview table lists every page below it that has a status

fields.go lists on an overview every page below it with a status; in a wiki where nearly every page has a status the table fills up. And plus comes from an imported wiki as a list of people, the import expects a number and leaves the field empty. Done when: an overview lists only the pages of the kind it is meant for (or of a folder it names), plus is a list of people counted once each, the import keeps it, tests.
