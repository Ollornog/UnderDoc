---
type: Task
title: The import's database step is slow when autovacuum ran after a dry run
status: erledigt
id: T-213
milestone: M-14
points: 3
created: '2027-01-01'
---
# T-213 — The import's database step is slow when autovacuum ran after a dry run

The database step of a large wiki import took several times as long when autovacuum ran between (or during) the dry run and the import: the rolled-back run leaves dead rows, autovacuum then counts the tables as empty, and the triggers read every object for each entry of rights. Measured with invented data on old and new code alike, so no regression of one change. Done when: a large import into new spaces brings the statistics up to date inside its transaction (migration 180), and the database step takes the same time with and without a pause after the dry run.
