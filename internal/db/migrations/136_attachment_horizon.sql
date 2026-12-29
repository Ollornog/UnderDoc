-- SPDX-License-Identifier: MIT
-- The horizon per account holds for the attachments of a page (T-67; the gap found beside T-139). An attachment that
-- only versions of the page from before an account began to read it showed is history: its owner and whoever manages it
-- see it, the later reader does not, in the list, the search, a download, its text, the MCP access and the AI alike.
-- Until now every reader of the page saw every attachment it ever had.
--
-- What counts as shown is a version of a block that was the block's text when the account began to read the page, or
-- came after: today's text is every reader's, and so is what stood on the page when the reader came. An attachment added
-- since the horizon is the reader's too, shown or not, and so is one no version ever showed, which is in no history. One rule for all of them, attachment_seen, from one horizon,
-- version_horizon, which db.Horizon asks as well.

-- From when on an account sees the versions of an object: NULL for all of them, for its owner, whoever manages it, and
-- where no row of read_since holds (read_since_of).
CREATE FUNCTION version_horizon(obj text, viewer text) RETURNS timestamptz LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN object_may(obj, viewer, 'manage') THEN NULL ELSE (SELECT r.since FROM read_since_of(obj, viewer) r) END
$$;

-- Whether a text shows the attachment att of the page pg: its address, and not only the start of a longer one (a1 is not
-- shown by a10).
CREATE FUNCTION shows_attachment(body text, pg text, att text) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
    SELECT body IS NOT NULL AND strpos(body, '/api/pages/' || pg || '/attachments/' || att) > 0
        AND body ~ ('/api/pages/' || pg || '/attachments/' || att || '([^0-9]|$)')
$$;

-- Whether an account whose horizon on the page pg is horizon sees its attachment att, added at at: always where the
-- horizon is NULL; else where it was added since, where no version of the page ever showed it (it is in no history, as
-- an upload not yet put into the text), or where a version of a block shows it that no later version of that block had
-- replaced before the horizon. 'infinity' asks for today's text alone, which the one index of the search holds.
CREATE FUNCTION attachment_seen(pg text, att text, at timestamptz, horizon timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT horizon IS NULL OR at >= horizon
        OR NOT EXISTS (SELECT 1 FROM block_versions v WHERE v.page = pg AND shows_attachment(v.body, pg, att))
        OR EXISTS (
        SELECT 1 FROM block_versions v WHERE v.page = pg AND shows_attachment(v.body, pg, att)
            AND NOT EXISTS (SELECT 1 FROM block_versions w
                WHERE w.page = pg AND w.block = v.block AND w.version > v.version AND w.at < horizon))
$$;

CREATE INDEX block_versions_of_block ON block_versions (tenant, page, block, version);

-- Writing the address is no way around it: a text that shows an attachment of its own page the writer does not see is
-- refused (UD067), at every place a version is written. What the writer sees counts, today's text and what stood on the
-- page when they came included, so taking back and pasting again what they saw go on. A version written with a time of
-- its own is history a backup brings back, decided where it was written.
CREATE FUNCTION block_version_attachments() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    horizon timestamptz;
BEGIN
    IF NEW.body IS NULL OR NEW.at < now() OR strpos(NEW.body, '/api/pages/' || NEW.page || '/attachments/') = 0 THEN
        RETURN NEW;
    END IF;
    horizon := version_horizon(NEW.page, NEW.author);
    IF horizon IS NOT NULL AND EXISTS (SELECT 1 FROM attachments a
            WHERE a.page = NEW.page AND shows_attachment(NEW.body, a.page, a.id) AND NOT attachment_seen(a.page, a.id, a.at, horizon)) THEN
        RAISE EXCEPTION 'the text shows an attachment of the page from before its writer began to read it' USING ERRCODE = 'UD067';
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER block_versions_attachments BEFORE INSERT ON block_versions
    FOR EACH ROW EXECUTE FUNCTION block_version_attachments();
