---
type: Task
title: Tests for the database guards of attachments, file versions and file notes
status: erledigt
id: T-197
milestone: M-30
points: 1
sprint: SA
created: '2026-12-31'
---
# T-197 — Tests for the database guards of attachments, file versions and file notes

The guard test writes SQL as an agent through the app role and covers blocks and the page title. The triggers on attachments, file_versions and file_notes have no such test, so removing one would stay green. Done when: one test per trigger fails without it (mutation).
