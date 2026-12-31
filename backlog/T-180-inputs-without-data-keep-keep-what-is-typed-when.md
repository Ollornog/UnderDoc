---
type: Task
title: Inputs without data-keep keep what is typed when the view draws again
status: erledigt
id: T-180
milestone: M-14
points: 2
sprint: SA
created: '2026-12-30'
---
# T-180 — Inputs without data-keep keep what is typed when the view draws again

Found with the flake TestSettingsInTheOverview (ud-klein3): fetchReview drew again and #cname lost focus and input. Other inputs without data-keep may do the same; not checked. Done when: every input of a view that draws again is checked, a test types during a redraw.
