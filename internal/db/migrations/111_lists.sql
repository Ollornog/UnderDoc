-- SPDX-License-Identifier: MIT
-- Native lists (T-107, ADR-27): a list is an object of the kind "list" of the module Lists; its fields are data, its rows
-- JSONB keyed by the IDs of the fields, and each row keeps every version of itself. The rights are those of the object.
-- Everything here goes with the object when it is deleted for good.

CREATE TABLE list_fields (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    list text NOT NULL,
    id text NOT NULL,
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    type text NOT NULL CHECK (type IN ('text', 'number', 'date', 'checkbox', 'rating', 'select', 'multiselect', 'person')),
    choices text[] NOT NULL DEFAULT '{}',
    position integer NOT NULL,
    PRIMARY KEY (tenant, list, id),
    FOREIGN KEY (tenant, list) REFERENCES objects (tenant, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX list_fields_name ON list_fields (tenant, list, lower(name));

CREATE TABLE list_rows (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    list text NOT NULL,
    id text NOT NULL,
    position bigint NOT NULL,
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    data jsonb NOT NULL CHECK (jsonb_typeof(data) = 'object'),
    size bigint GENERATED ALWAYS AS (octet_length(data::text)) STORED,
    created_by text NOT NULL,
    created timestamptz NOT NULL DEFAULT now(),
    changed_by text NOT NULL,
    changed timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, list, id),
    FOREIGN KEY (tenant, list) REFERENCES objects (tenant, id) ON DELETE CASCADE
);
CREATE INDEX list_rows_order ON list_rows (tenant, list, position, id);

CREATE TABLE list_row_history (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    list text NOT NULL,
    row_id text NOT NULL,
    version integer NOT NULL,
    data jsonb NOT NULL CHECK (jsonb_typeof(data) = 'object'),
    size bigint GENERATED ALWAYS AS (octet_length(data::text)) STORED,
    author text NOT NULL,
    at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, list, row_id, version),
    FOREIGN KEY (tenant, list, row_id) REFERENCES list_rows (tenant, list, id) ON DELETE CASCADE
);

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['list_fields', 'list_rows', 'list_row_history'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_only ON %I USING (tenant = current_setting(''underdoc.tenant'', true)) WITH CHECK (tenant = current_setting(''underdoc.tenant'', true))', t);
    END LOOP;
END
$$;

-- Rows and their history count in the storage of the tenant (ADR-23), as blocks do.
CREATE TRIGGER list_rows_storage AFTER INSERT OR UPDATE OR DELETE ON list_rows
    FOR EACH ROW EXECUTE FUNCTION storage_of_sizes();
CREATE TRIGGER list_row_history_storage AFTER INSERT OR UPDATE OR DELETE ON list_row_history
    FOR EACH ROW EXECUTE FUNCTION storage_of_sizes();
