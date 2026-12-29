-- SPDX-License-Identifier: MIT
-- A sign-in beside a change of rights (T-85, G14 from T-67). A sign-in that brings new groups, the first one of an
-- account, or one of a service account turned into a person takes the lock of the rights only where it is free, so it
-- never waits for a change of rights and never fails as busy. Where the lock is taken, the change of rights and the
-- sign-in do not see each other: an entry given at that moment to a group the sign-in names newly made the account a
-- reader that neither of them settled, and it read the whole history. Such a sign-in now marks its account: unsettled is
-- when it happened, and the rest is what the account was before it (its groups of the sign-in, whether it was a service
-- account, whether it was new), kept from the first such sign-in until it is settled. While marked, the account and
-- whoever took one of its share links see the versions of no object from before now (read_since_of below), which only
-- narrows; owners and managers see all of them, as ever. The next sign-in that finds the lock free, or the hourly job,
-- settles it from the state kept here to what holds then, under the lock, and takes the mark away.
ALTER TABLE accounts
    ADD COLUMN unsettled         timestamptz,
    ADD COLUMN unsettled_groups  text[] NOT NULL DEFAULT '{}',
    ADD COLUMN unsettled_service boolean NOT NULL DEFAULT false,
    ADD COLUMN unsettled_fresh   boolean NOT NULL DEFAULT false;

CREATE INDEX accounts_unsettled ON accounts (tenant) WHERE unsettled IS NOT NULL;

-- From when on an account sees the versions of an object, by the rows alone (migration 052), and from now on only while
-- the account, or the maker of a link it took, is unsettled.
CREATE OR REPLACE FUNCTION read_since_of(obj text, viewer text, OUT found boolean, OUT since timestamptz) LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN u.held THEN true ELSE r.found END, CASE WHEN u.held THEN now() ELSE r.since END
    FROM (SELECT EXISTS (SELECT 1 FROM accounts a WHERE a.id = viewer AND a.unsettled IS NOT NULL)
            OR EXISTS (SELECT 1 FROM share_link_users lu JOIN share_links l ON l.id = lu.link
                JOIN accounts m ON m.id = l.created_by WHERE lu.account = viewer AND m.unsettled IS NOT NULL) AS held) u
    LEFT JOIN LATERAL (
        WITH RECURSIVE up AS (
            SELECT id, parent, inherit, 0 AS depth FROM objects WHERE id = obj
            UNION ALL SELECT o.id, o.parent, o.inherit, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent
            WHERE up.inherit AND up.depth < 200
        ) SELECT true AS found, r.since FROM up JOIN read_since r ON r.object = up.id AND r.account = viewer ORDER BY up.depth LIMIT 1
    ) r ON true
$$;
