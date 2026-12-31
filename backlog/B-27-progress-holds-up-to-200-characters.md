---
type: Bug
title: Progress holds up to 200 characters
status: erledigt
id: B-27
milestone: M-31
points: 1
sprint: SA
created: '2026-12-31'
---
# B-27 — Progress holds up to 200 characters

A real team wiki has a page whose `fortschritt` holds 100 characters. The import named it "does not fit a field" and
kept it in the front matter only, so the value was missing in the lists of status and overview; the wiki does not limit
the field. Done when: `progress` holds up to 200 characters, a limit of its own as `next_step` has; category, by,
status and owner stay at 80; the error text, its German translation, the field in the editor and the documentation of
the fields say so; a test takes 200 characters and refuses 201, and the import makes a progress of 100 characters a
field.
