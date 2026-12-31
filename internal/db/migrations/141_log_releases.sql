-- SPDX-License-Identifier: MIT
-- Two people release the audit view (T-133, docs/rights.md#the-log): the auditor reads the entries of others under a
-- pseudonym, and names show only within a release a second person gave, for a reason, a time span and a filter, for
-- 24 hours.
--
-- The pseudonym of an account is "p-" and twelve hex digits of the SHA-256 of a salt of the tenant and the account:
-- the same for one person in one tenant, different in another, and nobody computes it back without the salt. The salt
-- never leaves the database: the role of the pool has no right on log_salts (grantApp), and log_pseudonym, with the
-- rights of its owner, gives the pseudonym and never the salt. It reads the tenant from the connection, refuses to run
-- without one and names it in every statement, as the functions of migration 140 do; the salt of a tenant comes at
-- the first pseudonym of the tenant.

CREATE TABLE log_salts (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id) ON DELETE CASCADE,
    salt   bytea NOT NULL,
    PRIMARY KEY (tenant)
);

ALTER TABLE log_salts ENABLE ROW LEVEL SECURITY;
ALTER TABLE log_salts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON log_salts
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

CREATE FUNCTION log_pseudonym(of_actor text) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    t text := current_setting('underdoc.tenant', true);
    s bytea;
BEGIN
    IF coalesce(t, '') = '' THEN
        RAISE EXCEPTION 'log_pseudonym: no tenant' USING ERRCODE = '42501';
    END IF;
    IF coalesce(of_actor, '') = '' THEN
        RETURN '';
    END IF;
    SELECT l.salt INTO s FROM log_salts l WHERE l.tenant = t;
    IF s IS NULL THEN
        INSERT INTO log_salts (tenant, salt) VALUES (t, uuid_send(gen_random_uuid()) || uuid_send(gen_random_uuid()))
            ON CONFLICT (tenant) DO NOTHING;
        SELECT l.salt INTO s FROM log_salts l WHERE l.tenant = t;
    END IF;
    RETURN 'p-' || left(encode(sha256(s || convert_to(of_actor, 'UTF8')), 'hex'), 12);
END
$$;

REVOKE ALL ON FUNCTION log_pseudonym(text) FROM PUBLIC;

-- A release: an auditor asks for it with a reason, a time span and optionally an object, whose entries count with
-- everything below it, and a pseudonym, which the release keeps as the account it stands for (actor, never shown). A
-- second person decides: an administrator or another auditor, never the one who asked, never an agent (the
-- application decides who, the check here holds the one who asked out). A release shows the names for 24 hours from
-- its decision on the clock of the database; it may be withdrawn before.
CREATE TABLE log_releases (
    tenant     text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id) ON DELETE CASCADE,
    id         bigint GENERATED ALWAYS AS IDENTITY,
    asked_by   text NOT NULL,
    reason     text NOT NULL,
    since      timestamptz NOT NULL,
    until      timestamptz NOT NULL,
    object     text NOT NULL DEFAULT '',
    pseudonym  text NOT NULL DEFAULT '',
    actor      text NOT NULL DEFAULT '',
    asked_at   timestamptz NOT NULL DEFAULT now(),
    decided_by text,
    decided_at timestamptz,
    released   boolean NOT NULL DEFAULT false,
    expires_at timestamptz,
    withdrawn_by text,
    withdrawn_at timestamptz,
    PRIMARY KEY (tenant, id),
    CHECK (since < until),
    CHECK (decided_by IS NULL OR decided_by <> asked_by),
    CHECK ((pseudonym = '') = (actor = ''))
);

ALTER TABLE log_releases ENABLE ROW LEVEL SECURITY;
ALTER TABLE log_releases FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON log_releases
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

-- Whether an object is top or lies below it.
CREATE FUNCTION log_object_under(obj text, top text) RETURNS boolean LANGUAGE sql STABLE AS $$
    WITH RECURSIVE up AS (
        SELECT id, parent FROM objects WHERE id = obj
        UNION ALL SELECT p.id, p.parent FROM objects p JOIN up ON p.id = up.parent
    )
    SELECT obj = top OR EXISTS (SELECT 1 FROM up WHERE id = top)
$$;

-- Whether a release the reader asked for shows the names of an entry now: released, not withdrawn, not expired, the
-- entry in its time span, below its object and of its account. Row-level security keeps it to the tenant.
CREATE FUNCTION log_released(entry_at timestamptz, entry_object text, entry_actor text, reader text) RETURNS boolean
    LANGUAGE sql STABLE AS $$
    SELECT EXISTS (SELECT 1 FROM log_releases r
        WHERE r.asked_by = reader AND r.released AND r.withdrawn_at IS NULL AND r.expires_at > now()
          AND entry_at >= r.since AND entry_at < r.until
          AND (r.object = '' OR log_object_under(entry_object, r.object))
          AND (r.actor = '' OR r.actor = entry_actor))
$$;
