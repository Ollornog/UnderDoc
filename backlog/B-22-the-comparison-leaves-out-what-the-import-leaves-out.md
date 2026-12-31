---
type: Bug
title: The comparison leaves out what the import leaves out
status: erledigt
id: B-22
milestone: M-31
points: 2
sprint: SA
created: '2026-12-31'
---
# B-22 — The comparison leaves out what the import leaves out

The import leaves the derived text in `.text/` of a store out ("derived text is drawn anew here"), but
`import --wiki --compare` names each of those files as missing here. Done when: the comparison leaves out exactly what
the import leaves out, by one rule both use, not by a second list.
