-- SPDX-License-Identifier: MIT
-- The rows of a list are in the search index (T-206), a person field by the name of the account. A new name queues the
-- lists that name the account in a live row, besides what it owns (019). Every other change of a row or a field also
-- touches its list, which queues it (019).

CREATE OR REPLACE FUNCTION search_queue_account() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.name IS DISTINCT FROM OLD.name THEN
        PERFORM search_enqueue(NEW.tenant, ARRAY(
            SELECT id FROM objects WHERE tenant = NEW.tenant AND owner = NEW.id
            UNION
            SELECT r.list FROM list_rows r
                JOIN list_fields f ON f.tenant = r.tenant AND f.list = r.list AND f.type = 'person' AND f.deleted_at IS NULL
                WHERE r.tenant = NEW.tenant AND r.deleted_at IS NULL AND r.data ->> f.id = NEW.id));
    END IF;
    RETURN NEW;
END
$$;
