-- SPDX-License-Identifier: MIT
-- A release of an object covers what lay below it both when it was asked for and when it was decided (B-42): with the
-- objects kept only at the decision (B-30), the one who asked could move a page below the object between the request
-- and the decision and out again afterwards, and the one who decided saw only the title of the object. The objects
-- below it are kept at the request too, by a trigger of the table, and the decision keeps of what lies below it then
-- only what was kept at the request. A page moved below the object in between, or made there, stays outside; one
-- moved out in between too. What the pool may do stays as it was: add to log_release_objects, never change or delete
-- (appLimits), so the decision adds rows of its own beside those of the request and changes none.
--
-- The rows there are were kept at a decision: the column comes with true for them, a constant, which needs no tenant;
-- afterwards it has no default, so a row names what it is. A release asked for and not yet decided gets the objects
-- below its object now as those of its request, the best there is, through the tenants as migration 173 does: the
-- tables force row-level security, and an owner that is no superuser reads nothing without a tenant (B-40).

ALTER TABLE log_release_objects ADD COLUMN at_decision boolean NOT NULL DEFAULT true;
ALTER TABLE log_release_objects ALTER COLUMN at_decision DROP DEFAULT;
ALTER TABLE log_release_objects DROP CONSTRAINT log_release_objects_pkey;
ALTER TABLE log_release_objects ADD PRIMARY KEY (tenant, release, at_decision, object);

-- The object of a release and everything below it when it is asked for.
CREATE FUNCTION log_release_fix_request() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO log_release_objects (tenant, release, at_decision, object)
    WITH RECURSIVE down AS (
        SELECT o.id FROM objects o WHERE o.id = NEW.object AND o.tenant = NEW.tenant
        UNION SELECT c.id FROM objects c JOIN down ON c.parent = down.id WHERE c.tenant = NEW.tenant
    )
    SELECT NEW.tenant, NEW.id, false, id FROM down
    UNION SELECT NEW.tenant, NEW.id, false, NEW.object
    ON CONFLICT DO NOTHING;
    RETURN NULL;
END
$$;

CREATE TRIGGER log_release_fix_request AFTER INSERT ON log_releases
    FOR EACH ROW WHEN (NEW.object <> '')
    EXECUTE FUNCTION log_release_fix_request();

-- At the decision: of the object and everything below it now, what was kept at the request.
CREATE OR REPLACE FUNCTION log_release_fix_objects() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO log_release_objects (tenant, release, at_decision, object)
    WITH RECURSIVE down AS (
        SELECT o.id FROM objects o WHERE o.id = NEW.object AND o.tenant = NEW.tenant
        UNION SELECT c.id FROM objects c JOIN down ON c.parent = down.id WHERE c.tenant = NEW.tenant
    ), now_below AS (
        SELECT id FROM down UNION SELECT NEW.object
    )
    SELECT NEW.tenant, NEW.id, true, n.id FROM now_below n
    WHERE EXISTS (SELECT 1 FROM log_release_objects a
        WHERE a.tenant = NEW.tenant AND a.release = NEW.id AND NOT a.at_decision AND a.object = n.id)
    ON CONFLICT DO NOTHING;
    RETURN NULL;
END
$$;

-- Releases asked for before and not decided: what lies below their object now is the best there is.
DO $$
DECLARE t record;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM set_config('underdoc.tenant', t.id, true);
        INSERT INTO log_release_objects (tenant, release, at_decision, object)
        WITH RECURSIVE pending AS (
            SELECT r.tenant, r.id, r.object FROM log_releases r
            WHERE r.tenant = t.id AND r.decided_at IS NULL AND r.withdrawn_at IS NULL AND r.object <> ''
              AND NOT EXISTS (SELECT 1 FROM log_release_objects o WHERE o.tenant = r.tenant AND o.release = r.id AND NOT o.at_decision)
        ), down AS (
            SELECT p.tenant, p.id AS release, o.id FROM pending p JOIN objects o ON o.id = p.object AND o.tenant = p.tenant
            UNION SELECT down.tenant, down.release, c.id FROM objects c JOIN down ON c.parent = down.id AND c.tenant = down.tenant
        )
        SELECT tenant, release, false, id FROM down
        UNION SELECT tenant, id, false, object FROM pending
        ON CONFLICT DO NOTHING;
    END LOOP;
    PERFORM set_config('underdoc.tenant', '', true);
END
$$;

-- Whether a release the reader asked for shows the names of an entry now: released, not withdrawn, not expired, the
-- entry in its time span, on one of the objects kept at its decision, which were below its object at its request too,
-- and of its account. Row-level security keeps it to the tenant.
CREATE OR REPLACE FUNCTION log_released(entry_at timestamptz, entry_object text, entry_actor text, reader text) RETURNS boolean
    LANGUAGE sql STABLE AS $$
    SELECT EXISTS (SELECT 1 FROM log_releases r
        WHERE r.asked_by = reader AND r.released AND r.withdrawn_at IS NULL AND r.expires_at > now()
          AND entry_at >= r.since AND entry_at < r.until
          AND (r.object = '' OR EXISTS (SELECT 1 FROM log_release_objects o
              WHERE o.tenant = r.tenant AND o.release = r.id AND o.at_decision AND o.object = entry_object))
          AND (r.actor = '' OR r.actor = entry_actor))
$$;
