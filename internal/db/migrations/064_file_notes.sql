-- SPDX-License-Identifier: MIT
-- Notes and a summary of a file (T-59, docs/files.md#notes-and-a-summary): free text about a file, and a summary of its
-- content with the SHA-256 of the version it was written for (summary_for), so that a summary of an older version shows
-- as old, and the mark that an agent wrote it (summary_ai), which a change by hand takes away. An import of a team wiki
-- brings them from the list of its store (T-28); a value there that looks like a password stays in the record of the
-- store only and is never shown (notes_kept, summary_kept), until a person writes the field anew.
CREATE TABLE file_notes (
    tenant       text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    file         text NOT NULL,
    notes        text NOT NULL DEFAULT '',
    summary      text NOT NULL DEFAULT '',
    summary_ai   boolean NOT NULL DEFAULT false,
    summary_for  text NOT NULL DEFAULT '' CHECK (length(summary_for) <= 200),
    notes_kept   boolean NOT NULL DEFAULT false,
    summary_kept boolean NOT NULL DEFAULT false,
    changed_by   text NOT NULL DEFAULT '',
    changed      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, file),
    FOREIGN KEY (tenant, file) REFERENCES objects (tenant, id) ON DELETE CASCADE
);

ALTER TABLE file_notes ENABLE ROW LEVEL SECURITY;
ALTER TABLE file_notes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON file_notes
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
