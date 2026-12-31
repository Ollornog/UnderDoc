---
type: Bug
title: A file a wiki deleted comes in the trash
status: erledigt
id: B-23
milestone: M-31
points: 5
sprint: SA
created: '2026-12-31'
---
# B-23 — A file a wiki deleted comes in the trash

A team wiki keeps in `<store>/.archiv/<folder>/<YYYYMMDD-hhmmss>-<name>` the earlier versions of its files and the
files it deleted, so they can be brought back. An archived version without a current file comes in today as a file of
its own, so what the wiki deleted is to see again. Done when: such versions come in as one file at its place in the
trash of the store, with every version, and can be restored; earlier versions of a file that is there stay its
versions; a version without its sidecar is named; the export writes everything back to `.archiv` as it came, so the
comparison finds no difference. Data code: with a mutation. Agreed with the files side of the sprint.
