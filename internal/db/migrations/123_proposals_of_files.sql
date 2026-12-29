-- SPDX-License-Identifier: MIT
-- Proposals instead of refusals in reviewed places (T-124, docs/page-kinds.md#reviewed-folders). Since T-35 an agent in a
-- reviewed place was refused files, attachments, file notes, moves across the border of the place, blocks moved between
-- pages and bringing something back; each of them waits now as a proposal a person accepts with their own rights.
--
-- New ops of a proposal:
--   file      a new file, object is the folder it goes into; its bytes are blob, size, name and content_type
--   version   a new version of a file, object is the file
--   attach    an attachment of a page, object is the page; block holds nothing, payload the ID it gets
--   notes     the notes or the summary of a file, object is the file
--   terms     the search terms of a page alone (T-63), object is the page
--   blockmove a block moved into another page, object is the page it leaves, block the block
--   section   the section a heading opens, moved into another page, object is the page it leaves, block the heading
--   restore   something brought back from the trash, object is the place it comes back to, block what comes back
--   removed   blocks deleted everywhere brought back into their page, object is the page, block the number of the removal
--
-- was is what the proposal changes as it stood when the agent proposed it: accepting refuses (stale) where it changed
-- since, so a person never sets a value over one somebody set meanwhile without seeing it.
--
-- The bytes of a proposed file lie in the store as every file does (the table blobs), named by proposals.blob, so the
-- cleaning of the store keeps them while the proposal waits (blobRefs). Nobody but who may decide the proposal reads
-- them, and they count in the storage of the tenant with the proposal, as a version of a file does.

ALTER TABLE proposals DROP CONSTRAINT proposals_op_check;
ALTER TABLE proposals ADD CONSTRAINT proposals_op_check CHECK (op IN ('block', 'title', 'tags', 'kind', 'description', 'fields',
    'move', 'trash', 'page', 'file', 'version', 'attach', 'notes', 'terms', 'blockmove', 'section', 'restore', 'removed'));

-- block names what of the object a proposal is about where one object holds many: a block, a trashed object, a removal.
-- The check of migration 086 names two columns, so PostgreSQL named it after the table alone.
ALTER TABLE proposals DROP CONSTRAINT proposals_check;
ALTER TABLE proposals ADD CONSTRAINT proposals_block_check
    CHECK ((op IN ('block', 'blockmove', 'section', 'restore', 'removed')) = (block <> ''));

ALTER TABLE proposals ADD COLUMN was jsonb CHECK (octet_length(was::text) <= 200000);
ALTER TABLE proposals ADD COLUMN blob text;
ALTER TABLE proposals ADD COLUMN size bigint NOT NULL DEFAULT 0 CHECK (size >= 0);
ALTER TABLE proposals ADD COLUMN name text CHECK (length(name) <= 255);
ALTER TABLE proposals ADD COLUMN content_type text CHECK (length(content_type) <= 255);
ALTER TABLE proposals ADD CONSTRAINT proposals_blob_check
    CHECK ((blob IS NOT NULL) = (op IN ('file', 'version', 'attach')) AND (blob IS NOT NULL OR size = 0));
ALTER TABLE proposals ADD CONSTRAINT proposals_blob_fkey FOREIGN KEY (tenant, blob) REFERENCES blobs (tenant, sha256);

-- One proposal per object, kind of change, block and person, but for what only adds: a new page, file or attachment.
DROP INDEX proposals_one_per_author;
CREATE UNIQUE INDEX proposals_one_per_author ON proposals (tenant, object, op, block, author) WHERE op NOT IN ('page', 'file', 'attach');

-- The storage of the tenant counts the bytes of a proposed file and what it remembers, besides its text and value.
CREATE OR REPLACE FUNCTION storage_of_proposals() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        PERFORM storage_add(NEW.tenant, octet_length(coalesce(NEW.body, '')) + octet_length(NEW.payload::text)
            + octet_length(coalesce(NEW.was::text, '')) + NEW.size);
    ELSIF TG_OP = 'DELETE' THEN
        PERFORM storage_add(OLD.tenant, -(octet_length(coalesce(OLD.body, '')) + octet_length(OLD.payload::text)
            + octet_length(coalesce(OLD.was::text, '')) + OLD.size));
    ELSE
        PERFORM storage_add(NEW.tenant, octet_length(coalesce(NEW.body, '')) + octet_length(NEW.payload::text)
            + octet_length(coalesce(NEW.was::text, '')) + NEW.size
            - octet_length(coalesce(OLD.body, '')) - octet_length(OLD.payload::text)
            - octet_length(coalesce(OLD.was::text, '')) - OLD.size);
    END IF;
    RETURN NULL;
END
$$;
