---
type: Task
title: Keep mock content out of the real app
status: erledigt
id: T-106
milestone: M-14
points: 3
sprint: SA
created: '2026-12-29'
---
# T-106 — Keep mock content out of the real app

Maintainer decision 2026-12-29: demo collections and mock views (news, mail, private to-do, calendar, notes) show only under /dev/ui; views not built yet are greyed out in the real app (ADR-17). Done when: a browser test finds nothing marked demo in the real app and every view not built is greyed out.
