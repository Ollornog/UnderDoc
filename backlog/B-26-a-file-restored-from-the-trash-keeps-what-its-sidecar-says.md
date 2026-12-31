---
type: Bug
title: A file restored from the trash keeps what its sidecar says
status: erledigt
id: B-26
milestone: M-31
points: 2
sprint: SA
created: '2026-12-31'
---
# B-26 — A file restored from the trash keeps what its sidecar says

A file a wiki deleted comes in the trash of its store (B-23), but restored it came back without the description, tags,
notes and summary its sidecar in the archive names: they stayed in the record of the file only. Done when: the import
gives the file in the trash what its last sidecar says, as an entry of the list gives a file that is there, so a restore
brings it back as the wiki had it; the export still writes the sidecars back as they came. Data code: with a mutation.
