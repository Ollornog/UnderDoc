-- SPDX-License-Identifier: MIT
-- The log class of what the server fetched for a tenant (T-120, ADR-40 point 10, docs/news.md): each round of the module
-- News writes one entry per host, "feeds", with the host and how many fetches, never an address or what a feed held. It
-- is a class of its own, so a tenant keeps it as long as it wants beside the audit. The CASE is that of 106 with the line
-- for feeds; audit_log.class is a stored column generated from this function, so entries written before stay audit (the
-- job of 114 comes in the same release, so an instance has none).
CREATE OR REPLACE FUNCTION log_class(action text, via text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE
        WHEN action IN ('ai', 'ai result') THEN 'ai'
        WHEN action = 'feeds' THEN 'feeds'
        WHEN via = 'agent' THEN 'audit'
        WHEN action = 'open' THEN 'access'
        WHEN action = 'change' THEN 'versions'
        ELSE 'audit'
    END
$$;

ALTER TABLE log_settings ADD COLUMN feeds_days integer NOT NULL DEFAULT 365 CHECK (feeds_days BETWEEN 30 AND 3650);
