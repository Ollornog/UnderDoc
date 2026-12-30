-- SPDX-License-Identifier: MIT
-- Which versions of a page show which attachment is kept as they are written (M15 of review round 11a). The rule of
-- migration 136 stays as it is; attachment_seen read every version of the page, with a regular expression, for every
-- attachment, twice for one that is hidden: a list of 300 attachments of a page of 6,000 versions took seconds for a
-- later reader, and every writer drives the versions up. Now it is a lookup in attachment_shows.
--
-- One row per attachment and block of a page whose versions ever showed it, with when the block went on without it
-- (gone): the earliest time of a version of the block after the last one that showed it, NULL while that one is still
-- the block's last. A version that showed the attachment and that no later version of its block had replaced before the
-- horizon is there exactly where gone is NULL or not before the horizon, as that earliest time only grows from one
-- showing version to the next. So attachment_seen asks the same as before: shown in no version, or shown in a version
-- that was the text when the reader came or came after. A row changes only where the block takes the attachment out or
-- puts it back, not with every edit.

-- The attachments of the page pg a text shows: each address whole, a1 is not shown by a10 (the digits are taken as far
-- as they go), and one right after another counts too. What the CHECK of attachments.id allows, no more; whether the
-- attachment is there does not matter, an address may come before its upload.
CREATE FUNCTION attachments_shown(body text, pg text) RETURNS text[] LANGUAGE sql IMMUTABLE AS $$
    SELECT coalesce(array_agg(DISTINCT m[1]), '{}')
    FROM regexp_matches(body, '/api/pages/' || pg || '/attachments/(a[1-9][0-9]*)', 'g') m
    WHERE length(m[1]) <= 10
$$;

CREATE TABLE attachment_shows (
    tenant     text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    page       text NOT NULL,
    attachment text NOT NULL,
    block      text NOT NULL,
    gone       timestamptz,
    PRIMARY KEY (tenant, page, attachment, block),
    FOREIGN KEY (tenant, page) REFERENCES objects (tenant, id) ON DELETE CASCADE
);

CREATE INDEX attachment_shows_of_block ON attachment_shows (tenant, page, block);

ALTER TABLE attachment_shows ENABLE ROW LEVEL SECURITY;
ALTER TABLE attachment_shows FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON attachment_shows
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

-- A new version of a block. Where it is the block's last, the attachments it shows are shown again and the others of the
-- block are gone by its time at the latest. Where a later one is there already (written in the same statement, or by a
-- writer at the same moment that came first), the rows of the block are found anew from its versions, and only what
-- differs is written.
--
-- One writer of a block at a time, by the lock on its row in blocks, which the writers take anyway when they change the
-- block: the version numbers are given before the trigger runs, so without it two writers at once would each miss the
-- other's version and row. A row lock, not an advisory lock per block or page: an import of many pages in one
-- transaction would fill the lock table.
CREATE FUNCTION block_version_shows() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    shown text[] := attachments_shown(NEW.body, NEW.page);
    atts  text[];
    gones timestamptz[];
