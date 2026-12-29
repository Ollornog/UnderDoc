---
type: Task
title: A fresh data volume is writable for UnderDoc
status: erledigt
id: T-132
milestone: M-32
points: 1
created: '2026-12-29'
---
# T-132 — A fresh data volume is writable for UnderDoc

Found with T-39: the storage moved to /var/lib/underdoc; no test writes a file there with a fresh volume. check-gate.sh uploads a file into a fresh volume and reads it back. Done when: the step is in check-gate.sh and fails with a wrong owner in the image (mutation).
