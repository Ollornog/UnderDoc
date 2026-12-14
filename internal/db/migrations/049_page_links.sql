-- SPDX-License-Identifier: MIT
-- Links between pages (T-30): a block that links to an object (/o/<id> or underdoc:<id>) is kept here, as refs keeps
-- what a block embeds, so a page can say who links to it in an automatic section, computed when it shows and never
-- stored in its text. The target is no foreign key: a link to something deleted or never there stays, as a link does.
CREATE TABLE page_links (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    page   text NOT NULL,
    block  text NOT NULL,
    target text NOT NULL,
    PRIMARY KEY (tenant, page, block, target),
    FOREIGN KEY (tenant, page, block) REFERENCES blocks (tenant, page, id) ON DELETE CASCADE ON UPDATE CASCADE
);
CREATE INDEX page_links_to ON page_links (tenant, target);

-- The links of a block's text: /o/<id> or underdoc:<id> after a bracket, an angle bracket, a space or the start of a
-- line, with or without the scheme and host before /o/. One place for every way a block is written (editor, MCP,
-- import, copy, templates): a trigger, so no way can forget it.
CREATE FUNCTION links_in(body text) RETURNS SETOF text LANGUAGE sql IMMUTABLE AS $$
    SELECT DISTINCT m[1] FROM regexp_matches(body, '(?:\(|<|\s|^)(?:https?://[^/\s)>]+)?(?:/o/|underdoc:)([0-9a-hjkmnp-tv-z]{10})', 'g') AS m
$$;

CREATE FUNCTION page_links_sync() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM page_links WHERE tenant = NEW.tenant AND page = NEW.page AND block = NEW.id;
    INSERT INTO page_links (tenant, page, block, target)
    SELECT NEW.tenant, NEW.page, NEW.id, t FROM links_in(NEW.body) AS t WHERE t <> NEW.page;
    RETURN NULL;
END $$;

CREATE TRIGGER blocks_page_links AFTER INSERT OR UPDATE OF body, id, page ON blocks
    FOR EACH ROW EXECUTE FUNCTION page_links_sync();

-- The links of the blocks there are, for every tenant: the rules of blocks are off while they are read, and those of
-- page_links come after.
ALTER TABLE blocks NO FORCE ROW LEVEL SECURITY;
INSERT INTO page_links (tenant, page, block, target)
SELECT b.tenant, b.page, b.id, t FROM blocks b, links_in(b.body) AS t WHERE t <> b.page;
ALTER TABLE blocks FORCE ROW LEVEL SECURITY;

ALTER TABLE page_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE page_links FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON page_links
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

