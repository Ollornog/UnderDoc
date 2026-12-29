---
type: Task
title: A tool moves the Debian digest of the scripts
status: erledigt
id: T-115
milestone: M-30
points: 1
sprint: SA
created: '2026-12-29'
---
# T-115 — A tool moves the Debian digest of the scripts

Found with the folding of the dependency updates: scripts/check-samba.sh and scripts/t1-libreoffice.sh pin a Debian image by digest that no tool moves. Done when: Dependabot or Renovate moves those digests together with the Dockerfiles, and a test fails if a pinned digest stands where no tool reads it.
