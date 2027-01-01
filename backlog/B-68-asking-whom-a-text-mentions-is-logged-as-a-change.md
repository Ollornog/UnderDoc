---
type: Bug
title: Asking whom a text mentions is logged as a change
status: erledigt
id: B-68
milestone: M-16
points: 1
created: '2027-01-01'
---
# B-68 — Asking whom a text mentions is logged as a change

POST /api/objects/{id}/mentions changes nothing but is logged as a change of the object. A change is logged once per account, object and hour, so the check keeps a real change of that hour out of the log.
