---
type: Task
title: Renovate moves the preset tag of repokit-workflows
status: erledigt
id: T-114
milestone: M-30
points: 2
sprint: SA
created: '2026-12-29'
---
# T-114 — Renovate moves the preset tag of repokit-workflows

Found with the folding of the dependency updates: the preset tag #v1.5.1 in the Renovate configuration, PRESET_TAG and the copy in tests/renovate/ have no way to be moved but by hand. Done when: a new release of repokit-workflows moves all three in one pull request of Renovate or Dependabot, and the test of the configuration stays green.
