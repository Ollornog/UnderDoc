-- SPDX-License-Identifier: MIT
-- Who is held back (review of T-85): an account whose sign-in is unsettled, and whoever took one of its share links.
-- read_since_of tells them now for every object; a change of rights settles them by the same function (settleReads),
-- so that an object they read with no row (the whole history by the rows) is given the moment of the change, not the
-- whole history. One function for both, so the two do not part again.
CREATE FUNCTION read_held(viewer text) RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT EXISTS (SELECT 1 FROM accounts a WHERE a.id = viewer AND a.unsettled IS NOT NULL)
        OR EXISTS (SELECT 1 FROM share_link_users lu JOIN share_links l ON l.id = lu.link
            JOIN accounts m ON m.id = l.created_by WHERE lu.account = viewer AND m.unsettled IS NOT NULL)
$$;

CREATE OR REPLACE FUNCTION read_since_of(obj text, viewer text, OUT found boolean, OUT since timestamptz) LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN u.held THEN true ELSE r.found END, CASE WHEN u.held THEN now() ELSE r.since END
    FROM (SELECT read_held(viewer) AS held) u
    LEFT JOIN LATERAL (
        WITH RECURSIVE up AS (
            SELECT id, parent, inherit, 0 AS depth FROM objects WHERE id = obj
            UNION ALL SELECT o.id, o.parent, o.inherit, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent
            WHERE up.inherit AND up.depth < 200
        ) SELECT true AS found, r.since FROM up JOIN read_since r ON r.object = up.id AND r.account = viewer ORDER BY up.depth LIMIT 1
    ) r ON true
$$;
