---
type: Task
title: 'Run UnderDoc without containers: a systemd unit and a guide for a host of its own'
status: erledigt
id: T-191
milestone: M-30
points: 2
sprint: SA
created: '2026-12-31'
---
# T-191 — Run UnderDoc without containers: a systemd unit and a guide for a host of its own

A guide and an example unit for running the binary under systemd with PostgreSQL from the distribution's or PGDG's packages and Meilisearch as a service, hardened (its own user, read-only paths, no new privileges), with the settings in an EnvironmentFile and the trust of a self-signed gate certificate (SSL_CERT_FILE). Moving an instance to another address (the audience of signed mode and the OAuth resource of /mcp) is a section of its own. Done when: deploy/systemd with the unit, a test that the unit names only settings the binary reads, docs en/de.
