---
type: Task
title: Only the auditor reads the access log, admins see the operating classes
status: erledigt
id: T-186
milestone: M-31
points: 2
sprint: SA
created: '2026-12-30'
---
# T-186 — Only the auditor reads the access log, admins see the operating classes

Decided by the maintainer on 2026-12-30 (option B of the question who reads the access log): the access class goes to the audit role (T-44, ADR-35) only; administrators read the operating classes (errors, jobs, sign-ins) and no longer the access log. Done when: tests for both roles, the docs on log and co-determination en/de name it. T-133 builds on it.
