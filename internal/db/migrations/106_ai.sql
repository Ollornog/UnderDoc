-- SPDX-License-Identifier: MIT
-- The model of a tenant and the log class of its uses (T-112, ADR-39, docs/ai.md).
--
-- ai_settings holds the one model a tenant set up: an OpenAI-compatible API at an address, under a name, with its limits.
-- Its key is not here: the vault seals it in secrets as ai:key, so underdoc rekey seals it again with every other
-- secret. Without a row, the tenant has no model and nothing is sent anywhere.
CREATE TABLE ai_settings (
    tenant          text PRIMARY KEY DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    url             text NOT NULL CHECK (length(url) BETWEEN 1 AND 500),
    model           text NOT NULL CHECK (length(model) BETWEEN 1 AND 200),
    timeout_s       integer NOT NULL CHECK (timeout_s BETWEEN 5 AND 120),
    max_tokens      integer NOT NULL CHECK (max_tokens BETWEEN 100 AND 4000),
    per_person_hour integer NOT NULL CHECK (per_person_hour BETWEEN 1 AND 1000),
    per_tenant_day  integer NOT NULL CHECK (per_tenant_day BETWEEN 1 AND 100000),
    changed         timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE ai_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON ai_settings
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

-- Every use of a model is an entry of a class of its own, ai (T-44): "ai" before the call (purpose, model, passages,
-- characters), "ai result" after it (tokens or why it failed), never a word of the text. The class wins over the mark of
-- an agent, which stays in via. audit_log.class is a stored column generated from this function: replacing the function
-- does not compute the rows already there again. No row has these actions before this migration, so none is wrong.
CREATE OR REPLACE FUNCTION log_class(action text, via text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE
        WHEN action IN ('ai', 'ai result') THEN 'ai'
        WHEN via = 'agent' THEN 'audit'
        WHEN action = 'open' THEN 'access'
        WHEN action = 'change' THEN 'versions'
        ELSE 'audit'
    END
$$;

ALTER TABLE log_settings ADD COLUMN ai_days integer NOT NULL DEFAULT 365 CHECK (ai_days BETWEEN 30 AND 3650);

-- The limits count the uses of the last day of a tenant, and of the last hour of a person.
CREATE INDEX audit_log_ai_uses ON audit_log (tenant, at) WHERE action = 'ai';
