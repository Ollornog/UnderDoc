---
type: Bug
title: Without the state the real app shows the mockup
status: erledigt
id: B-66
milestone: M-14
points: 2
created: '2027-01-01'
---
# B-66 — Without the state the real app shows the mockup

Whether the page is the app or the mockup of /dev/ui followed from the success of GET /api/state: when it failed, the real app showed the whole mockup.

**Done when:** the page says which of the two it is before the state is asked for, the real app shows an error with a way to try again and never sample data, the way to the sign-in still works, /dev/ui stays the mockup, and a browser test covers a failing state.
