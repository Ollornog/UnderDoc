-- SPDX-License-Identifier: MIT
-- Places for AI (T-187, ADR-45, docs/rights.md#who-writes-here). A collection, space, folder or page says who writes it:
-- people only (agents read at most), together (as before) or agents only (people read, comment, check and take back, but
-- create, write and delete nothing themselves). '' inherits; the nearest mode set on the way up decides, whether or not
-- the object breaks the inheritance of rights, and without one it is together. The files a space names (space_files)
-- take the mode of the space where nothing on their own way sets one.
--
-- The mode is decided in the one check, after the rights: object_decide refuses an action the rights allowed, for an
-- agent (agent true) in a place of people only, for a person (agent false) in a place of agents only. It is never a deny
-- of the person, which would shut out their agents too (an agent acts for its person, ADR-36). Read is never touched.
-- object_may_rights is the check of the rights without the mode, for what review needs (checking, taking back,
-- proposals, versions, the inbox) and for the checks that compare rights (the maker of a link).
--
-- The guard of the last resort, as for reviewed places (migration 086): what an agent's connection changes in a place of
-- people only is refused at commit (SQLSTATE UD148). 7272148 is the lock of the mode (db.lockWriting): a switch takes it
-- alone, the guard takes it shared.

ALTER TABLE objects ADD COLUMN writing text NOT NULL DEFAULT '' CHECK (writing IN ('', 'people', 'together', 'agents'));

-- The mode that holds on an object and the object it is set on ('' and '' for none).
CREATE TYPE writing_mode AS (mode text, place text);

-- space_writing is the mode set on an object or above it; it does not follow linked files, so the two functions never
-- call each other in a circle.
CREATE FUNCTION space_writing(obj text) RETURNS writing_mode LANGUAGE sql STABLE AS $$
    WITH RECURSIVE up AS (
        SELECT id, parent, writing, 1 AS depth FROM objects WHERE id = obj
        UNION ALL
        SELECT o.id, o.parent, o.writing, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent
        WHERE up.writing = '' AND up.depth < 1000
    )
    SELECT coalesce((SELECT ROW(writing, id)::writing_mode FROM up WHERE writing <> '' LIMIT 1), ROW('', '')::writing_mode)
$$;

-- linked_writing is the mode of the spaces that name a root as their files, the strictest for agents first.
CREATE FUNCTION linked_writing(ids text[]) RETURNS writing_mode LANGUAGE sql STABLE AS $$
    SELECT coalesce((SELECT w FROM (SELECT space_writing(sf.space) AS w FROM space_files sf WHERE sf.root = ANY (ids)) x
        WHERE (w).mode <> '' ORDER BY array_position(ARRAY['people', 'agents', 'together'], (w).mode), (w).place LIMIT 1),
        ROW('', '')::writing_mode)
$$;

-- object_writing is the mode that holds on an object: the nearest set on its way up, else the one of a space that names
-- a root on that way as its files, else none (together).
CREATE FUNCTION object_writing(obj text) RETURNS writing_mode LANGUAGE sql STABLE AS $$
    WITH RECURSIVE up AS (
        SELECT id, parent, writing, 1 AS depth FROM objects WHERE id = obj
        UNION ALL
        SELECT o.id, o.parent, o.writing, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent
        WHERE up.writing = '' AND up.depth < 1000
    )
    SELECT coalesce((SELECT ROW(writing, id)::writing_mode FROM up WHERE writing <> '' LIMIT 1),
        linked_writing((SELECT array_agg(id) FROM up)))
$$;

-- Whether an object is the rules page of agents or lies below it.
CREATE FUNCTION object_under_rules_page(obj text) RETURNS boolean LANGUAGE sql STABLE AS $$
    WITH RECURSIVE up AS (
        SELECT id, parent, 1 AS depth FROM objects WHERE id = obj
        UNION ALL
        SELECT o.id, o.parent, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent WHERE up.depth < 1000
    )
    SELECT EXISTS (SELECT 1 FROM agent_settings s JOIN up ON up.id = s.rules_page)
$$;

-- Whether the request of a person reviews what agents did (db.reviewing): checking, taking back, accepting and dropping a
-- proposal, and the doors an accepted proposal replays through. Then a place of agents only does not refuse the person:
-- people review in every mode (T-187). The application sets it per connection from the request, as underdoc.agent,
-- never from anything a client sends; an agent's request is never one (request_agent wins).
CREATE FUNCTION request_review() RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT coalesce(current_setting('underdoc.agent', true), '') = 'review'
$$;

-- object_decide of migration 040, with the mode after the rights, and the maker of a link compared by the rights only.
CREATE OR REPLACE FUNCTION object_decide(obj text, viewer text, act text, agent boolean, with_links boolean) RETURNS right_decision
LANGUAGE plpgsql STABLE AS $$
DECLARE
    cur        text := obj;
    level      record;
    e          record;
    inheriting boolean := true;
    is_self    boolean := true;
    in_private boolean := false;
    decided    boolean := false;
    d          right_decision := ROW(false, 'none', '', '', '', '')::right_decision;
    ceiling    right_decision;
    gs         text[];
    gd         text[];
    ga         text[];
    gad        text[];
    svc        boolean;
    lid        text;
    limited    text[];
    archive    text;
    rules      text;
    rules_page text;
    way        text[] := '{}';
    wmode      text;
    wplace     text;
BEGIN
    IF viewer IS NULL OR viewer = '' OR act IS NULL
            OR act NOT IN ('read', 'comment', 'create', 'write', 'delete', 'share', 'manage')
            OR NOT EXISTS (SELECT 1 FROM accounts WHERE id = viewer) THEN
        RETURN ROW(false, 'unknown', '', '', '', '')::right_decision;
    END IF;
    -- A locked account may do nothing, through no entry, link or ownership, until it is unlocked (T-33).
    IF EXISTS (SELECT 1 FROM accounts WHERE id = viewer AND locked IS NOT NULL) THEN
        RETURN ROW(false, 'locked', '', 'person', viewer, 'deny')::right_decision;
    END IF;
    gs := account_groups(viewer);
    gd := account_direct_groups(viewer);
    ga := account_allow_groups(viewer);
    gad := account_allow_direct_groups(viewer);
    svc := account_service(viewer);
    agent := coalesce(agent, false) OR svc;
    IF agent THEN
        SELECT s.rules_page INTO rules_page FROM agent_settings s;
    END IF;
    WHILE cur IS NOT NULL LOOP
        SELECT id, parent, owner, private, inherit, archived, writing INTO level FROM objects WHERE id = cur;
        IF NOT FOUND THEN
            EXIT;
        END IF;
        way := way || level.id;
        -- The nearest mode set on the way up (T-187), whatever the inheritance of rights does.
        IF wmode IS NULL AND level.writing <> '' THEN
            wmode := level.writing;
            wplace := level.id;
        END IF;
        IF level.private THEN
            IF level.owner <> viewer THEN
                RETURN ROW(false, 'private', level.id, 'person', level.owner, '')::right_decision;
            END IF;
            in_private := true;
        END IF;
        IF level.parent IS NULL AND level.archived IS NOT NULL THEN
            archive := level.id;
        END IF;
        IF rules_page IS NOT NULL AND level.id = rules_page THEN
            rules := level.id;
        END IF;
        IF agent AND ceiling IS NULL THEN
            IF EXISTS (SELECT 1 FROM grants g WHERE g.object = cur AND g.kind = 'agents' AND g.action = act) THEN
                ceiling := ROW(false, 'agents', cur, 'agents', '', 'deny')::right_decision;
            END IF;
        END IF;
        IF inheriting AND NOT decided THEN
            IF is_self AND level.owner = viewer THEN
                d := ROW(true, 'owner', cur, 'person', viewer, 'allow')::right_decision;
                decided := true;
            ELSE
                SELECT g.kind, g.who, g.value INTO e FROM grants g
                WHERE g.object = cur AND g.action = act AND g.kind <> 'agents'
                  AND ((g.kind = 'tenant' AND (g.value = 'deny' OR NOT svc))
                       OR (g.kind = 'person' AND g.who = viewer)
                       OR (g.kind = 'group' AND g.value = 'deny' AND g.who = ANY (CASE WHEN g.subgroups THEN gs ELSE gd END))
                       OR (g.kind = 'group' AND g.value = 'allow' AND g.who = ANY (CASE WHEN g.subgroups THEN ga ELSE gad END)))
                ORDER BY g.value = 'deny' DESC, CASE g.kind WHEN 'person' THEN 0 WHEN 'group' THEN 1 ELSE 2 END, g.who
                LIMIT 1;
                IF FOUND THEN
                    d := ROW(e.value = 'allow', 'entry', cur, e.kind, e.who, e.value)::right_decision;
                    decided := true;
                ELSIF level.owner = viewer THEN
                    d := ROW(true, 'owner above', cur, 'person', viewer, 'allow')::right_decision;
                    decided := true;
                ELSIF with_links THEN
                    -- A link lends the actions of its mode, as far as its maker still may share and still holds the
                    -- action on the object asked for, not only where the link is (T-34, B-6): a deny for the maker
                    -- below the link holds for the link as well. The maker is compared by the rights only: the mode
                    -- holds once, for whoever acts through the link, below (T-187).
                    SELECT l.id INTO lid FROM share_links l JOIN share_link_users u ON u.link = l.id
                    WHERE l.object = cur AND u.account = viewer AND l.mode IN ('comment', 'edit') AND act = ANY (preset_actions(l.mode))
                      AND (l.expires IS NULL OR l.expires > now())
                      AND (object_decide(obj, l.created_by, 'share', false, false)).allowed
                      AND right_allowed(object_decide(obj, l.created_by, act, false, false))
                    ORDER BY l.id LIMIT 1;
                    IF FOUND THEN
                        d := ROW(true, 'link', cur, 'link', lid, 'allow')::right_decision;
                        decided := true;
                    END IF;
                END IF;
            END IF;
            IF NOT level.inherit THEN
                inheriting := false;
            END IF;
        END IF;
        is_self := false;
        cur := level.parent;
    END LOOP;
    -- An archived space is read only for everyone, its owner and administrators included, until it is restored (T-34).
    -- Manage stays, so who may read it can still be set.
    IF archive IS NOT NULL AND act IN ('comment', 'create', 'write', 'delete', 'share') THEN
        RETURN ROW(false, 'archived', archive, '', '', 'deny')::right_decision;
    END IF;
    IF in_private THEN
        d := ROW(true, 'private', obj, 'person', viewer, 'allow')::right_decision;
    END IF;
    IF agent AND d.allowed THEN
        IF act IN ('share', 'manage') THEN
            RETURN ROW(false, 'agents default', '', 'agents', '', 'deny')::right_decision;
        END IF;
        -- The rules page: agents read it, nothing else, and nothing below it (B-5).
        IF act <> 'read' AND rules IS NOT NULL THEN
            RETURN ROW(false, 'rules page', rules, 'agents', '', 'deny')::right_decision;
        END IF;
        IF ceiling IS NOT NULL THEN
            RETURN ceiling;
        END IF;
        SELECT actions INTO limited FROM agent_limits WHERE account = viewer;
        IF FOUND AND NOT act = ANY (limited) THEN
            RETURN ROW(false, 'agents own', '', 'agents', viewer, 'deny')::right_decision;
        END IF;
    END IF;
    -- The mode of the place (T-187), after the rights: what they allowed, the mode may still refuse. Not in private
    -- notes, where only their owner works.
    IF d.allowed AND NOT in_private AND act IN ('comment', 'create', 'write', 'delete') THEN
        IF wmode IS NULL THEN
            SELECT (w).mode, (w).place INTO wmode, wplace FROM (SELECT linked_writing(way) AS w) x;
        END IF;
        IF agent AND wmode = 'people' THEN
            RETURN ROW(false, 'people only', wplace, 'agents', '', 'deny')::right_decision;
        END IF;
        -- People comment in a place of agents; the rules page stays theirs to write.
        IF NOT agent AND wmode = 'agents' AND act <> 'comment' AND NOT request_review() AND NOT object_under_rules_page(obj) THEN
            RETURN ROW(false, 'agents only', wplace, 'person', viewer, 'deny')::right_decision;
        END IF;
    END IF;
    RETURN d;
END
$$;

-- right_allowed is what the rights alone decided: allowed, or refused only by the mode of the place (T-187), which
-- object_decide applies last, after everything that the rights allowed.
CREATE FUNCTION right_allowed(d right_decision) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
    SELECT d.allowed OR d.via IN ('people only', 'agents only')
$$;

-- object_may_rights is object_may without the mode: for the lists of what waits for a person to check or decide (the
-- inbox), which people do in every mode (T-187).
CREATE FUNCTION object_may_rights(obj text, viewer text, act text) RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT right_allowed(object_decide(obj, viewer, act, request_agent(), true))
$$;

-- object_rights is object_actions without the mode: what an account holds by its rights, for what compares rights (a
-- link lends only what its maker holds, T-34).
CREATE FUNCTION object_rights(obj text, viewer text, agent boolean, with_links boolean) RETURNS text[] LANGUAGE sql STABLE AS $$
    SELECT coalesce(array_agg(a ORDER BY n), '{}') FROM unnest(ARRAY['read', 'comment', 'create', 'write', 'delete', 'share', 'manage'])
        WITH ORDINALITY AS x(a, n)
    WHERE right_allowed(object_decide(obj, viewer, a, agent, with_links))
$$;

-- object_tree_denied of migration 056, with the mode carried down the tree as object_decide decides it (T-187); without
-- it (mode false) for what compares rights: whoever manages gives only what they hold (T-34), by their rights.
CREATE FUNCTION object_tree_denied(root text, viewer text, act text, alive boolean, mode boolean) RETURNS SETOF text LANGUAGE sql STABLE AS $$
    WITH RECURSIVE v AS MATERIALIZED (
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
        SELECT coalesce(jsonb_object_agg(object, allow), '{}') AS map FROM (
            SELECT g.object, NOT bool_or(g.value = 'deny') AS allow FROM grants g CROSS JOIN v
            WHERE g.action = act AND g.kind <> 'agents' AND (
                   (g.kind = 'tenant' AND (g.value = 'deny' OR NOT v.service))
                OR (g.kind = 'person' AND g.who = viewer)
                OR (g.kind = 'group' AND g.value = 'deny' AND g.who = ANY (CASE WHEN g.subgroups THEN v.gs ELSE v.gd END))
                OR (g.kind = 'group' AND g.value = 'allow' AND g.who = ANY (CASE WHEN g.subgroups THEN v.ga ELSE v.gad END)))
            GROUP BY g.object) e
    ), marks AS MATERIALIZED (
        SELECT (SELECT coalesce(jsonb_object_agg(l.object, true), '{}') FROM share_links l
                JOIN share_link_users u ON u.link = l.id
                WHERE u.account = viewer AND l.mode IN ('comment', 'edit') AND act = ANY (preset_actions(l.mode))
                  AND (l.expires IS NULL OR l.expires > now())) AS links,
               (SELECT coalesce(jsonb_object_agg(g.object, true), '{}') FROM grants g
                WHERE g.kind = 'agents' AND g.action = act) AS agents
    ), up AS (
        SELECT o.id, o.parent, 0 AS depth FROM objects o WHERE o.id = root
        UNION ALL SELECT o.id, o.parent, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent
    ), way AS MATERIALIZED (
        SELECT array_agg(id) AS ids, (array_agg(id ORDER BY depth DESC))[1] AS top FROM up
    ), down AS (
        -- As in migration 056, and wm: the nearest mode set on the way down to here (T-187); at the top the mode of a
        -- space that names it as its files.
        SELECT t.id, t.id = root AS inside,
               coalesce(t.private AND t.owner <> viewer, false) AS shut, coalesce(t.private AND t.owner = viewer, false) AS own_private,
               t.parent IS NULL AND t.archived IS NOT NULL AS archived,
               coalesce(t.id = v.rules_page, false) AS rules, m.agents ? t.id AS kept,
               t.dec, t.pass,
               CASE WHEN t.writing <> '' THEN t.writing ELSE (linked_writing(ARRAY[t.id])).mode END AS wm
        FROM v, marks m, entries en, way w, LATERAL (
            SELECT o.id, o.parent, o.owner, o.private, o.archived, o.writing, x.dec, x.pass FROM objects o, LATERAL (SELECT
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
               coalesce(x.level, CASE WHEN c.inherit THEN d.pass END),
               CASE WHEN c.writing <> '' THEN c.writing ELSE d.wm END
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
        WHEN NOT d.own_private AND d.dec = 2 THEN NOT CASE WHEN mode THEN object_may(d.id, viewer, act) ELSE object_may_rights(d.id, viewer, act) END
        WHEN NOT d.own_private AND d.dec IS DISTINCT FROM 1 THEN true
        WHEN v.agent AND (act IN ('share', 'manage') OR (act <> 'read' AND d.rules) OR d.kept OR v.limited) THEN true
        WHEN NOT mode OR d.own_private OR act NOT IN ('comment', 'create', 'write', 'delete') THEN false
        WHEN v.agent THEN d.wm IS NOT DISTINCT FROM 'people'
        ELSE d.wm IS NOT DISTINCT FROM 'agents' AND act <> 'comment' AND NOT d.rules AND NOT request_review() END
$$
SET jit = off;

-- object_tree_denied as before: with the mode.
CREATE OR REPLACE FUNCTION object_tree_denied(root text, viewer text, act text, alive boolean) RETURNS SETOF text LANGUAGE sql STABLE AS $$
    SELECT object_tree_denied(root, viewer, act, alive, true)
$$
SET jit = off;

-- The guard of the database for agents in places of people only.
CREATE FUNCTION writing_refuse(what text) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'this place is written by people only: agents read it (%)', what USING ERRCODE = 'UD148';
END
$$;

-- Whether a change of an agent to an object is one in a place of people only.
CREATE FUNCTION writing_people(obj text) RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT obj IS NOT NULL AND (object_writing(obj)).mode = 'people' AND NOT object_private(obj)
$$;

CREATE FUNCTION writing_guard_held() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    holder text := CASE WHEN TG_OP = 'DELETE' THEN to_jsonb(OLD) ELSE to_jsonb(NEW) END ->> TG_ARGV[0];
BEGIN
    PERFORM pg_advisory_xact_lock_shared(7272148);
    IF TG_ARGV[0] = 'secret' THEN
        holder := (SELECT page FROM page_secrets WHERE id = holder);
    END IF;
    IF writing_people(holder) THEN
        PERFORM writing_refuse(TG_TABLE_NAME || ' of ' || holder);
    END IF;
    RETURN NULL;
END
$$;

CREATE FUNCTION writing_guard_objects() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_advisory_xact_lock_shared(7272148);
    IF TG_OP = 'INSERT' THEN
        IF writing_people(NEW.id) THEN
            PERFORM writing_refuse('new ' || NEW.kind);
        END IF;
        RETURN NULL;
    END IF;
    IF NEW.writing IS DISTINCT FROM OLD.writing THEN
        PERFORM writing_refuse('the mode of ' || NEW.id);
    END IF;
    -- Not the position: making something beside a page of people shifts it, which changes nothing of the page.
    IF (OLD.title, OLD.description, OLD.tags, OLD.kind, OLD.page_kind, OLD.parent, OLD.deleted_at, OLD.fields, OLD.width,
            OLD.contents, OLD.template, OLD.reviewed, OLD.inherit)
        IS DISTINCT FROM (NEW.title, NEW.description, NEW.tags, NEW.kind, NEW.page_kind, NEW.parent, NEW.deleted_at, NEW.fields,
            NEW.width, NEW.contents, NEW.template, NEW.reviewed, NEW.inherit)
        AND (writing_people(NEW.id) OR writing_people(OLD.parent)) THEN
        PERFORM writing_refuse(NEW.kind || ' ' || NEW.id);
    END IF;
    -- What lies below it moves along: a place of people only inside what an agent moves is changed as well.
    IF OLD.parent IS DISTINCT FROM NEW.parent AND EXISTS (WITH RECURSIVE down AS (
            SELECT id, writing, 1 AS depth FROM objects WHERE parent = NEW.id
            UNION ALL SELECT c.id, c.writing, down.depth + 1 FROM objects c JOIN down ON c.parent = down.id WHERE down.depth < 1000
        ) SELECT 1 FROM down WHERE writing = 'people') THEN
        PERFORM writing_refuse(NEW.kind || ' ' || NEW.id);
    END IF;
    RETURN NULL;
END
$$;

CREATE FUNCTION writing_guard_space_files() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_advisory_xact_lock_shared(7272148);
    IF (TG_OP <> 'INSERT' AND (writing_people(OLD.space) OR writing_people(OLD.root)))
        OR (TG_OP <> 'DELETE' AND writing_people(NEW.space)) THEN
        PERFORM writing_refuse('files of ' || CASE WHEN TG_OP = 'DELETE' THEN OLD.space ELSE NEW.space END);
    END IF;
    RETURN NULL;
END
$$;

CREATE CONSTRAINT TRIGGER objects_writing AFTER INSERT OR UPDATE ON objects DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION writing_guard_objects();
CREATE CONSTRAINT TRIGGER blocks_writing AFTER INSERT OR DELETE ON blocks DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION writing_guard_held('page');
CREATE CONSTRAINT TRIGGER blocks_writing_update AFTER UPDATE ON blocks DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent() AND (OLD.body, OLD.position, OLD.align, OLD.id) IS DISTINCT FROM (NEW.body, NEW.position, NEW.align, NEW.id))
    EXECUTE FUNCTION writing_guard_held('page');
CREATE CONSTRAINT TRIGGER attachments_writing AFTER INSERT OR UPDATE OR DELETE ON attachments DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION writing_guard_held('page');
CREATE CONSTRAINT TRIGGER comments_writing AFTER INSERT OR UPDATE OR DELETE ON comments DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION writing_guard_held('page');
CREATE CONSTRAINT TRIGGER file_versions_writing AFTER INSERT OR UPDATE OR DELETE ON file_versions DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION writing_guard_held('file');
CREATE CONSTRAINT TRIGGER file_notes_writing AFTER INSERT OR UPDATE OR DELETE ON file_notes DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION writing_guard_held('file');
CREATE CONSTRAINT TRIGGER page_secrets_writing AFTER INSERT OR UPDATE OR DELETE ON page_secrets DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION writing_guard_held('page');
CREATE CONSTRAINT TRIGGER page_secret_versions_writing AFTER INSERT OR UPDATE OR DELETE ON page_secret_versions DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION writing_guard_held('secret');
CREATE CONSTRAINT TRIGGER page_secret_readers_writing AFTER INSERT OR UPDATE OR DELETE ON page_secret_readers DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION writing_guard_held('secret');
CREATE CONSTRAINT TRIGGER list_rows_writing AFTER INSERT OR UPDATE OR DELETE ON list_rows DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION writing_guard_held('list');
CREATE CONSTRAINT TRIGGER list_fields_writing AFTER INSERT OR UPDATE OR DELETE ON list_fields DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION writing_guard_held('list');
CREATE CONSTRAINT TRIGGER proposals_writing AFTER INSERT OR UPDATE ON proposals DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION writing_guard_held('object');
CREATE CONSTRAINT TRIGGER space_files_writing AFTER INSERT OR UPDATE OR DELETE ON space_files DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (request_agent()) EXECUTE FUNCTION writing_guard_space_files();

-- The share draws its ACLs from the one check, so a mode set anywhere (also on a space, whose files take it) tells the
-- working copy to look again, as a change of an entry does (migration 027). So do the files a space names, which take
-- its mode.
CREATE TRIGGER share_notify_writing AFTER UPDATE OF writing ON objects FOR EACH ROW EXECUTE FUNCTION share_notify();
CREATE TRIGGER share_notify AFTER INSERT OR UPDATE OR DELETE ON space_files FOR EACH ROW EXECUTE FUNCTION share_notify();
