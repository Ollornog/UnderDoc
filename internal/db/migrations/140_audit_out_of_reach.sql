-- SPDX-License-Identifier: MIT
-- The log is out of reach of the role of the pool (T-157, ADR-46; closes M12 of ADR-41 for that role): it keeps
-- reading the log and writing entries, but changes or deletes none, and writes no row of the chain of the class audit
-- (grantApp takes UPDATE and DELETE on audit_log and every writing on audit_chain and audit_chain_gone at every start).
-- What has to change them runs in functions with the rights of their owner (SECURITY DEFINER). Each reads the tenant
-- from the connection, refuses to run without one and names it in every statement: an owner that is a superuser
-- passes row-level security. Each counts the age on the clock of the database, never on a time the caller gives, and
-- keeps what is younger than the least retention of its class. Each has its search_path fixed, pg_temp last: left out,
-- pg_temp is searched first for tables, and a temporary table of the pool named audit_chain would stand in for the
-- real one.
--
--   audit_chain_link()           the trigger that gives an entry of the class audit its place; nobody calls it.
--   log_expire(class, days)      the retention of a class but audit, at least the least days of the class.
--   audit_expire(days, expiries) the retention of the class audit, at least 30 days by the time an entry joined the
--                                chain; the places left fold into the anchor. With expiries the entries of the expiry
--                                itself, but never the last one.
--   log_purge()                  the log, the chain, the addresses and the row of a tenant archived, when it is deleted
--                                for good (PurgeTenant); the row of the tenant goes last, so the foreign keys of the
--                                log keep it while a living tenant has entries.
--
-- EXECUTE on the three a caller calls goes to the role of the pool alone (grantApp); PUBLIC has it on none of the four.

ALTER FUNCTION audit_chain_link() SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp;

CREATE FUNCTION log_expire(of_class text, days integer) RETURNS bigint
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    t text := current_setting('underdoc.tenant', true);
    least_days integer := CASE of_class WHEN 'versions' THEN 30 WHEN 'access' THEN 7 WHEN 'ai' THEN 30 WHEN 'feeds' THEN 30 END;
    n bigint;
BEGIN
    IF coalesce(t, '') = '' THEN
        RAISE EXCEPTION 'log_expire: no tenant' USING ERRCODE = '42501';
    END IF;
    IF least_days IS NULL THEN
        RAISE EXCEPTION 'log_expire: % is no class of the log it expires', of_class USING ERRCODE = '22023';
    END IF;
    DELETE FROM audit_log l WHERE l.tenant = t AND l.class = of_class AND l.action <> 'log expired'
        AND l.at < clock_timestamp() - make_interval(days => greatest(days, least_days));
    GET DIAGNOSTICS n = ROW_COUNT;
    RETURN n;
END
$$;

CREATE FUNCTION audit_expire(days integer, expiries boolean) RETURNS bigint
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    t text := current_setting('underdoc.tenant', true);
    cutoff timestamptz := clock_timestamp() - make_interval(days => greatest(days, 30));
    n bigint;
BEGIN
    IF coalesce(t, '') = '' THEN
        RAISE EXCEPTION 'audit_expire: no tenant' USING ERRCODE = '42501';
    END IF;
    -- The row of the chain is locked first, as the commit of an entry locks it: nothing joins while this runs.
    INSERT INTO audit_chain (tenant) VALUES (t) ON CONFLICT (tenant) DO NOTHING;
    PERFORM 1 FROM audit_chain WHERE tenant = t FOR UPDATE;
    WITH gone AS (
            DELETE FROM audit_log l WHERE l.tenant = t AND l.class = 'audit' AND l.chained_at < cutoff
                AND CASE WHEN expiries
                    THEN l.action = 'log expired' AND l.id < (SELECT max(m.id) FROM audit_log m WHERE m.tenant = t AND m.action = 'log expired')
                    ELSE l.action <> 'log expired' END
            RETURNING l.chain_seq, l.at, l.chained_at, audit_content(l.tenant, l.id, l.actor, l.via, l.action, l.object, l.detail) AS content),
        behind AS (INSERT INTO audit_chain_gone (tenant, seq, at, chained, content)
            SELECT t, chain_seq, at, chained_at, content FROM gone WHERE chain_seq IS NOT NULL)
    SELECT count(*) INTO n FROM gone;
    -- The places left from the start of the chain on fold into its anchor, which keeps what its hash was made of.
    WITH RECURSIVE run AS (
            SELECT c.anchor_seq AS seq, c.anchor_hash AS hash, c.anchor_prev AS prev, c.anchor_at AS stamp,
                c.anchor_chained AS chained, c.anchor_content AS content FROM audit_chain c WHERE c.tenant = t
            UNION ALL SELECT g.seq, audit_link(run.hash, g.seq, g.at, g.chained, g.content), run.hash, g.at, g.chained, g.content
            FROM audit_chain_gone g JOIN run ON g.tenant = t AND g.seq = run.seq + 1),
        tip AS (SELECT * FROM run ORDER BY seq DESC LIMIT 1),
        folded AS (DELETE FROM audit_chain_gone g WHERE g.tenant = t AND g.seq <= (SELECT seq FROM tip))
    UPDATE audit_chain c SET anchor_seq = tip.seq, anchor_hash = tip.hash, anchor_prev = tip.prev, anchor_at = tip.stamp,
        anchor_chained = tip.chained, anchor_content = tip.content FROM tip WHERE c.tenant = t;
    RETURN n;
END
$$;

CREATE FUNCTION log_purge() RETURNS void
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    t text := current_setting('underdoc.tenant', true);
BEGIN
    IF coalesce(t, '') IN ('', 'main', 'hoster') OR NOT EXISTS (SELECT 1 FROM tenants WHERE id = t AND state = 'archived') THEN
        RAISE EXCEPTION 'log_purge: the tenant % is not archived', t USING ERRCODE = '42501';
    END IF;
    DELETE FROM audit_log WHERE tenant = t;
    DELETE FROM audit_chain_gone WHERE tenant = t;
    DELETE FROM audit_chain WHERE tenant = t;
    DELETE FROM tenant_hosts WHERE tenant = t;
    DELETE FROM tenants WHERE id = t;
END
$$;

REVOKE ALL ON FUNCTION audit_chain_link(), log_expire(text, integer), audit_expire(integer, boolean), log_purge() FROM PUBLIC;
