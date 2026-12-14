-- SPDX-License-Identifier: MIT
-- What one account may not do in a whole tree, decided for the tree at once (T-68).
--
-- A deletion or a move checked each object below with object_may: a space of 10,000 objects took about 13 s and grew
-- faster than linear. This one walks down from the top of the tree once and carries what decides from each level to
-- the levels below, by the rules of object_decide (migration 040) with links, for the account of the request (agent or
-- not as object_may asks):
--
-- * an unknown or locked account, or an unknown action, may do nothing;
-- * a private level anywhere above keeps everyone out but its owner, who may do it whatever an entry says;
-- * an archived space allows nothing but reading and managing;
-- * the levels that decide are the object and those above it up to the first that does not inherit, that one included;
--   the nearest of them that decides decides; on the object itself its owner first, then an entry (deny before allow,
--   matched as object_decide matches them), on a level above an entry first, then its owner;
-- * an agent never shares or manages, does nothing but read on the rules page and below it, is kept out by an entry of
--   agents anywhere above and by its own limits.
--
-- A link lends an action only as far as its maker still may share and do it on the object asked for, so the answer of a
-- link depends on each object: where a link the account took could decide, the object is decided by object_may on its
-- own. Links are few, so this stays rare.
--
-- root is decided and what lies below it; with alive, only what is not in the trash below it, as mayTakeAll asks.
-- object_may stays the one check for a single object; a test holds both to the same answer for every account, action and
-- object of randomly built trees (TestTreeIsDecidedAsForEachObject).
CREATE FUNCTION object_tree_denied(root text, viewer text, act text, alive boolean) RETURNS SETOF text LANGUAGE sql STABLE AS $$
    WITH RECURSIVE v AS MATERIALIZED (
        -- The account once: whether it may do anything, its groups, and what holds for it as an agent.
        SELECT coalesce(viewer, '') <> '' AND a.id IS NOT NULL AND a.locked IS NULL
                   AND act IN ('read', 'comment', 'create', 'write', 'delete', 'share', 'manage') AS known,
               coalesce(a.service, false) AS service,
               request_agent() OR coalesce(a.service, false) AS agent,
               account_groups(viewer) AS gs, account_direct_groups(viewer) AS gd,
               account_allow_groups(viewer) AS ga, account_allow_direct_groups(viewer) AS gad,
               (SELECT s.rules_page FROM agent_settings s LIMIT 1) AS rules_page,
               EXISTS (SELECT 1 FROM agent_limits x WHERE x.account = viewer AND NOT act = ANY (x.actions)) AS limited
        FROM (SELECT 1) one LEFT JOIN accounts a ON a.id = viewer
    ), entries AS MATERIALIZED (
        -- Per object, whether the entries on the action that match the account allow (true) or deny (false), as a map:
        -- looked up per level, it costs no join in the walk down.
        SELECT coalesce(jsonb_object_agg(object, allow), '{}') AS map FROM (
            SELECT g.object, NOT bool_or(g.value = 'deny') AS allow FROM grants g CROSS JOIN v
            WHERE g.action = act AND g.kind <> 'agents' AND (
                   (g.kind = 'tenant' AND (g.value = 'deny' OR NOT v.service))
                OR (g.kind = 'person' AND g.who = viewer)
                OR (g.kind = 'group' AND g.value = 'deny' AND g.who = ANY (CASE WHEN g.subgroups THEN v.gs ELSE v.gd END))
                OR (g.kind = 'group' AND g.value = 'allow' AND g.who = ANY (CASE WHEN g.subgroups THEN v.ga ELSE v.gad END)))
            GROUP BY g.object) e
    ), marks AS MATERIALIZED (
        -- The objects with a link the account took that may lend the action, and those with an entry of agents on it.
        SELECT (SELECT coalesce(jsonb_object_agg(l.object, true), '{}') FROM share_links l
                JOIN share_link_users u ON u.link = l.id
                WHERE u.account = viewer AND l.mode IN ('comment', 'edit') AND act = ANY (preset_actions(l.mode))
                  AND (l.expires IS NULL OR l.expires > now())) AS links,
               (SELECT coalesce(jsonb_object_agg(g.object, true), '{}') FROM grants g
                WHERE g.kind = 'agents' AND g.action = act) AS agents
    ), up AS (
        -- The way from root to the top, to start the walk down at the top.
        SELECT o.id, o.parent, 0 AS depth FROM objects o WHERE o.id = root
        UNION ALL SELECT o.id, o.parent, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent
    ), way AS MATERIALIZED (
        SELECT array_agg(id) AS ids, (array_agg(id ORDER BY depth DESC))[1] AS top FROM up
    ), down AS (
        -- Each level carries: whether it lies at or below root (inside); a private level of someone else above, one of
        -- the account's own; an archived space; the rules page; an entry of agents; and what it hands down (pass):
        -- 1 allowed, 0 denied, 2 a link decides, NULL nothing decided. dec is what decides on the object itself.
        SELECT t.id, t.id = root AS inside,
               coalesce(t.private AND t.owner <> viewer, false) AS shut, coalesce(t.private AND t.owner = viewer, false) AS own_private,
               t.parent IS NULL AND t.archived IS NOT NULL AS archived,
               coalesce(t.id = v.rules_page, false) AS rules, m.agents ? t.id AS kept,
               t.dec, t.pass
        FROM v, marks m, entries en, way w, LATERAL (
            SELECT o.id, o.parent, o.owner, o.private, o.archived, x.dec, x.pass FROM objects o, LATERAL (SELECT
                CASE WHEN o.owner = viewer THEN 1 WHEN en.map ? o.id THEN (en.map ->> o.id)::boolean::int
                     WHEN m.links ? o.id THEN 2 END AS dec,
                CASE WHEN en.map ? o.id THEN (en.map ->> o.id)::boolean::int WHEN o.owner = viewer THEN 1
                     WHEN m.links ? o.id THEN 2 END AS pass) x
            WHERE o.id = w.top) t
        UNION ALL
        SELECT c.id, d.inside OR c.id = root,
               d.shut OR coalesce(c.private AND c.owner <> viewer, false), d.own_private OR coalesce(c.private AND c.owner = viewer, false),
               d.archived, d.rules OR coalesce(c.id = v.rules_page, false), d.kept OR m.agents ? c.id,
               coalesce(x.self, CASE WHEN c.inherit THEN d.pass END),
               coalesce(x.level, CASE WHEN c.inherit THEN d.pass END)
        FROM down d JOIN objects c ON c.parent = d.id CROSS JOIN v CROSS JOIN marks m CROSS JOIN entries en CROSS JOIN way w,
            LATERAL (SELECT
                CASE WHEN c.owner = viewer THEN 1 WHEN en.map ? c.id THEN (en.map ->> c.id)::boolean::int
                     WHEN m.links ? c.id THEN 2 END AS self,
                CASE WHEN en.map ? c.id THEN (en.map ->> c.id)::boolean::int WHEN c.owner = viewer THEN 1
                     WHEN m.links ? c.id THEN 2 END AS level) x
        WHERE CASE WHEN d.inside THEN NOT alive OR c.deleted_at IS NULL ELSE c.id = ANY (w.ids) END
    )
    SELECT d.id FROM down d CROSS JOIN v
    WHERE d.inside AND CASE
        WHEN NOT v.known OR d.shut THEN true
        WHEN d.archived AND act IN ('comment', 'create', 'write', 'delete', 'share') THEN true
        WHEN NOT d.own_private AND d.dec = 2 THEN NOT object_may(d.id, viewer, act)
        WHEN NOT d.own_private AND d.dec IS DISTINCT FROM 1 THEN true
        ELSE v.agent AND (act IN ('share', 'manage') OR (act <> 'read' AND d.rules) OR d.kept OR v.limited) END
$$
-- As object_readers (migration 051): a query of milliseconds whose estimate passes the threshold of the JIT compiler
-- would spend most of its time compiling.
SET jit = off;
