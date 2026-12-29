---
type: Task
title: The title search without a search service limits after the filters
status: erledigt
id: T-137
milestone: M-14
points: 2
created: '2026-12-29'
---
# T-137 — The title search without a search service limits after the filters

Found with the module filter (T-94): without a search service db.SearchTitles cuts to its limit before the module and archive filters, so a search can show too few hits or none while matches exist. Apply the limit after the filters (in SQL). Done when: a test with more hidden than visible matches still fills the page; mutation red.
