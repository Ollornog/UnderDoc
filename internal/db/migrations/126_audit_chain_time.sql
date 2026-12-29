-- SPDX-License-Identifier: MIT
-- A time of the chain of the class audit (M12, ADR-41): the trigger stamps each entry when it joins the chain
-- (chained_at, the clock of the database at the commit, never before the place before), and the hash covers it. The
-- retention and the walk count the age of an entry from it, not from its own time, which whoever writes an entry
-- sets: an entry dated back can no longer stand for young ones deleted and folded behind it, and an import of old
-- entries does not age away at once. The walk tells a time of the chain that goes back.
--
-- What is in the chain already gets, as its time of the chain, the newest own time up to it in the order of the chain
-- (no better time is known, and the retention of what was there stays as it was), and every hash is made anew in the
-- format that covers it, from the anchor on. Making the hashes anew would also cover an entry changed before; migration
-- 120 came in the same release, so no chain that proves anything is older than this one. A gap stays a gap. A place the
-- retention of 120 left behind a younger entry takes the time of that entry and shows as deleted too young; only a test
-- database of this release can hold one.

ALTER TABLE audit_log ADD COLUMN chained_at timestamptz;
ALTER TABLE audit_chain_gone ADD COLUMN chained timestamptz;
ALTER TABLE audit_chain ADD COLUMN anchor_chained timestamptz;
-- The time of the chain at its head: the next place never takes an earlier one, also when the clock goes back.
ALTER TABLE audit_chain ADD COLUMN last_chained timestamptz;
CREATE INDEX audit_log_by_chain_time ON audit_log (tenant, chained_at) WHERE chained_at IS NOT NULL;

-- The hash of a place: the hash before, the place, its own time and its time of the chain in microseconds, and the
-- hash of the fields (db.chainLink computes the same).
CREATE FUNCTION audit_link(prev bytea, seq bigint, at timestamptz, chained timestamptz, content bytea) RETURNS bytea
    LANGUAGE sql IMMUTABLE AS $$
    SELECT sha256(prev || convert_to(seq::text || '|' || ((extract(epoch FROM at) * 1000000)::bigint)::text || '|'
        || ((extract(epoch FROM chained) * 1000000)::bigint)::text || '|', 'UTF8') || content)
$$;

CREATE OR REPLACE FUNCTION audit_chain_link() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    was text := current_setting('underdoc.tenant', true);
    c audit_chain;
    stamp timestamptz;
    h bytea;
BEGIN
    PERFORM set_config('underdoc.tenant', NEW.tenant, true);
    INSERT INTO audit_chain (tenant) VALUES (NEW.tenant) ON CONFLICT (tenant) DO NOTHING;
    SELECT * INTO c FROM audit_chain WHERE tenant = NEW.tenant FOR UPDATE;
    stamp := greatest(clock_timestamp(), c.last_chained);
    UPDATE audit_log l SET chain_seq = c.last_seq + 1, chained_at = stamp,
        chain_hash = audit_link(c.last_hash, c.last_seq + 1, l.at, stamp, audit_content(l.tenant, l.id, l.actor, l.via, l.action, l.object, l.detail))
        WHERE l.tenant = NEW.tenant AND l.id = NEW.id AND l.chain_seq IS NULL
        RETURNING l.chain_hash INTO h;
    IF FOUND THEN
        UPDATE audit_chain SET last_seq = c.last_seq + 1, last_hash = h, last_chained = stamp WHERE tenant = NEW.tenant;
    END IF;
    PERFORM set_config('underdoc.tenant', coalesce(was, ''), true);
    RETURN NULL;
END
$$;

DO $$
DECLARE
    t text;
    c audit_chain;
    r record;
    stamp timestamptz;
    h bytea;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM set_config('underdoc.tenant', t, true);
        SELECT * INTO c FROM audit_chain WHERE tenant = t;
        IF NOT FOUND THEN
            CONTINUE;
        END IF;
        stamp := c.anchor_at;
        h := c.anchor_hash;
        IF c.anchor_seq > 0 THEN
            h := audit_link(c.anchor_prev, c.anchor_seq, c.anchor_at, stamp, c.anchor_content);
        END IF;
        FOR r IN SELECT chain_seq AS seq, id, at, audit_content(tenant, id, actor, via, action, object, detail) AS content
                FROM audit_log WHERE tenant = t AND chain_seq > c.anchor_seq
            UNION ALL SELECT seq, NULL, at, content FROM audit_chain_gone WHERE tenant = t AND seq > c.anchor_seq
            ORDER BY 1 LOOP
            stamp := greatest(stamp, r.at);
            h := audit_link(h, r.seq, r.at, stamp, r.content);
            IF r.id IS NULL THEN
                UPDATE audit_chain_gone SET chained = stamp WHERE tenant = t AND seq = r.seq;
            ELSE
                UPDATE audit_log SET chained_at = stamp, chain_hash = h WHERE tenant = t AND id = r.id;
            END IF;
        END LOOP;
        UPDATE audit_chain SET anchor_chained = c.anchor_at, anchor_hash = CASE WHEN c.anchor_seq > 0
                THEN audit_link(c.anchor_prev, c.anchor_seq, c.anchor_at, c.anchor_at, c.anchor_content) ELSE anchor_hash END,
            last_hash = h, last_chained = stamp WHERE tenant = t;
    END LOOP;
    PERFORM set_config('underdoc.tenant', '', true);
END
$$;

ALTER TABLE audit_chain_gone ALTER COLUMN chained SET NOT NULL;
DROP FUNCTION audit_link(bytea, bigint, timestamptz, bytea);
