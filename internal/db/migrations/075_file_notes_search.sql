-- SPDX-License-Identifier: MIT
-- The notes and the summary of a file are found (T-87): a change of them, however it came (written, copied, imported,
-- removed with their file), puts the file into the queue of 019_search.sql.
CREATE FUNCTION search_queue_notes() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        PERFORM search_enqueue(OLD.tenant, ARRAY[OLD.file]);
    ELSE
        PERFORM search_enqueue(NEW.tenant, ARRAY[NEW.file]);
    END IF;
    RETURN NULL;
END
$$;

CREATE TRIGGER file_notes_to_search AFTER INSERT OR UPDATE OF notes, summary OR DELETE ON file_notes
    FOR EACH ROW EXECUTE FUNCTION search_queue_notes();
