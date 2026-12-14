---
type: Task
title: 'Team wiki section: network plan with actual and target from YAML'
status: erledigt
sprint: S4
id: T-65
milestone: M-31
points: 5
created: '2026-12-14'
---
# T-65 — Team wiki section: network plan with actual and target from YAML

The team wiki shows a network plan from YAML files in the store (front matter netzplan, optional netzplan_soll) as an automatic section with actual and target compared. T-28 keeps these fields and files without loss; UnderDoc does not show them yet.

**Done 2026-12-14** ([docs/network-plans.md](../docs/network-plans.md)): fields of a page (category, by, plus, status, netplan, netplan_target; migration 066), the YAML form of the team wiki read strictly (`internal/netplan`, every key, the short forms, unknown keys an error with their line), a target as changes on its base, the section Network plan with tables and a Mermaid diagram, target against actual marked in words; files the reader may not read read as missing; MCP and the wiki import/export carry the fields. Not here: sites from FortiManager exports (`fmg`) are named, not read.
