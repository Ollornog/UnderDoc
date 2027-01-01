-- SPDX-License-Identifier: MIT
-- The roles of many objects in one pass (T-211, docs/rights.md#one-check). object_role decides one object at a time:
-- object_decide once for read and once for each of the seven actions, and each of them works out the groups of the
-- account anew and walks up from the object. For the tree of a large workspace that was seconds. object_roles gives for
-- each of ids exactly what object_role(obj, viewer) gives, in one statement: what the account is (its groups, whether it
-- is locked, a service account, an agent, its limits) once, the way up of every object at once, and over those ways the
-- decision of object_decide (migration 148) for all seven actions, in its order:
--
-- * a private object of someone else on the way refuses everything;
-- * for each action the first level, from the object up while it inherits, that decides: on the object itself its
--   owner, then the entries of the account, its groups and the tenant (deny before allow), above it the entries, then
--   the owner of that level;
-- * an archived space refuses comment, create, write, delete and share; the owner of a private tree holds everything in
--   it;
-- * for an agent the ceilings: never share or manage, below the rules page read only, no action a deny on Agents
--   anywhere on the way forbids, none its person does not let it do;
-- * the mode of the place (T-187): the nearest set on the way, else that of a space naming a root on the way as its
--   files (linked_writing), not in private notes.
--
-- An object where a share link the viewer opened lies on the way while it inherits is decided by object_role itself: a
-- link lends only what its maker holds on the object asked for, which is a decision for another account. It runs with
-- the rights of the caller and the search path of the session, as object_role does, so row-level security holds the
-- same. TestTheRolesInOnePassAreThoseOneByOne holds it to object_role over generated trees.
CREATE FUNCTION object_roles(viewer text, ids text[]) RETURNS TABLE (object text, role integer) LANGUAGE sql STABLE AS $$
    WITH RECURSIVE v AS MATERIALIZED (
        SELECT coalesce(viewer, '') <> '' AND a.id IS NOT NULL AND a.locked IS NULL AS known,
               request_agent() AS asked,
               request_agent() OR coalesce(a.service, false) AS agent,
               coalesce(a.service, false) AS service,
               request_review() AS review,
               account_groups(viewer) AS gs, account_direct_groups(viewer) AS gd,
               account_allow_groups(viewer) AS ga, account_allow_direct_groups(viewer) AS gad,
               (SELECT s.rules_page FROM agent_settings s LIMIT 1) AS rules_page,
               (SELECT x.actions FROM agent_limits x WHERE x.account = viewer LIMIT 1) AS limits
        FROM (SELECT 1) one LEFT JOIN LATERAL (SELECT * FROM accounts WHERE id = viewer LIMIT 1) a ON true
    ), wanted AS (
        SELECT DISTINCT i.obj FROM unnest(ids) AS i(obj) WHERE i.obj IS NOT NULL
    ), up AS (
        -- Every level from the object up; open while every level below it inherits.
        SELECT w.obj, o.id, o.parent, o.owner, o.private, o.inherit, o.archived, o.writing, 0 AS depth, true AS open
        FROM wanted w JOIN objects o ON o.id = w.obj
        UNION ALL
        SELECT up.obj, o.id, o.parent, o.owner, o.private, o.inherit, o.archived, o.writing, up.depth + 1, up.open AND up.inherit
        FROM up JOIN objects o ON o.id = up.parent
    ), entries AS MATERIALIZED (
        SELECT g.object, g.action, bool_or(g.value = 'deny') AS deny
        FROM grants g CROSS JOIN v
        WHERE g.object IN (SELECT up.id FROM up) AND g.kind <> 'agents' AND (
               (g.kind = 'tenant' AND (g.value = 'deny' OR NOT v.service))
            OR (g.kind = 'person' AND g.who = viewer)
            OR (g.kind = 'group' AND g.value = 'deny' AND g.who = ANY (CASE WHEN g.subgroups THEN v.gs ELSE v.gd END))
            OR (g.kind = 'group' AND g.value = 'allow' AND g.who = ANY (CASE WHEN g.subgroups THEN v.ga ELSE v.gad END)))
        GROUP BY g.object, g.action
    ), kept AS MATERIALIZED (
        SELECT DISTINCT g.object, g.action FROM grants g WHERE g.kind = 'agents' AND g.object IN (SELECT up.id FROM up)
    ), linked AS MATERIALIZED (
        SELECT DISTINCT l.object FROM share_links l JOIN share_link_users u ON u.link = l.id
        WHERE u.account = viewer AND l.mode IN ('comment', 'edit') AND (l.expires IS NULL OR l.expires > now())
          AND l.object IN (SELECT up.id FROM up)
    ), way AS MATERIALIZED (
        SELECT up.obj,
               coalesce(bool_or(up.private AND up.owner <> viewer), false) AS shut,
               coalesce(bool_or(up.private AND up.owner = viewer), false) AS own_private,
               bool_or(up.parent IS NULL AND up.archived IS NOT NULL) AS archived,
               coalesce(bool_or(up.id = v.rules_page), false) AS rules,
               bool_or(up.open AND up.id IN (SELECT linked.object FROM linked)) AS link,
               coalesce(bool_or(up.depth = 0 AND up.owner = viewer), false) AS mine,
               (array_agg(up.writing ORDER BY up.depth) FILTER (WHERE up.writing <> ''))[1] AS writing,
               array_agg(up.id ORDER BY up.depth) AS path
        FROM up CROSS JOIN v GROUP BY up.obj
    ), place AS MATERIALIZED (
        SELECT w.*, coalesce(w.writing, (linked_writing(w.path)).mode) AS mode FROM way w
    ), decided AS (
        -- allow: what the first deciding level says, NULL where none does; kept: a deny on Agents on the way.
        SELECT up.obj, a.act,
               (array_agg(CASE WHEN up.depth = 0 AND up.owner = viewer THEN true WHEN e.object IS NOT NULL THEN NOT e.deny ELSE true END
                   ORDER BY up.depth) FILTER (WHERE up.open AND (up.owner = viewer OR e.object IS NOT NULL)))[1] AS allow,
               bool_or(k.object IS NOT NULL) AS kept
        FROM up CROSS JOIN unnest(ARRAY['read', 'comment', 'create', 'write', 'delete', 'share', 'manage']) AS a(act)
            LEFT JOIN entries e ON e.object = up.id AND e.action = a.act
            LEFT JOIN kept k ON k.object = up.id AND k.action = a.act
        GROUP BY up.obj, a.act
    ), held AS (
        SELECT d.obj, array_agg(d.act) FILTER (WHERE
                v.known AND NOT p.shut
            AND NOT (p.archived AND d.act IN ('comment', 'create', 'write', 'delete', 'share'))
            AND (p.own_private OR coalesce(d.allow, false))
            AND NOT (v.agent AND (d.act IN ('share', 'manage') OR (d.act <> 'read' AND p.rules) OR d.kept
                                  OR coalesce(NOT d.act = ANY (v.limits), false)))
            AND NOT (NOT p.own_private AND d.act IN ('comment', 'create', 'write', 'delete') AND (
                    (v.agent AND p.mode = 'people')
                 OR (NOT v.agent AND p.mode = 'agents' AND d.act <> 'comment' AND NOT v.review AND NOT p.rules)))) AS acts
        FROM decided d JOIN place p ON p.obj = d.obj CROSS JOIN v
        GROUP BY d.obj
    )
    SELECT i.obj, CASE
        WHEN p.link THEN object_role(i.obj, viewer, true)
        WHEN h.acts @> ARRAY['read'] AND (p.own_private OR p.mine) AND NOT v.asked AND NOT p.archived THEN 5
        WHEN h.acts @> preset_actions('manage') THEN 4
        WHEN h.acts @> ARRAY['read', 'comment', 'create', 'write'] THEN 3
        WHEN h.acts @> preset_actions('comment') THEN 2
        WHEN h.acts @> preset_actions('read') THEN 1
        ELSE 0 END
    FROM unnest(ids) WITH ORDINALITY AS i(obj, n) CROSS JOIN v
        LEFT JOIN place p ON p.obj = i.obj
        LEFT JOIN held h ON h.obj = i.obj
    ORDER BY i.n
$$
SET jit = off;
