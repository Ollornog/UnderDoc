-- SPDX-License-Identifier: MIT
-- The reads of agents scale with many accounts (B-8). A read kept every account that read its object, and a write
-- compared its readers with each read by containment of whole lists. Now a read keeps whether every person reads it, how
-- many accounts do and a hash of the sorted list; the list itself when not every person reads it, or when a service
-- account reads it too (every person says nothing about service accounts), once per tenant and hash in reader_sets. A
-- write compares by a set difference with each of the few distinct lists of its window.
--
-- Every person: every account that is no service account and not locked. Accounts that came in or were unlocked after a
-- read do not count against it (accounts.unlocked keeps when an account was unlocked last).

CREATE FUNCTION reader_hash(readers text[]) RETURNS bytea LANGUAGE sql IMMUTABLE AS $$
    SELECT sha256(convert_to(array_to_string(readers, E'\n'), 'UTF8'))
$$;

CREATE TABLE reader_sets (
    tenant  text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    hash    bytea NOT NULL,
    readers text[] NOT NULL,
    PRIMARY KEY (tenant, hash)
);
ALTER TABLE reader_sets ENABLE ROW LEVEL SECURITY;
ALTER TABLE reader_sets FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON reader_sets
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

ALTER TABLE agent_reads ADD COLUMN everyone boolean NOT NULL DEFAULT false;
ALTER TABLE agent_reads ADD COLUMN readers_count integer NOT NULL DEFAULT 0;
ALTER TABLE agent_reads ADD COLUMN readers_hash bytea;
ALTER TABLE agent_reads ADD CONSTRAINT agent_reads_set FOREIGN KEY (tenant, readers_hash) REFERENCES reader_sets (tenant, hash);
CREATE INDEX agent_reads_by_set ON agent_reads (tenant, readers_hash) WHERE readers_hash IS NOT NULL;

ALTER TABLE accounts ADD COLUMN unlocked timestamptz;

-- The reads kept so far move over: their lists go into reader_sets, every read gets its hash. A read whose list holds
-- every person of its tenant counts as read by everyone.
ALTER TABLE agent_reads NO FORCE ROW LEVEL SECURITY;
ALTER TABLE reader_sets NO FORCE ROW LEVEL SECURITY;
ALTER TABLE accounts NO FORCE ROW LEVEL SECURITY;
UPDATE agent_reads r SET everyone = NOT EXISTS (
        SELECT 1 FROM accounts a WHERE a.tenant = r.tenant AND a.locked IS NULL AND NOT a.service AND NOT a.id = ANY (r.readers)),
    readers_count = cardinality(r.readers);
INSERT INTO reader_sets (tenant, hash, readers)
SELECT DISTINCT ON (r.tenant, reader_hash(r.readers)) r.tenant, reader_hash(r.readers), r.readers FROM agent_reads r WHERE NOT r.everyone
    OR EXISTS (SELECT 1 FROM accounts a WHERE a.tenant = r.tenant AND a.service AND a.id = ANY (r.readers));
UPDATE agent_reads r SET readers_hash = reader_hash(r.readers) WHERE NOT r.everyone
    OR EXISTS (SELECT 1 FROM accounts a WHERE a.tenant = r.tenant AND a.service AND a.id = ANY (r.readers));
ALTER TABLE accounts FORCE ROW LEVEL SECURITY;
ALTER TABLE reader_sets FORCE ROW LEVEL SECURITY;
ALTER TABLE agent_reads FORCE ROW LEVEL SECURITY;

ALTER TABLE agent_reads DROP COLUMN readers;
ALTER TABLE agent_reads ADD CONSTRAINT agent_reads_everyone_or_set CHECK (everyone OR readers_hash IS NOT NULL);
