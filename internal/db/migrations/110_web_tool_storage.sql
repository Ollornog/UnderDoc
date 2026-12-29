-- SPDX-License-Identifier: MIT
-- The files of web tools count in the storage of their tenant (ADR-23), every version with its size, as the versions of
-- a file do.

CREATE TRIGGER web_tool_versions_storage AFTER INSERT OR UPDATE OR DELETE ON web_tool_versions
    FOR EACH ROW EXECUTE FUNCTION storage_of_sizes();

-- What the tools there are take, added once as their tenant (row-level security holds for the owner too).
DO $$
DECLARE t record;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM set_config('underdoc.tenant', t.id, true);
        PERFORM storage_add(t.id, (SELECT coalesce(sum(size), 0)::bigint FROM web_tool_versions WHERE tenant = t.id));
    END LOOP;
    PERFORM set_config('underdoc.tenant', '', true);
END
$$;
