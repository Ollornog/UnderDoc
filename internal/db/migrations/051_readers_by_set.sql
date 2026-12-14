-- SPDX-License-Identifier: MIT
-- The readers of an object, decided for every account at once (B-14).
--
-- object_readers (migration 041) asked object_decide once per account: about 0.4 s for one object at 2000 accounts, so a
-- search of an agent with 20 hits took about 8 s to note its reads. This one walks up from the object once and decides
-- for all accounts in one query, by the rules of object_decide (migration 040) for reading with links:
--
-- * a locked account reads nothing;
-- * a private level anywhere above keeps everyone out but its owner, who reads it whatever an entry says;
-- * the levels that decide are the object and those above it up to the first that does not inherit, that one included;
--   the nearest of them that decides for an account decides, and on a level: the owner of the object itself, then an
--   entry (deny before allow; a group's deny counts every group of the account, archived ones included, its allow only
--   groups that are not archived, through no archived group, and a group taken over from the sign-in not for a service
--   account; the tenant's allow holds for no service account), then the owner of that level, then a link the account
--   took whose maker may still share and read the object;
-- * a service account is an agent: an entry of agents on reading anywhere above, or its own limits without reading,
--   keep it out.
--
-- object_decide stays the one check for a single account; a test holds both to the same answer for every account and
-- object of randomly built trees (TestReadersAreDecidedAsForEachAccount).
CREATE OR REPLACE FUNCTION object_readers(obj text) RETURNS text[] LANGUAGE sql STABLE AS $$
    WITH RECURSIVE up AS (
        SELECT o.id, o.parent, o.owner, o.private, o.inherit, 0 AS depth FROM objects o WHERE o.id = obj
        UNION ALL SELECT o.id, o.parent, o.owner, o.private, o.inherit, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent
    ), levels AS MATERIALIZED (
        SELECT * FROM up WHERE depth <= coalesce((SELECT min(depth) FROM up WHERE NOT inherit), 2147483647)
    ), acc AS MATERIALIZED (
        SELECT a.id, a.service, a.groups FROM accounts a WHERE a.locked IS NULL
    ), entries AS MATERIALIZED (
        SELECT g.kind, g.who, g.value, g.subgroups, l.depth FROM grants g JOIN levels l ON l.id = g.object
        WHERE g.action = 'read' AND g.kind <> 'agents'
    ), below AS (
        -- Each group an entry names (top), with every group inside it at any depth; ok: neither it nor any group on the
        -- way down to it, itself included, is archived, so an allow of top holds for its members.
        SELECT DISTINCT g.id AS top, g.id AS grp, g.archived IS NULL AS ok
        FROM groups g WHERE g.id IN (SELECT who FROM entries WHERE kind = 'group')
        UNION SELECT b.top, gg.member, b.ok AND m.archived IS NULL
        FROM below b JOIN group_groups gg ON gg.grp = b.grp JOIN groups m ON m.id = gg.member
    ), members AS (
        -- Who is directly in a group of below: local groups by their members, groups taken over by the sign-in, and
        -- whether an allow of the group may hold for them (not for a service account through a group taken over).
        SELECT m.account, g.id AS grp, true AS allows FROM group_members m JOIN groups g ON g.id = m.grp
        WHERE g.source = 'local' AND g.id IN (SELECT grp FROM below)
        UNION ALL SELECT a.id, g.id, NOT a.service FROM groups g JOIN acc a ON g.name = ANY (a.groups)
        WHERE g.source = 'synced' AND g.id IN (SELECT grp FROM below)
    ), links AS MATERIALIZED (
        -- The links on the levels that lend reading, each decided once for its maker (review by the team server, N14):
        -- joined with whoever took them first, the planner may decide the maker once per account that took one.
        SELECT k.id, l.depth FROM levels l JOIN share_links k ON k.object = l.id
        WHERE k.mode IN ('comment', 'edit') AND (k.expires IS NULL OR k.expires > now())
          AND (object_decide(obj, k.created_by, 'share', false, false)).allowed
          AND (object_decide(obj, k.created_by, 'read', false, false)).allowed
    ), decisions AS (
        SELECT l.owner AS account, 0 AS depth, 0 AS rank, true AS allow FROM levels l WHERE l.depth = 0
        UNION ALL SELECT e.who, e.depth, CASE WHEN e.value = 'deny' THEN 1 ELSE 2 END, e.value = 'allow'
        FROM entries e WHERE e.kind = 'person'
        UNION ALL SELECT a.id, e.depth, CASE WHEN e.value = 'deny' THEN 1 ELSE 2 END, e.value = 'allow'
        FROM entries e JOIN acc a ON e.value = 'deny' OR NOT a.service WHERE e.kind = 'tenant'
        UNION ALL SELECT m.account, e.depth, CASE WHEN e.value = 'deny' THEN 1 ELSE 2 END, e.value = 'allow'
        FROM entries e JOIN below b ON b.top = e.who AND (e.subgroups OR b.grp = b.top) AND (e.value = 'deny' OR b.ok)
            JOIN members m ON m.grp = b.grp
        WHERE e.kind = 'group' AND (e.value = 'deny' OR m.allows)
        UNION ALL SELECT l.owner, l.depth, 3, true FROM levels l WHERE l.depth > 0
        UNION ALL SELECT u.account, k.depth, 4, true FROM links k JOIN share_link_users u ON u.link = k.id
    ), nearest AS (
        SELECT DISTINCT ON (account) account, allow FROM decisions ORDER BY account, depth, rank
    ), private AS (
        SELECT count(*) AS levels, array_agg(DISTINCT owner) AS owners FROM up WHERE private
    ), agents_kept_out AS (
        SELECT EXISTS (SELECT 1 FROM grants g JOIN up ON up.id = g.object WHERE g.kind = 'agents' AND g.action = 'read') AS out
    )
    SELECT coalesce(array_agg(a.id ORDER BY a.id), '{}') FROM acc a CROSS JOIN private p CROSS JOIN agents_kept_out k
        LEFT JOIN nearest n ON n.account = a.id
    WHERE CASE WHEN p.levels > 0 THEN cardinality(p.owners) = 1 AND a.id = p.owners[1] ELSE coalesce(n.allow, false) END
      AND (NOT a.service OR (NOT k.out AND NOT EXISTS (
            SELECT 1 FROM agent_limits x WHERE x.account = a.id AND NOT 'read' = ANY (x.actions))))
$$
-- A query of a few milliseconds whose estimate passes the threshold of the JIT compiler spent 0.8 s compiling at 10000
-- accounts, on every call (B-14).
SET jit = off;
