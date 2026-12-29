---
type: Task
title: 'Many tenants: take the tenant from the gate (TinySesam ADR-20, Remote-Tenant)'
status: erledigt
sprint: später
id: T-45
milestone: M-32
points: 8
created: '2026-12-14'
---
# T-45 — Many tenants: take the tenant from the gate (TinySesam ADR-20, Remote-Tenant)

The gate has tenants since its milestone M-3 (ADR-20, T-170, T-176): each tenant is found by its host name and the gate tells the application which tenant a request belongs to. UnderDoc carries the tenant in every table since ADR-23 but runs one tenant until now (ADR-35 kept it a placeholder until the gate decided). Done when: the many-tenants mode takes the tenant only from the gate's header, checked by the Go client, and fails closed when it is missing or unknown; a tenant the gate names but UnderDoc does not know is refused, not created on the fly; the hoster administrator role of ADR-23 maps to the gate's hoster administrator; the isolation test of ADR-23 runs through the gate with two tenants (pages, search, files, embeddings, API, exports); ADR-35 updated.
