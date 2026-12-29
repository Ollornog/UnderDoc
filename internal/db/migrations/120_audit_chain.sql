-- SPDX-License-Identifier: MIT
-- A hash chain over the class audit (T-134, ADR-41): every entry of the class carries its place in the chain of its
-- tenant (chain_seq) and a hash over the hash before, its place, its time and the hash of its other fields
-- (chain_hash), so a deleted or a changed entry shows when the chain is walked (underdoc log check). What the
-- retention deletes leaves its place, time and the hash of its fields behind (audit_chain_gone), no word of the entry,
-- so the chain stays whole and the walk sees how old it was; a run of such places from the start folds into where the
-- rest begins (the anchor). The head (last_seq, last_hash) shows an end cut off.

ALTER TABLE audit_log ADD COLUMN chain_seq bigint;
ALTER TABLE audit_log ADD COLUMN chain_hash bytea;
CREATE UNIQUE INDEX audit_log_by_chain ON audit_log (tenant, chain_seq) WHERE chain_seq IS NOT NULL;

CREATE TABLE audit_chain (
    tenant         text PRIMARY KEY DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    last_seq       bigint NOT NULL DEFAULT 0,
    last_hash      bytea NOT NULL DEFAULT '\x',
    -- The last place folded away, and what its hash was made of; place 0 is the start, made of nothing.
    anchor_seq     bigint NOT NULL DEFAULT 0,
    anchor_hash    bytea NOT NULL DEFAULT '\x',
    anchor_prev    bytea,
    anchor_at      timestamptz,
    anchor_content bytea
);
ALTER TABLE audit_chain ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_chain FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON audit_chain
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

CREATE TABLE audit_chain_gone (
    tenant  text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    seq     bigint NOT NULL,
    at      timestamptz NOT NULL,
    content bytea NOT NULL,
    PRIMARY KEY (tenant, seq)
);
ALTER TABLE audit_chain_gone ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_chain_gone FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON audit_chain_gone
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

-- The hash of the fields of an entry but its time: each with its length before it, so no two entries give the same
-- bytes.
CREATE FUNCTION audit_content(tenant text, id bigint, actor text, via text, action text, object text, detail text)
    RETURNS bytea LANGUAGE sql IMMUTABLE AS $$
    SELECT sha256(convert_to((SELECT string_agg(length(f) || ':' || f, '|' ORDER BY n)
        FROM unnest(ARRAY[tenant, id::text, actor, via, action, object, detail]) WITH ORDINALITY AS u(f, n)), 'UTF8'))
$$;

-- The hash of a place: the hash before, the place, the time in microseconds and the hash of the fields
-- (db.chainLink computes the same).
CREATE FUNCTION audit_link(prev bytea, seq bigint, at timestamptz, content bytea) RETURNS bytea LANGUAGE sql IMMUTABLE AS $$
    SELECT sha256(prev || convert_to(seq::text || '|' || ((extract(epoch FROM at) * 1000000)::bigint)::text || '|', 'UTF8') || content)
$$;

-- An entry of the class audit joins the chain of its tenant when its transaction commits: the row of the chain is the
-- last lock the transaction takes, and it is held only for the commit, so it neither waits behind nor deadlocks with
-- what the transaction did before. The order of the chain is the order of the commits.
CREATE FUNCTION audit_chain_link() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    was text := current_setting('underdoc.tenant', true);
    c audit_chain;
    h bytea;
BEGIN
    PERFORM set_config('underdoc.tenant', NEW.tenant, true);
    INSERT INTO audit_chain (tenant) VALUES (NEW.tenant) ON CONFLICT (tenant) DO NOTHING;
    SELECT * INTO c FROM audit_chain WHERE tenant = NEW.tenant FOR UPDATE;
    UPDATE audit_log l SET chain_seq = c.last_seq + 1,
        chain_hash = audit_link(c.last_hash, c.last_seq + 1, l.at, audit_content(l.tenant, l.id, l.actor, l.via, l.action, l.object, l.detail))
        WHERE l.tenant = NEW.tenant AND l.id = NEW.id AND l.chain_seq IS NULL
        RETURNING l.chain_hash INTO h;
    IF FOUND THEN
        UPDATE audit_chain SET last_seq = c.last_seq + 1, last_hash = h WHERE tenant = NEW.tenant;
    END IF;
    PERFORM set_config('underdoc.tenant', coalesce(was, ''), true);
    RETURN NULL;
END
$$;

CREATE CONSTRAINT TRIGGER audit_chain_link AFTER INSERT ON audit_log DEFERRABLE INITIALLY DEFERRED FOR EACH ROW
    WHEN (log_class(NEW.action, NEW.via) = 'audit') EXECUTE FUNCTION audit_chain_link();

-- What is there already joins the chain in the order it was written, as its tenant (row-level security holds for the
-- owner too).
DO $$
DECLARE
    t text;
    r record;
    seq bigint;
    h bytea;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM set_config('underdoc.tenant', t, true);
        seq := 0;
        h := '\x';
        FOR r IN SELECT * FROM audit_log WHERE tenant = t AND class = 'audit' ORDER BY id LOOP
            seq := seq + 1;
            h := audit_link(h, seq, r.at, audit_content(r.tenant, r.id, r.actor, r.via, r.action, r.object, r.detail));
            UPDATE audit_log SET chain_seq = seq, chain_hash = h WHERE tenant = t AND id = r.id;
        END LOOP;
        IF seq > 0 THEN
            INSERT INTO audit_chain (tenant, last_seq, last_hash) VALUES (t, seq, h);
        END IF;
    END LOOP;
    PERFORM set_config('underdoc.tenant', '', true);
END
$$;
