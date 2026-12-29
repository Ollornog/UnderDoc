---
type: Task
title: The rights lock is held per tenant, not per process
status: erledigt
id: T-126
milestone: M-32
points: 3
created: '2026-12-29'
---
# T-126 — The rights lock is held per tenant, not per process

Found in the review of T-85: UseLink and SetLocked take the process-wide rights lock across all tenants. A long change of rights in one tenant makes taking a link in another fail after 30 s with ErrBusy. Scope the lock to the tenant (advisory lock key with the tenant). Done when: a test holds the lock in tenant A and takes a link in tenant B without waiting, and the same in one tenant still waits.
