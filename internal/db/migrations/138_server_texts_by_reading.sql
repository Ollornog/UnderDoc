-- SPDX-License-Identifier: MIT
-- What the server reads of content belongs to the bytes and to the type it read them as (N13 of review round 10). Until
-- now a text of the server was kept by the bytes alone (file_texts, migrations 017 and 134), and the job of a blob went
-- once done: the same bytes uploaded again under another name were read anew as the type of that name (files.Detect
-- goes by the name where the bytes do not tell), and the text replaced the one of every file with those bytes. A ZIP
-- that is a DOCX and an ODT at once shows Word one text and the server, read as an ODT, another: whoever only read a
-- file in a reviewed place set what its search, MCP and the AI read through a copy under another name. An image ran
-- through the OCR of a model at every upload of it again.
--
-- A text of the server is now kept by its bytes, its way and the type it was read as (content_type), and a file reads
-- the texts of the type of its version, an attachment those of its own type (file_texts_of). A way already read for the bytes as a type is not queued again (QueueText), and what OCR or
-- a model found nothing in is kept as an empty text, so it is not read again either. The job of a way goes by the type
-- too, so the job of one reading never stands in for another.
--
-- The texts there are: a text whose bytes are held as one type takes that type; one whose bytes are held as several is
-- dropped and read anew, once per type, as whoever uploaded them as that type first. Row-level security holds for the
-- owner too, so each tenant goes on its own.

ALTER TABLE file_texts ADD COLUMN content_type text NOT NULL DEFAULT '' CHECK (length(content_type) <= 255);
ALTER TABLE file_texts DROP CONSTRAINT file_texts_pkey;
ALTER TABLE file_texts ADD PRIMARY KEY (tenant, blob, source, content_type);
ALTER TABLE text_jobs DROP CONSTRAINT text_jobs_pkey;
ALTER TABLE text_jobs ADD PRIMARY KEY (tenant, blob, way, content_type);

DO $$
DECLARE t record;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM set_config('underdoc.tenant', t.id, true);
        UPDATE file_texts x SET content_type = one.content_type
            FROM (SELECT r.blob, min(r.content_type) AS content_type
                FROM (SELECT blob, content_type FROM file_versions WHERE tenant = t.id
                    UNION ALL SELECT blob, content_type FROM attachments WHERE tenant = t.id) r
                GROUP BY r.blob HAVING count(DISTINCT r.content_type) = 1) one
            WHERE x.tenant = t.id AND x.blob = one.blob AND x.content_type = '';
        INSERT INTO text_jobs (tenant, blob, way, account, content_type)
            SELECT DISTINCT ON (r.blob, x.source, r.content_type) t.id, r.blob, x.source, r.author, r.content_type
            FROM file_texts x
            JOIN (SELECT blob, content_type, author, at FROM file_versions WHERE tenant = t.id
                UNION ALL SELECT blob, content_type, author, at FROM attachments WHERE tenant = t.id) r ON r.blob = x.blob
            WHERE x.tenant = t.id AND x.content_type = ''
            ORDER BY r.blob, x.source, r.content_type, r.at
            ON CONFLICT DO NOTHING;
        DELETE FROM file_texts WHERE tenant = t.id AND content_type = '';
    END LOOP;
    PERFORM set_config('underdoc.tenant', '', true);
END
$$;

ALTER TABLE file_texts ALTER COLUMN content_type DROP DEFAULT;

-- The type the content of a file or an attachment is read as: for a file f, the newest of its versions with the bytes b;
-- for an attachment (f NULL or ''), its own type ct. Each attachment reads by its own type: the same bytes attached
-- elsewhere as another type take no text from it.
CREATE FUNCTION file_reading(b text, f text, ct text) RETURNS text LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN nullif(f, '') IS NOT NULL THEN
        (SELECT v.content_type FROM file_versions v WHERE v.file = f AND v.blob = b ORDER BY v.number DESC LIMIT 1)
    ELSE nullif(ct, '') END
$$;

-- The texts of content, the best first, as in migration 134; the server's of the type the content is read as, and none
-- that is empty (what OCR or a model found nothing in). ct is the type of an attachment; a file reads its version's.
CREATE FUNCTION file_texts_of(b text, f text, ct text) RETURNS TABLE (source text, text text, at timestamptz, rank integer)
LANGUAGE sql STABLE AS $$
    SELECT x.source, x.text, x.at, CASE x.source WHEN 'server' THEN 0 WHEN 'ai' THEN 2 ELSE 3 END
    FROM file_texts x WHERE x.blob = b AND x.content_type = file_reading(b, f, ct) AND x.text <> ''
    UNION ALL
    SELECT 'browser', t.text, t.at, 1 FROM file_browser_texts t WHERE t.blob = b AND t.file = nullif(f, '')
    ORDER BY 4
$$;

CREATE FUNCTION file_text_best(b text, f text, ct text) RETURNS text LANGUAGE sql STABLE AS $$
    SELECT x.text FROM file_texts_of(b, f, ct) x WHERE btrim(x.text) <> '' ORDER BY x.rank LIMIT 1
$$;

-- Without a type, as before: right for a file; an attachment, whose type is not known here, has no server text.
CREATE OR REPLACE FUNCTION file_texts_of(b text, f text) RETURNS TABLE (source text, text text, at timestamptz, rank integer)
LANGUAGE sql STABLE AS $$
    SELECT * FROM file_texts_of(b, f, NULL)
$$;

CREATE OR REPLACE FUNCTION file_text_best(b text, f text) RETURNS text LANGUAGE sql STABLE AS $$
    SELECT file_text_best(b, f, NULL)
$$;
