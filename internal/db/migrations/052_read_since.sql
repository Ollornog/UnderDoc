-- SPDX-License-Identifier: MIT
-- The horizon per account (T-67). Until now an object had one horizon (migration 050, T-40): every widening of its
-- readers moved it for all of them, so a new colleague signing in for the first time hid the history of everything a
-- large group reads from everyone who read it for years. Now each account has its own: a row (account, object, since)
-- is written when an account begins to read, at the level of what made it a reader (an entry, the inheritance
-- restored, a move, a link taken, a group joined or left, the sign-in), and since is when it began, or NULL for the
-- whole history. The row that holds for an object is the nearest one on the object and above it, up to the first level
-- that does not inherit (the levels that decide, as in object_readers); no row is the whole history. Nothing of it is
-- derived from the time stamps of the tables of rights: what an account read when is written once, at the change.
--
-- There is no instance with horizons in use, so the horizons per object are dropped, not carried over: no rows are made.
-- objects.widened stays: an agent restoring something from the trash compares it with the moment of the deletion.
CREATE TABLE read_since (
    tenant  text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    account text NOT NULL,
    object  text NOT NULL,
    since   timestamptz,
    PRIMARY KEY (tenant, account, object),
    FOREIGN KEY (tenant, account) REFERENCES accounts (tenant, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant, object) REFERENCES objects (tenant, id) ON DELETE CASCADE
);

CREATE INDEX read_since_by_object ON read_since (tenant, object);

ALTER TABLE read_since ENABLE ROW LEVEL SECURITY;
ALTER TABLE read_since FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON read_since
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

DROP FUNCTION object_horizon(text);
ALTER TABLE objects DROP COLUMN horizon;

-- The levels whose rows hold for an object, nearest first: the object and those above it up to the first that does not
-- inherit, that one included.
CREATE FUNCTION read_levels(obj text) RETURNS text[] LANGUAGE sql STABLE AS $$
    WITH RECURSIVE up AS (
        SELECT id, parent, inherit, 0 AS depth FROM objects WHERE id = obj
        UNION ALL SELECT o.id, o.parent, o.inherit, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent
        WHERE up.inherit AND up.depth < 200
    ) SELECT coalesce(array_agg(id ORDER BY depth), '{}') FROM up
$$;

-- From when on an account sees the versions of an object, by the rows alone: found tells whether a row holds, since is
-- its moment, NULL for the whole history. Owners and managers are not held by it; the caller asks for that (Horizon).
CREATE FUNCTION read_since_of(obj text, viewer text, OUT found boolean, OUT since timestamptz) LANGUAGE sql STABLE AS $$
    WITH RECURSIVE up AS (
        SELECT id, parent, inherit, 0 AS depth FROM objects WHERE id = obj
        UNION ALL SELECT o.id, o.parent, o.inherit, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent
        WHERE up.inherit AND up.depth < 200
    ) SELECT true, r.since FROM up JOIN read_since r ON r.object = up.id AND r.account = viewer ORDER BY up.depth LIMIT 1
$$;
