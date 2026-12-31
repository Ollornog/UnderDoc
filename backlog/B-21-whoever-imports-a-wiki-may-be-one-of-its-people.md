---
type: Bug
title: Whoever imports a wiki may be one of its people
status: erledigt
id: B-21
milestone: M-31
points: 2
sprint: SA
created: '2026-12-31'
---
# B-21 — Whoever imports a wiki may be one of its people

`underdoc import --wiki --owner <login>` on a fresh database ends with exit 1 and "no such account: it is made at the
first sign-in", although the file of rights names that person with the login and the import makes the accounts of all
other such people itself (T-189). Done when: the import makes the account of whoever imports from the file of rights
as it makes the others, in the same transaction, the spaces belong to it, the dry run holds too, and a login nobody has
and the wiki does not make still stops both. Data code: with a mutation.
