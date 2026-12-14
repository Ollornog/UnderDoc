-- SPDX-License-Identifier: MIT
-- Web tools (T-60, docs/web-tools.md): HTML tools of a collection or folder, each with its own files and its last five
-- versions. A tool is no page and no file: it has the rights of the place it belongs to, and runs only in a sandbox
-- without an origin of its own. Its files are blobs of the content store; a version names them in a JSON list.
CREATE TABLE web_tools (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    id text NOT NULL,
    place text NOT NULL,
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 121 AND name !~ '[/\\]'),
    title text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description text NOT NULL DEFAULT '',
    created_by text NOT NULL,
    created timestamptz NOT NULL DEFAULT now(),
    changed timestamptz NOT NULL DEFAULT now(),
    -- source is the record of a tool a team wiki brought (tools/.meta/<name>.json as it came), for the export.
    source jsonb,
    PRIMARY KEY (tenant, id),
    UNIQUE (tenant, place, name),
    FOREIGN KEY (tenant, place) REFERENCES objects (tenant, id) ON DELETE CASCADE
);
CREATE TABLE web_tool_versions (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    tool text NOT NULL,
    number integer NOT NULL CHECK (number > 0),
    files jsonb NOT NULL CHECK (jsonb_typeof(files) = 'array'),
    start text NOT NULL,
    size bigint NOT NULL CHECK (size >= 0),
    author text NOT NULL,
    at timestamptz NOT NULL DEFAULT now(),
    -- source is the record of a version a team wiki brought (its folder in tools/.archiv and its .meta.json), for the export.
    source jsonb,
    PRIMARY KEY (tenant, tool, number),
    FOREIGN KEY (tenant, tool) REFERENCES web_tools (tenant, id) ON DELETE CASCADE
);
ALTER TABLE web_tools ENABLE ROW LEVEL SECURITY;
ALTER TABLE web_tools FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON web_tools
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
ALTER TABLE web_tool_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE web_tool_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON web_tool_versions
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