BEGIN
    PERFORM 1 FROM blocks b WHERE b.tenant = NEW.tenant AND b.page = NEW.page AND b.id = NEW.block FOR NO KEY UPDATE;
    IF EXISTS (SELECT 1 FROM block_versions w
            WHERE w.tenant = NEW.tenant AND w.page = NEW.page AND w.block = NEW.block AND w.version > NEW.version) THEN
        SELECT coalesce(array_agg(x.attachment), '{}'), coalesce(array_agg((SELECT min(w.at) FROM block_versions w
                WHERE w.tenant = NEW.tenant AND w.page = NEW.page AND w.block = NEW.block AND w.version > x.version)), '{}')
            INTO atts, gones
            FROM (SELECT s.attachment, max(v.version) AS version
                FROM block_versions v CROSS JOIN LATERAL unnest(attachments_shown(v.body, v.page)) s (attachment)
                WHERE v.tenant = NEW.tenant AND v.page = NEW.page AND v.block = NEW.block
                GROUP BY s.attachment) x;
        DELETE FROM attachment_shows s
            WHERE s.tenant = NEW.tenant AND s.page = NEW.page AND s.block = NEW.block AND s.attachment <> ALL (atts);
        INSERT INTO attachment_shows (tenant, page, attachment, block, gone)
            SELECT NEW.tenant, NEW.page, u.attachment, NEW.block, u.gone FROM unnest(atts, gones) u (attachment, gone)
            ON CONFLICT (tenant, page, attachment, block) DO UPDATE SET gone = EXCLUDED.gone
                WHERE attachment_shows.gone IS DISTINCT FROM EXCLUDED.gone;
        RETURN NULL;
    END IF;
    UPDATE attachment_shows s SET gone = least(s.gone, NEW.at)
        WHERE s.tenant = NEW.tenant AND s.page = NEW.page AND s.block = NEW.block AND s.attachment <> ALL (shown)
            AND (s.gone IS NULL OR s.gone > NEW.at);
    INSERT INTO attachment_shows (tenant, page, attachment, block, gone)
        SELECT NEW.tenant, NEW.page, x, NEW.block, NULL FROM unnest(shown) x
        ON CONFLICT (tenant, page, attachment, block) DO UPDATE SET gone = NULL WHERE attachment_shows.gone IS NOT NULL;
    RETURN NULL;
END
$$;

CREATE TRIGGER block_versions_shows AFTER INSERT ON block_versions
    FOR EACH ROW EXECUTE FUNCTION block_version_shows();

-- The rows of a tenant anew from its versions, all at once: what the trigger keeps (the backfill here).
CREATE FUNCTION attachment_shows_rebuild(tn text) RETURNS void LANGUAGE sql AS $$
    DELETE FROM attachment_shows WHERE tenant = tn;
    INSERT INTO attachment_shows (tenant, page, attachment, block, gone)
        SELECT x.tenant, x.page, x.attachment, x.block, (SELECT min(w.at) FROM block_versions w
            WHERE w.tenant = x.tenant AND w.page = x.page AND w.block = x.block AND w.version > x.version)
        FROM (SELECT v.tenant, v.page, s.attachment, v.block, max(v.version) AS version
            FROM block_versions v CROSS JOIN LATERAL unnest(attachments_shown(v.body, v.page)) s (attachment)
            WHERE v.tenant = tn AND strpos(v.body, '/attachments/a') > 0
            GROUP BY v.tenant, v.page, s.attachment, v.block) x;
$$;

-- Row-level security holds for the owner too, so each tenant goes on its own.
DO $$
DECLARE t record;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM set_config('underdoc.tenant', t.id, true);
        PERFORM attachment_shows_rebuild(t.id);
    END LOOP;
    PERFORM set_config('underdoc.tenant', '', true);
END
$$;

-- The same rule as in migration 136, from the rows instead of the versions.
CREATE OR REPLACE FUNCTION attachment_seen(pg text, att text, at timestamptz, horizon timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT horizon IS NULL OR at >= horizon
        OR NOT EXISTS (SELECT 1 FROM attachment_shows s WHERE s.page = pg AND s.attachment = att)
        OR EXISTS (SELECT 1 FROM attachment_shows s WHERE s.page = pg AND s.attachment = att AND (s.gone IS NULL OR s.gone >= horizon))
$$;

-- UD067 asks the attachments the new text shows, found the same way.
CREATE OR REPLACE FUNCTION block_version_attachments() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    horizon timestamptz;
    shown text[];
BEGIN
    IF NEW.body IS NULL OR NEW.at < now() OR strpos(NEW.body, '/api/pages/' || NEW.page || '/attachments/') = 0 THEN
        RETURN NEW;
    END IF;
    horizon := version_horizon(NEW.page, NEW.author);
    shown := attachments_shown(NEW.body, NEW.page);
    IF horizon IS NOT NULL AND EXISTS (SELECT 1 FROM attachments a
            WHERE a.page = NEW.page AND a.id = ANY (shown) AND NOT attachment_seen(a.page, a.id, a.at, horizon)) THEN
        RAISE EXCEPTION 'the text shows an attachment of the page from before its writer began to read it' USING ERRCODE = 'UD067';
    END IF;
    RETURN NEW;
END
$$;

DROP FUNCTION shows_attachment(text, text, text);
