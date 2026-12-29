-- SPDX-License-Identifier: MIT
-- Reviewed folders (T-35, ADR-33, M-20, docs/page-kinds.md#reviewed-folders). A collection, space or folder can be
-- switched to reviewed by whoever manages it, in the browser; it holds for everything below it, and nothing further
-- down switches it off. In a reviewed place a change of an agent to human documentation (how-to, explanation, tutorial
-- or no kind) does not change the page: it waits as a proposal, and a person who may change the page accepts it, with
-- their own rights, or drops it. The agent side and structure pages never wait. Files, their versions and notes in a
-- reviewed place are not changed by agents at all.
--
-- proposals holds what an agent asked for, never in blocks, block_versions or objects, which readers, versions, the
-- search and the export read: op is block (one block of a page: its new text, NULL to delete it; a new block has base
-- NULL and the ID it will get), title, tags, kind, description, fields, move, trash, or page (a new page, object is the
-- place it goes). base is the version of the block when the agent proposed it. author is whom the agent works for; a
-- newer proposal of the same author for the same thing replaces it under a new ID, so accepting names exactly what the
-- person saw.
--
-- The guard of the last resort: whatever an agent's connection changes of human documentation, files or their notes in
-- a reviewed place is refused when its transaction commits (SQLSTATE UD035), so a door the application forgot refuses
-- instead of publishing. The triggers are deferred, so a dry run that is undone, and the trial of a write that is turned
-- into proposals, pass. They take the lock of the mode shared, which a switch of the mode takes alone.

ALTER TABLE objects ADD COLUMN reviewed boolean NOT NULL DEFAULT false;

-- Whether an object lies in a reviewed place: it, or anything above it, is reviewed.
CREATE FUNCTION object_reviewed(obj text) RETURNS boolean LANGUAGE sql STABLE AS $$
    WITH RECURSIVE up AS (
        SELECT id, parent, reviewed, 1 AS depth FROM objects WHERE id = obj
        UNION ALL
        SELECT o.id, o.parent, o.reviewed, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent
        WHERE NOT up.reviewed AND up.depth < 1000
    )
    SELECT coalesce(bool_or(reviewed), false) FROM up
$$;

-- Whether a change of an object of this kind waits in a reviewed place: a page of human documentation, or a file.
CREATE FUNCTION reviewed_kind(kind text, page_kind text) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
    SELECT (kind = 'page' AND page_kind IN ('', 'how-to', 'explanation', 'tutorial')) OR kind = 'file'
$$;

CREATE TABLE proposals (
    tenant  text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    id      bigint GENERATED ALWAYS AS IDENTITY,
    object  text NOT NULL,
    op      text NOT NULL CHECK (op IN ('block', 'title', 'tags', 'kind', 'description', 'fields', 'move', 'trash', 'page')),
    block   text NOT NULL DEFAULT '' CHECK ((op = 'block') = (block <> '')),
    base    bigint,
    body    text CHECK (length(body) <= 100000),
    align   text,
    after   text,
    payload jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (octet_length(payload::text) <= 200000),
    author  text NOT NULL,
    wider   boolean NOT NULL DEFAULT false,
    at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, id),
    FOREIGN KEY (tenant, object) REFERENCES objects (tenant, id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX proposals_one_per_author ON proposals (tenant, object, op, block, author) WHERE op <> 'page';
CREATE INDEX proposals_by_object ON proposals (tenant, object, id);

ALTER TABLE proposals ENABLE ROW LEVEL SECURITY;
ALTER TABLE proposals FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON proposals
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

-- 7272886 is the lock of the mode (db.lockReviewed).
CREATE FUNCTION reviewed_refuse(what text) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'this place is reviewed: agents propose changes here, a person accepts them (%)', what USING ERRCODE = 'UD035';
END
$$;

CREATE FUNCTION reviewed_guard_blocks() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    pg text := CASE WHEN TG_OP = 'DELETE' THEN OLD.page ELSE NEW.page END;
BEGIN
    PERFORM pg_advisory_xact_lock_shared(7272886);
    IF EXISTS (SELECT 1 FROM objects WHERE id = pg AND reviewed_kind(kind, page_kind)) AND object_reviewed(pg) THEN
        PERFORM reviewed_refuse('block of ' || pg);
    END IF;
    RETURN NULL;
END
$$;

CREATE CONSTRAINT TRIGGER blocks_reviewed AFTER INSERT OR DELETE ON blocks DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION reviewed_guard_blocks();
CREATE CONSTRAINT TRIGGER blocks_reviewed_update AFTER UPDATE ON blocks DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent() AND (OLD.body, OLD.position, OLD.align, OLD.id) IS DISTINCT FROM (NEW.body, NEW.position, NEW.align, NEW.id))
    EXECUTE FUNCTION reviewed_guard_blocks();

CREATE FUNCTION reviewed_guard_objects() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_advisory_xact_lock_shared(7272886);
    IF TG_OP = 'INSERT' THEN
        IF reviewed_kind(NEW.kind, NEW.page_kind) AND object_reviewed(NEW.id) THEN
            PERFORM reviewed_refuse('new ' || NEW.kind);
        END IF;
        RETURN NULL;
    END IF;
    IF NEW.reviewed IS DISTINCT FROM OLD.reviewed THEN
        PERFORM reviewed_refuse('the mode of ' || NEW.id);
    END IF;
    -- What readers see of a page of human documentation or a file: also where it lies and whether it is in the trash.
    IF (reviewed_kind(OLD.kind, OLD.page_kind) OR reviewed_kind(NEW.kind, NEW.page_kind))
        AND (OLD.title, OLD.description, OLD.tags, OLD.kind, OLD.page_kind, OLD.parent, OLD.deleted_at, OLD.fields, OLD.width, OLD.contents, OLD.template)
            IS DISTINCT FROM (NEW.title, NEW.description, NEW.tags, NEW.kind, NEW.page_kind, NEW.parent, NEW.deleted_at, NEW.fields, NEW.width, NEW.contents, NEW.template)
        AND (object_reviewed(NEW.id) OR (OLD.parent IS NOT NULL AND object_reviewed(OLD.parent))) THEN
        PERFORM reviewed_refuse(NEW.kind || ' ' || NEW.id);
    END IF;
    -- Anything else that holds them: moved into a reviewed place or out of one, it takes them along. The trash marks
    -- every object below, so that is caught above.
    IF OLD.parent IS DISTINCT FROM NEW.parent AND NOT NEW.reviewed
        AND (OLD.parent IS NOT NULL AND object_reviewed(OLD.parent)) IS DISTINCT FROM (NEW.parent IS NOT NULL AND object_reviewed(NEW.parent))
        AND EXISTS (WITH RECURSIVE down AS (
                SELECT id, kind, page_kind, 1 AS depth FROM objects WHERE parent = NEW.id
                UNION ALL SELECT c.id, c.kind, c.page_kind, down.depth + 1 FROM objects c JOIN down ON c.parent = down.id WHERE down.depth < 1000
            ) SELECT 1 FROM down WHERE reviewed_kind(kind, page_kind)) THEN
        PERFORM reviewed_refuse(NEW.kind || ' ' || NEW.id);
    END IF;
    RETURN NULL;
END
$$;

CREATE CONSTRAINT TRIGGER objects_reviewed AFTER INSERT OR UPDATE ON objects DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION reviewed_guard_objects();

-- Attachments and passwords in the text of a page, versions and notes of a file.
CREATE FUNCTION reviewed_guard_held() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    holder text := CASE WHEN TG_OP = 'DELETE' THEN to_jsonb(OLD) ELSE to_jsonb(NEW) END ->> TG_ARGV[0];
BEGIN
    PERFORM pg_advisory_xact_lock_shared(7272886);
    -- A version or the readers of a password in the text belong to the page of the password.
    IF TG_ARGV[0] = 'secret' THEN
        holder := (SELECT page FROM page_secrets WHERE id = holder);
    END IF;
    IF EXISTS (SELECT 1 FROM objects WHERE id = holder AND reviewed_kind(kind, page_kind)) AND object_reviewed(holder) THEN
        PERFORM reviewed_refuse(TG_TABLE_NAME || ' of ' || holder);
    END IF;
    RETURN NULL;
END
$$;

CREATE CONSTRAINT TRIGGER attachments_reviewed AFTER INSERT OR UPDATE OR DELETE ON attachments DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION reviewed_guard_held('page');
CREATE CONSTRAINT TRIGGER file_versions_reviewed AFTER INSERT OR UPDATE OR DELETE ON file_versions DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION reviewed_guard_held('file');
CREATE CONSTRAINT TRIGGER file_notes_reviewed AFTER INSERT OR UPDATE OR DELETE ON file_notes DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION reviewed_guard_held('file');
CREATE CONSTRAINT TRIGGER page_secrets_reviewed AFTER INSERT OR UPDATE OR DELETE ON page_secrets DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION reviewed_guard_held('page');
CREATE CONSTRAINT TRIGGER page_secret_versions_reviewed AFTER INSERT OR UPDATE OR DELETE ON page_secret_versions DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION reviewed_guard_held('secret');
CREATE CONSTRAINT TRIGGER page_secret_readers_reviewed AFTER INSERT OR UPDATE OR DELETE ON page_secret_readers DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION reviewed_guard_held('secret');
