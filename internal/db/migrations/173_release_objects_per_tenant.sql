-- SPDX-License-Identifier: MIT
-- Migration 168 kept the objects of the releases decided before it, but log_releases and objects force row-level
-- security and it set no tenant: an owner that is no superuser, the setup docs/secrets.md recommends, read no release
-- and kept nothing, and such a release showed nothing any more (B-40). This goes through the tenants, as migration 021
-- does, and keeps the objects of every released release of an object that has none: the trigger of 168 keeps at least
-- the object itself for every release decided since. A release that has its objects keeps them as they are; what was
-- moved below its object after the decision does not come into it (B-30). Run again, it finds nothing to do.

DO $$
DECLARE t record;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM set_config('underdoc.tenant', t.id, true);
        INSERT INTO log_release_objects (tenant, release, object)
        WITH RECURSIVE missed AS (
            SELECT r.tenant, r.id, r.object FROM log_releases r
            WHERE r.tenant = t.id AND r.released AND r.object <> ''
              AND NOT EXISTS (SELECT 1 FROM log_release_objects o WHERE o.tenant = r.tenant AND o.release = r.id)
        ), down AS (
            SELECT m.tenant, m.id AS release, o.id FROM missed m JOIN objects o ON o.id = m.object AND o.tenant = m.tenant
            UNION SELECT down.tenant, down.release, c.id FROM objects c JOIN down ON c.parent = down.id AND c.tenant = down.tenant
        )
        SELECT tenant, release, id FROM down
        UNION SELECT tenant, id, object FROM missed
        ON CONFLICT DO NOTHING;
    END LOOP;
    PERFORM set_config('underdoc.tenant', '', true);
END
$$;
