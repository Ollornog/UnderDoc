-- SPDX-License-Identifier: MIT
-- Agents edit lists, with the hint of AI (T-129, ADR-33, docs/lists.md#changes-by-agents). Every version of a row knows
-- whether an agent wrote it, from the connection as for blocks (migration 034), never from what a client sends.
--
-- list_row_marks holds, per row, the change of agents nobody has checked yet: base is the version before the first of them
-- (NULL when an agent made the row), head the latest, which a check or a taking back has to name. list_field_marks holds
-- the same for a field, which has no versions: made tells that an agent made it, name and choices are what it was before
-- the first change of agents, head counts their changes. author is whom the agent worked for, wider the mark of reading
-- what fewer may read (T-38). A check, a person's own change or the end of the row or field ends it.
--
-- In a reviewed place (T-35) agents change no list: rows, their versions and fields are refused at commit, as files are.

ALTER TABLE list_row_history ADD COLUMN agent boolean NOT NULL DEFAULT false;

CREATE TRIGGER list_row_history_agent BEFORE INSERT OR UPDATE ON list_row_history
    FOR EACH ROW EXECUTE FUNCTION block_version_agent();

CREATE TABLE list_row_marks (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    list text NOT NULL,
    row_id text NOT NULL,
    base integer,
    head integer NOT NULL,
    wider boolean NOT NULL DEFAULT false,
    author text NOT NULL,
    at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, list, row_id),
    FOREIGN KEY (tenant, list, row_id) REFERENCES list_rows (tenant, list, id) ON DELETE CASCADE
);

CREATE TABLE list_field_marks (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    list text NOT NULL,
    field text NOT NULL,
    made boolean NOT NULL,
    name text NOT NULL DEFAULT '' CHECK (length(name) <= 100),
    choices text[] NOT NULL DEFAULT '{}',
    head integer NOT NULL DEFAULT 1,
    wider boolean NOT NULL DEFAULT false,
    author text NOT NULL,
    at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, list, field),
    FOREIGN KEY (tenant, list, field) REFERENCES list_fields (tenant, list, id) ON DELETE CASCADE
);

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['list_row_marks', 'list_field_marks'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_only ON %I USING (tenant = current_setting(''underdoc.tenant'', true)) WITH CHECK (tenant = current_setting(''underdoc.tenant'', true))', t);
    END LOOP;
END
$$;

-- The guard of the last resort for lists in a reviewed place, as reviewed_guard_held (migration 086) for files.
CREATE FUNCTION reviewed_guard_lists() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    holder text := CASE WHEN TG_OP = 'DELETE' THEN OLD.list ELSE NEW.list END;
BEGIN
    PERFORM pg_advisory_xact_lock_shared(7272886);
    IF object_reviewed(holder) THEN
        PERFORM reviewed_refuse(TG_TABLE_NAME || ' of ' || holder);
    END IF;
    RETURN NULL;
END
$$;

CREATE CONSTRAINT TRIGGER list_rows_reviewed AFTER INSERT OR UPDATE OR DELETE ON list_rows DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION reviewed_guard_lists();
CREATE CONSTRAINT TRIGGER list_row_history_reviewed AFTER INSERT OR UPDATE OR DELETE ON list_row_history DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION reviewed_guard_lists();
CREATE CONSTRAINT TRIGGER list_fields_reviewed AFTER INSERT OR UPDATE OR DELETE ON list_fields DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION reviewed_guard_lists();
