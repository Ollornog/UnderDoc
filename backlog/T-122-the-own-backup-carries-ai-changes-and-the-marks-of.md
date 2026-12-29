---
type: Task
title: The own backup carries AI changes and the marks of file notes
status: erledigt
id: T-122
milestone: M-17
points: 5
sprint: SA
created: '2026-12-29'
---
# T-122 — The own backup carries AI changes and the marks of file notes

Found with T-109: the rows of ai_changes (T-110) and the marks on file notes written by agents (T-88) are not in the own backup; after a restore an agent's change looks like a person's. Their base and head point at version numbers, which a restore renumbers. Done when: a round trip through the own backup keeps every AI change and every mark on the right versions, and the line written by others shows again.
