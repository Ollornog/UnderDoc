-- SPDX-License-Identifier: MIT
-- The files of a reviewed space are reviewed too (T-35, follow-up): a root of the view Files that a collection names
-- as its files (space_files) holds the mode of that collection, so an agent cannot change there what it may not change
-- in the pages of the space. Changing which root a reviewed space names is refused to agents as well.

-- space_reviewed tells whether a collection holds the mode, set on it or above it; it does not follow linked files, so
-- the two functions never call each other in a circle.
CREATE FUNCTION space_reviewed(obj text) RETURNS boolean LANGUAGE sql STABLE AS $$
    WITH RECURSIVE up AS (
        SELECT id, parent, reviewed, 1 AS depth FROM objects WHERE id = obj
        UNION ALL
        SELECT o.id, o.parent, o.reviewed, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent
        WHERE NOT up.reviewed AND up.depth < 1000
    )
    SELECT coalesce(bool_or(reviewed), false) FROM up
$$;

CREATE OR REPLACE FUNCTION object_reviewed(obj text) RETURNS boolean LANGUAGE sql STABLE AS $$
    WITH RECURSIVE up AS (
        SELECT id, parent, reviewed, 1 AS depth FROM objects WHERE id = obj
        UNION ALL
        SELECT o.id, o.parent, o.reviewed, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent
        WHERE NOT up.reviewed AND up.depth < 1000
    )
    SELECT coalesce(bool_or(reviewed), false) OR EXISTS (
        SELECT 1 FROM space_files sf JOIN up ON sf.root = up.id WHERE space_reviewed(sf.space)
    ) FROM up
$$;

CREATE FUNCTION reviewed_guard_space_files() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_advisory_xact_lock_shared(7272886);
    IF (TG_OP <> 'INSERT' AND (space_reviewed(OLD.space) OR object_reviewed(OLD.root)))
        OR (TG_OP <> 'DELETE' AND space_reviewed(NEW.space)) THEN
        PERFORM reviewed_refuse('files of ' || CASE WHEN TG_OP = 'DELETE' THEN OLD.space ELSE NEW.space END);
    END IF;
    RETURN NULL;
END
$$;

CREATE CONSTRAINT TRIGGER space_files_reviewed AFTER INSERT OR UPDATE OR DELETE ON space_files DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION reviewed_guard_space_files();
