---
type: Bug
title: Migration 168 backfills nothing when the owner is no superuser
status: erledigt
id: B-40
milestone: M-30
points: 2
created: '2026-12-31'
---
# B-40 — Migration 168 backfills nothing when the owner is no superuser

Found by the second review of wave 1. The backfill of migration 168 keeps the objects of releases decided before it, but log_releases and objects force row-level security and 168 sets no tenant: an owner that is no superuser, the setup docs/secrets.md recommends, reads no release, and such a release shows nothing any more. Done when: a new migration goes through the tenants as migration 021 does and keeps what 168 missed, idempotent; a test migrates as an owner without superuser; mutation red.
