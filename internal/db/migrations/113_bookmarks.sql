-- SPDX-License-Identifier: MIT
-- Bookmarks of the module Bookmarks (M-25, T-118). A bookmark is an object of the kind bookmark (ADR-38): its title, tags,
-- place and rights are those of the object; this table holds its address and what was said of it. Nothing of the linked
-- site is ever kept: no picture, no icon, no text of it.
CREATE TABLE bookmarks (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    object text NOT NULL,
    url text NOT NULL CHECK (length(url) BETWEEN 1 AND 4096 AND url ~ '^https?://'),
    description text NOT NULL DEFAULT '' CHECK (length(description) <= 4000),
    -- When the bookmark was made in the browser it came from; null for one made here.
    added timestamptz,
    PRIMARY KEY (tenant, object),
    FOREIGN KEY (tenant, object) REFERENCES objects (tenant, id) ON DELETE CASCADE
);
CREATE INDEX bookmarks_by_url ON bookmarks (tenant, url);
ALTER TABLE bookmarks ENABLE ROW LEVEL SECURITY;
ALTER TABLE bookmarks FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON bookmarks
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
