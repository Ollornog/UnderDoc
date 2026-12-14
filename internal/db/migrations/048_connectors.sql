-- SPDX-License-Identifier: MIT
-- Sources of outside systems (T-31, ADR-34, docs/connectors.md): each set up by an administrator of the tenant under a
-- name that is the scheme of its addresses, of a kind the program carries, with its settings (never a credential: that
-- is sealed in secrets under connector:<name>, or connector:<name>:<hash of the account> for one per person, ADR-7), a
-- timeout, and who may use it: everyone of the tenant, or persons by their account and groups by their name; agents
-- unless kept out.
CREATE TABLE connectors (
    tenant     text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    name       text NOT NULL CHECK (name ~ '^[a-z][a-z0-9-]{1,30}$'),
    kind       text NOT NULL CHECK (kind ~ '^[a-z][a-z0-9-]{1,30}$'),
    title      text NOT NULL DEFAULT '' CHECK (length(title) <= 200),
    settings   jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(settings) = 'object'),
    timeout_ms integer NOT NULL CHECK (timeout_ms BETWEEN 1000 AND 60000),
    credential text NOT NULL CHECK (credential IN ('none', 'shared', 'person')),
    everyone   boolean NOT NULL DEFAULT false,
    persons    text[] NOT NULL DEFAULT '{}',
    groups     text[] NOT NULL DEFAULT '{}',
    no_agents  boolean NOT NULL DEFAULT false,
    changed    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, name)
);

ALTER TABLE connectors ENABLE ROW LEVEL SECURITY;
ALTER TABLE connectors FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON connectors
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
