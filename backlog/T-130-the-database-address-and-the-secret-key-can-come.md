---
type: Task
title: The database address and the secret key can come from files
status: erledigt
id: T-130
milestone: M-32
points: 2
created: '2026-12-29'
---
# T-130 — The database address and the secret key can come from files

Found with T-39: the gate reads its secrets from files, UnderDoc still needs UNDERDOC_DATABASE_URL and UNDERDOC_SECRET_KEY as plain variables. Add UNDERDOC_DATABASE_URL_FILE and UNDERDOC_SECRET_KEY_FILE (file wins, both set refuses the start), use them in deploy/gate. Done when: check-gate.sh runs with files only; a test refuses both set.
