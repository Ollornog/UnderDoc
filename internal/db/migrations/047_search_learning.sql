-- SPDX-License-Identifier: MIT
-- What search learns from use (T-25, module search-learning): synonyms from reformulations, searches made together, and
-- searches without hits. Search logs are personal data, so:
--
-- - A searcher is never named: search_events and search_learned_people hold a keyed hash of the account, with a key of
--   the tenant (search_salts) that is thrown away, with every hash made with it, after 90 days.
-- - A search is kept for 15 minutes, long enough to see what one person searched in a row, then deleted.
-- - Something is learned only when several different people did it (state seen → learned); until then nobody sees it,
--   and once it is learned, the hashes of who did it are deleted. What is learned holds no person.
-- - Which hit a person opened is never kept, only that a search led to an opened hit.
--
-- Each tenant keeps to its own rows, as the tables of 013_tenants.sql do.

CREATE TABLE search_salts (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id) PRIMARY KEY,
    salt   bytea NOT NULL,
    made   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE search_events (
    tenant   text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    id       bigint GENERATED ALWAYS AS IDENTITY,
    searcher text NOT NULL,
    query    text NOT NULL,
    found    boolean NOT NULL,
    opened   boolean NOT NULL,
    at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, id)
);

CREATE INDEX search_events_by_searcher ON search_events (tenant, searcher, at);
CREATE INDEX search_events_by_time ON search_events (tenant, at);

-- kind: synonym (a searched, then b with an opened hit: a also searches b), related (a and b searched together, a < b),
-- nohits (a found nothing, b empty). state: seen (fewer people than it takes), learned (in effect, not checked),
-- confirmed or discarded by an administrator. A discarded entry stays, so it is not learned again.
CREATE TABLE search_learned (
    tenant   text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    kind     text NOT NULL CHECK (kind IN ('synonym', 'related', 'nohits')),
    a        text NOT NULL,
    b        text NOT NULL DEFAULT '',
    people   integer NOT NULL DEFAULT 0,
    times    integer NOT NULL DEFAULT 0,
    state    text NOT NULL DEFAULT 'seen' CHECK (state IN ('seen', 'learned', 'confirmed', 'discarded')),
    first_at timestamptz NOT NULL DEFAULT now(),
    last_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, kind, a, b)
);

CREATE INDEX search_learned_by_b ON search_learned (tenant, kind, b);

CREATE TABLE search_learned_people (
    tenant   text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    kind     text NOT NULL,
    a        text NOT NULL,
    b        text NOT NULL,
    searcher text NOT NULL,
    PRIMARY KEY (tenant, kind, a, b, searcher),
    FOREIGN KEY (tenant, kind, a, b) REFERENCES search_learned (tenant, kind, a, b) ON DELETE CASCADE
);

ALTER TABLE search_salts ENABLE ROW LEVEL SECURITY;
ALTER TABLE search_salts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON search_salts
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

ALTER TABLE search_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE search_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON search_events
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

ALTER TABLE search_learned ENABLE ROW LEVEL SECURITY;
ALTER TABLE search_learned FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON search_learned
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

ALTER TABLE search_learned_people ENABLE ROW LEVEL SECURITY;
ALTER TABLE search_learned_people FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON search_learned_people
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
