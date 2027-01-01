-- SPDX-License-Identifier: MIT
-- What an account opened itself, newest first (T-220): a list of its own, written only when the person opens something,
-- never derived from the log of access. An account may switch it off, which also empties it. Row-level security keeps it
-- to its tenant and, by the restrictive second policy, to the account of the request.
ALTER TABLE accounts ADD COLUMN recents_off boolean NOT NULL DEFAULT false;

CREATE TABLE recents (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    account text NOT NULL,
    object text NOT NULL,
    seen timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (tenant, account, object),
    FOREIGN KEY (tenant, account) REFERENCES accounts (tenant, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant, object) REFERENCES objects (tenant, id) ON DELETE CASCADE
);
CREATE INDEX recents_object ON recents (tenant, object);

ALTER TABLE recents ENABLE ROW LEVEL SECURITY;
ALTER TABLE recents FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON recents
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
CREATE POLICY account_only ON recents AS RESTRICTIVE
    USING (account = current_setting('underdoc.account', true)) WITH CHECK (account = current_setting('underdoc.account', true));
