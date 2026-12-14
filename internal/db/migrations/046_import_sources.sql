-- SPDX-License-Identifier: MIT
-- Where an imported object came from (T-28): an import of a Git Markdown wiki keeps, per space, folder and page, how it
-- was written there (file name, front matter as written, line ends, the exact text of links it turned into links to
-- objects), so the export writes the wiki back without a difference. It is a record of the program, read by the export
-- only; it goes with its object. JSON in bytea, since a record may hold any byte of a kept file.
CREATE TABLE import_sources (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    object text NOT NULL,
    source bytea NOT NULL,
    PRIMARY KEY (tenant, object),
    FOREIGN KEY (tenant, object) REFERENCES objects (tenant, id) ON DELETE CASCADE
);
ALTER TABLE import_sources ENABLE ROW LEVEL SECURITY;
ALTER TABLE import_sources FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON import_sources
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
