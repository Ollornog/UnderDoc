-- SPDX-License-Identifier: MIT
-- The favorites of an account (T-219, M-16): a person marks collections, pages and files with a star, and the mark follows
-- the account from browser to browser. A favorite gives no right: what the account may not read, or what lies in the
-- trash, is not shown, and the row stays until the object or the account goes. The old mark of the settings of the
-- workspace (the key fav) is not carried over: no person could set it, the app marked every collection itself.
CREATE TABLE favorites (
    tenant  text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    account text NOT NULL,
    object  text NOT NULL,
    added   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, account, object),
    FOREIGN KEY (tenant, account) REFERENCES accounts (tenant, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant, object) REFERENCES objects (tenant, id) ON DELETE CASCADE
);
CREATE INDEX favorites_of_object ON favorites (tenant, object);
ALTER TABLE favorites ENABLE ROW LEVEL SECURITY;
ALTER TABLE favorites FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON favorites
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
-- Beyond the tenant, a connection sees the favorites of the account its request is for, and of no other. Restrictive: it
-- narrows the rule of the tenant and never widens it.
CREATE POLICY account_only ON favorites AS RESTRICTIVE
    USING (account = current_setting('underdoc.account', true)) WITH CHECK (account = current_setting('underdoc.account', true));
