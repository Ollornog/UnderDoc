-- SPDX-License-Identifier: MIT
-- A release of an object covers what lay below it when it was released, not what lies below it when an entry is read
-- (B-30): a page moved below a released folder afterwards would show its entries by name, though the one who released
-- never saw it there. The objects of a release are kept at the moment of its decision, by a trigger of the table,
-- whatever the caller does; the pool may add them that way, never change or delete them (appLimits).

CREATE TABLE log_release_objects (
    tenant  text NOT NULL DEFAULT current_setting('underdoc.tenant', true),
    release bigint NOT NULL,
    object  text NOT NULL,
    PRIMARY KEY (tenant, release, object),
    FOREIGN KEY (tenant, release) REFERENCES log_releases (tenant, id) ON DELETE CASCADE
);

ALTER TABLE log_release_objects ENABLE ROW LEVEL SECURITY;
ALTER TABLE log_release_objects FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON log_release_objects
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

-- The object of a release and everything below it at that moment.
CREATE FUNCTION log_release_fix_objects() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO log_release_objects (tenant, release, object)
    WITH RECURSIVE down AS (
        SELECT o.id FROM objects o WHERE o.id = NEW.object AND o.tenant = NEW.tenant
        UNION SELECT c.id FROM objects c JOIN down ON c.parent = down.id WHERE c.tenant = NEW.tenant
    )
    SELECT NEW.tenant, NEW.id, id FROM down
    UNION SELECT NEW.tenant, NEW.id, NEW.object
    ON CONFLICT DO NOTHING;
    RETURN NULL;
END
$$;

CREATE TRIGGER log_release_fix_objects AFTER UPDATE OF released ON log_releases
    FOR EACH ROW WHEN (NEW.released AND NOT OLD.released AND NEW.object <> '')
    EXECUTE FUNCTION log_release_fix_objects();

-- Releases decided before: what lies below their object now is the best there is.
INSERT INTO log_release_objects (tenant, release, object)
WITH RECURSIVE down AS (
    SELECT r.tenant, r.id AS release, o.id FROM log_releases r JOIN objects o ON o.id = r.object AND o.tenant = r.tenant
    WHERE r.released AND r.object <> ''
    UNION SELECT down.tenant, down.release, c.id FROM objects c JOIN down ON c.parent = down.id AND c.tenant = down.tenant
)
SELECT tenant, release, id FROM down
UNION SELECT r.tenant, r.id, r.object FROM log_releases r WHERE r.released AND r.object <> ''
ON CONFLICT DO NOTHING;

-- Whether a release the reader asked for shows the names of an entry now: released, not withdrawn, not expired, the
-- entry in its time span, on one of the objects it was released for and of its account. Row-level security keeps it
-- to the tenant.
CREATE OR REPLACE FUNCTION log_released(entry_at timestamptz, entry_object text, entry_actor text, reader text) RETURNS boolean
    LANGUAGE sql STABLE AS $$
    SELECT EXISTS (SELECT 1 FROM log_releases r
        WHERE r.asked_by = reader AND r.released AND r.withdrawn_at IS NULL AND r.expires_at > now()
          AND entry_at >= r.since AND entry_at < r.until
          AND (r.object = '' OR EXISTS (SELECT 1 FROM log_release_objects o
              WHERE o.tenant = r.tenant AND o.release = r.id AND o.object = entry_object))
          AND (r.actor = '' OR r.actor = entry_actor))
$$;

DROP FUNCTION log_object_under(text, text);
