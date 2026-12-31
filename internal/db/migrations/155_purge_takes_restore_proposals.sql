-- SPDX-License-Identifier: MIT
-- An object deleted for good takes the proposals of bringing it back along (T-156). A proposal of a restore (T-124)
-- belongs to the place it would come back into and names the object as its item, so nothing removed it when the object
-- went: it stood in the inbox as stale until someone took it back. Every way an object goes for good (purging it,
-- emptying the trash, the trash expiring) deletes rows of objects, so one trigger per statement holds for all of them.

CREATE INDEX proposals_of_restores ON proposals (tenant, block) WHERE op = 'restore';

CREATE FUNCTION objects_gone_restores() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM proposals p USING gone g WHERE p.op = 'restore' AND p.tenant = g.tenant AND p.block = g.id;
    RETURN NULL;
END
$$;

CREATE TRIGGER objects_gone_restores AFTER DELETE ON objects REFERENCING OLD TABLE AS gone
    FOR EACH STATEMENT EXECUTE FUNCTION objects_gone_restores();

-- What stood stale before: proposals of a restore whose object is no longer there.
DO $$
DECLARE t record;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM set_config('underdoc.tenant', t.id, true);
        DELETE FROM proposals p WHERE p.tenant = t.id AND p.op = 'restore'
            AND NOT EXISTS (SELECT 1 FROM objects o WHERE o.tenant = p.tenant AND o.id = p.block);
    END LOOP;
    PERFORM set_config('underdoc.tenant', '', true);
END
$$;
