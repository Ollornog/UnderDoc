-- SPDX-License-Identifier: MIT
-- The addresses a wiki had before it moved in (T-192): an old path names the object it became, for everyone or for one
-- person alone (the private space of each person shares the same old path). GET of a path no route answers looks it up;
-- it leads there only where the reader may read the object, and answers as for any unknown address otherwise. The
-- import of the wiki writes them, in its own transaction; an object that goes takes its addresses with it.
CREATE TABLE old_addresses (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    -- The path as a request names it, decoded, with its leading slash.
    path   text NOT NULL CHECK (path LIKE '/%' AND length(path) <= 2000),
    -- '' for everyone, else the account it holds for alone.
    person text NOT NULL DEFAULT '',
    object text NOT NULL,
    PRIMARY KEY (tenant, path, person),
    FOREIGN KEY (tenant, object) REFERENCES objects (tenant, id) ON DELETE CASCADE
);

CREATE INDEX old_addresses_of_object ON old_addresses (tenant, object);

ALTER TABLE old_addresses ENABLE ROW LEVEL SECURITY;
ALTER TABLE old_addresses FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON old_addresses
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
