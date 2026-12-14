-- SPDX-License-Identifier: MIT
-- Whether a later reader gets the old versions (T-67, decided by the maintainer on 2026-12-14). Whoever begins to read
-- through an entry for the whole tenant or through a link, without anyone being asked at that moment (a new account, an
-- account unlocked, a service account turned into a person, a link taken), gets the history as the tenant sets it; a
-- choice stored on the entry or the link by whoever gave it holds instead, where there is one. Both are resolved when
-- the account begins to read and written into read_since then: changing them later gives nothing back and takes nothing
-- away.
--
-- history on grants and share_links: true the whole history, false from the moment the account begins to read, NULL no
-- choice. Only who manages the object stores true; on a link it holds only while its maker still manages the object.
ALTER TABLE grants ADD COLUMN history boolean;
ALTER TABLE share_links ADD COLUMN history boolean;

-- The setting of the tenant: a deliberate exception, an administrator decides for objects they may not manage. Every
-- change goes into the log with who made it and what it was before.
CREATE TABLE history_settings (
    tenant        text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    later_readers boolean NOT NULL DEFAULT false,
    changed       timestamptz NOT NULL DEFAULT now(),
    changed_by    text NOT NULL DEFAULT '',
    PRIMARY KEY (tenant)
);

ALTER TABLE history_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE history_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON history_settings
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
