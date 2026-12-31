-- SPDX-License-Identifier: MIT
-- The trash of a list (T-184, docs/lists.md#the-trash-of-a-list): a deleted row or field stays until it is restored,
-- emptied or its time is up. A row is marked and keeps its versions and hints of AI. A field is marked too, and its
-- values move out of data into trashed, in the rows and in every version, so whatever reads data never sees them;
-- restoring the field moves them back. trashed counts in the storage of the tenant like data: it goes with the trash.

ALTER TABLE list_fields
    ADD COLUMN deleted_at timestamptz,
    ADD COLUMN deleted_by text NOT NULL DEFAULT '';

-- A field in the trash does not hold its name: a new one may take it.
DROP INDEX list_fields_name;
CREATE UNIQUE INDEX list_fields_name ON list_fields (tenant, list, lower(name)) WHERE deleted_at IS NULL;

ALTER TABLE list_rows
    ADD COLUMN deleted_at timestamptz,
    ADD COLUMN deleted_by text NOT NULL DEFAULT '',
    ADD COLUMN trashed jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(trashed) = 'object');

ALTER TABLE list_row_history
    ADD COLUMN trashed jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(trashed) = 'object');

-- The sizes count the values in the trash too. Existing rows have none, so what is counted already stays right.
ALTER TABLE list_rows DROP COLUMN size;
ALTER TABLE list_rows ADD COLUMN size bigint GENERATED ALWAYS AS
    (octet_length(data::text) + CASE WHEN trashed = '{}'::jsonb THEN 0 ELSE octet_length(trashed::text) END) STORED;
ALTER TABLE list_row_history DROP COLUMN size;
ALTER TABLE list_row_history ADD COLUMN size bigint GENERATED ALWAYS AS
    (octet_length(data::text) + CASE WHEN trashed = '{}'::jsonb THEN 0 ELSE octet_length(trashed::text) END) STORED;

CREATE INDEX list_rows_trash ON list_rows (tenant, deleted_at) WHERE deleted_at IS NOT NULL;
CREATE INDEX list_fields_trash ON list_fields (tenant, deleted_at) WHERE deleted_at IS NOT NULL;
