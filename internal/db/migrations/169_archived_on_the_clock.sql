-- SPDX-License-Identifier: MIT
-- The pool deletes no young entry of the log (T-157), and archiving a tenant is no way around it (B-31): it may set a
-- tenant archived, and log_purge asked only for that. Now the moment of archiving is the database's: a trigger sets
-- archived_at on the clock of the database when a tenant becomes archived and clears it when it comes back, and the
-- pool may write neither the column nor a tenant with it (appColumns). log_purge deletes the log of a tenant only 30
-- days after it was archived, the least retention of the class audit (log_expire, audit_expire).

UPDATE tenants SET archived_at = coalesce(archived_at, changed, now()) WHERE state = 'archived';
UPDATE tenants SET archived_at = NULL WHERE state <> 'archived';

CREATE FUNCTION tenant_archived_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.state <> 'archived' THEN
        NEW.archived_at := NULL;
    ELSIF TG_OP = 'INSERT' OR OLD.state <> 'archived' THEN
        NEW.archived_at := now();
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER tenant_archived_at BEFORE INSERT OR UPDATE OF state ON tenants
    FOR EACH ROW EXECUTE FUNCTION tenant_archived_at();

CREATE OR REPLACE FUNCTION log_purge() RETURNS void
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    t text := current_setting('underdoc.tenant', true);
BEGIN
    IF coalesce(t, '') IN ('', 'main', 'hoster') OR NOT EXISTS (SELECT 1 FROM tenants WHERE id = t AND state = 'archived') THEN
        RAISE EXCEPTION 'log_purge: the tenant % is not archived', t USING ERRCODE = '42501';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM tenants WHERE id = t AND archived_at <= now() - interval '30 days') THEN
        RAISE EXCEPTION 'log_purge: the tenant % was archived less than 30 days ago', t USING ERRCODE = '42501';
    END IF;
    DELETE FROM audit_log WHERE tenant = t;
    DELETE FROM audit_chain_gone WHERE tenant = t;
    DELETE FROM audit_chain WHERE tenant = t;
    DELETE FROM tenant_hosts WHERE tenant = t;
    DELETE FROM tenants WHERE id = t;
END
$$;

REVOKE ALL ON FUNCTION log_purge() FROM PUBLIC;
