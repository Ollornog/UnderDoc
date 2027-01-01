---
type: Task
title: The role of every object of the tree in one pass
status: erledigt
id: T-211
milestone: M-14
points: 8
created: '2027-01-01'
---
# T-211 — The role of every object of the tree in one pass

After B-44 the tree takes a fixed number of queries, but the role of each object is still worked out one object at a time; on a large imported wiki with many areas, groups and path rules that is several seconds for one load of the workspace. Done when: the roles of all objects of a load come from one set-based pass that gives exactly what object_role gives for each object (a test compares both over a generated tree with inheritance, groups, path rules, exceptions and agents), and a load of a generated large tree stays under one second on the test machine.

Done: `object_roles` (migration 179) for the tree, `object_role` stays for a single object and for objects below a share
link of the viewer; `TestTheRolesInOnePassAreThoseOneByOne`, `TestTheRolesInOnePassRunAsTheCaller`; a large generated
tree loads well under one second on a developer machine (`TestMeasureTheTreeOfALargeGeneratedTree`, tag `measure`).
