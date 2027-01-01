-- SPDX-License-Identifier: MIT
-- Saved searches of the module Saved searches (T-207, ADR-16, ADR-50). A saved search is an object of the kind search
-- (ADR-38): its title, place and rights are those of the object; this table holds its query, strategy and filters, in
-- the form db.SavedQuery checks. No hit is ever kept: the search runs again with the rights of whoever opens it.
CREATE TABLE saved_searches (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    object text NOT NULL,
    query jsonb NOT NULL CHECK (jsonb_typeof(query) = 'object' AND octet_length(query::text) <= 16384),
    PRIMARY KEY (tenant, object),
    FOREIGN KEY (tenant, object) REFERENCES objects (tenant, id) ON DELETE CASCADE
);
ALTER TABLE saved_searches ENABLE ROW LEVEL SECURITY;
ALTER TABLE saved_searches FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON saved_searches
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
