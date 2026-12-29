-- SPDX-License-Identifier: MIT
-- The text the browser read of a file belongs to that file (M14 of review round 8). Until now every text of a file was
-- kept by its bytes (file_texts, migration 017), so equal content is read once. That holds for what the server reads
-- from the bytes itself (server, ocr, ai): the same bytes give the same text, whoever uploaded them. The text a browser
-- sends is a claim of a person instead, checked against the right to change the one file it was sent for. Kept by the
-- bytes, it stood for every file and attachment with those bytes: whoever only read a file, or an agent kept out of a
-- reviewed place, uploaded the same bytes where they may write and set the text of the other file through their copy.
--
-- file_browser_texts keeps it by the file and the bytes of the version it was read from: it holds for the versions of
-- that file with those bytes (a version brought back is the same content of the same file), for no other file and for
-- no attachment. A copy of the file takes it along (copy.go), as it takes the notes. It goes with its file, and with the
-- last version of the file that holds those bytes.

CREATE TABLE file_browser_texts (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    file   text NOT NULL,
    blob   text NOT NULL,
    text   text NOT NULL CHECK (octet_length(text) <= 1048576),
    author text,
    at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, file, blob),
    FOREIGN KEY (tenant, file) REFERENCES objects (tenant, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant, blob) REFERENCES blobs (tenant, sha256) ON DELETE CASCADE,
    FOREIGN KEY (tenant, author) REFERENCES accounts (tenant, id)
);

ALTER TABLE file_browser_texts ENABLE ROW LEVEL SECURITY;
ALTER TABLE file_browser_texts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON file_browser_texts
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));

-- The texts there are: a browser text moves to the one file whose version with those bytes its author uploaded, where
-- exactly one file of the tenant holds them; any other was set by whoever may change some file with those bytes, maybe
-- through a copy, and is dropped: the texts of the server stay, and the browser of the next uploader reads anew.
-- Row-level security holds for the owner too, so each tenant goes on its own.
DO $$
DECLARE t record;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM set_config('underdoc.tenant', t.id, true);
        INSERT INTO file_browser_texts (tenant, file, blob, text, author, at)
            SELECT x.tenant, min(v.file), x.blob, x.text, x.author, x.at
            FROM file_texts x JOIN file_versions v ON v.tenant = x.tenant AND v.blob = x.blob
            WHERE x.tenant = t.id AND x.source = 'browser'
            GROUP BY x.tenant, x.blob, x.text, x.author, x.at
            HAVING count(DISTINCT v.file) = 1 AND bool_or(v.author = x.author);
        DELETE FROM file_texts WHERE tenant = t.id AND source = 'browser';
    END LOOP;
    PERFORM set_config('underdoc.tenant', '', true);
END
$$;

ALTER TABLE file_texts DROP CONSTRAINT file_texts_source_check;
ALTER TABLE file_texts ADD CONSTRAINT file_texts_source_check CHECK (source IN ('server', 'ocr', 'ai'));

-- A text read in the browser changes what its file is found by, and only that file.
CREATE FUNCTION search_queue_browser_text() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM search_enqueue(coalesce(NEW.tenant, OLD.tenant), ARRAY[coalesce(NEW.file, OLD.file)]);
    RETURN NULL;
END
$$;

CREATE TRIGGER file_browser_texts_to_search AFTER INSERT OR UPDATE OR DELETE ON file_browser_texts
    FOR EACH ROW EXECUTE FUNCTION search_queue_browser_text();

-- The text goes with the last version of its file that holds its bytes (ThinVersions drops old ones).
CREATE FUNCTION browser_text_of_version_gone() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM file_browser_texts t WHERE t.tenant = OLD.tenant AND t.file = OLD.file AND t.blob = OLD.blob
        AND NOT EXISTS (SELECT 1 FROM file_versions v WHERE v.tenant = OLD.tenant AND v.file = OLD.file AND v.blob = OLD.blob);
    RETURN NULL;
END
$$;

CREATE TRIGGER file_versions_browser_text AFTER DELETE ON file_versions
    FOR EACH ROW EXECUTE FUNCTION browser_text_of_version_gone();

-- The texts of content, the best first: what the content says itself (server, browser) before what was recognised in
-- pixels (ai, ocr). b is the blob; f the file whose version it is, or NULL (or '') for an attachment of a page, which has
-- the texts of the server alone. Every reader of the text of a file or an attachment goes through here: FileTexts,
-- AttachmentTexts, the search and the sources of AI answers.
CREATE FUNCTION file_texts_of(b text, f text) RETURNS TABLE (source text, text text, at timestamptz, rank integer)
LANGUAGE sql STABLE AS $$
    SELECT x.source, x.text, x.at, CASE x.source WHEN 'server' THEN 0 WHEN 'ai' THEN 2 ELSE 3 END
    FROM file_texts x WHERE x.blob = b
    UNION ALL
    SELECT 'browser', t.text, t.at, 1 FROM file_browser_texts t WHERE t.blob = b AND t.file = nullif(f, '')
    ORDER BY 4
$$;

-- The best text of content that is not empty, or NULL.
CREATE FUNCTION file_text_best(b text, f text) RETURNS text LANGUAGE sql STABLE AS $$
    SELECT x.text FROM file_texts_of(b, f) x WHERE btrim(x.text) <> '' ORDER BY x.rank LIMIT 1
$$;
