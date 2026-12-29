-- SPDX-License-Identifier: MIT
-- Proposals of agents count in the storage of their tenant (ADR-23), with the bytes of the text and of the value they
-- propose, so an agent cannot fill the storage with proposals past the limit its hoster sets (T-35, follow-up).

CREATE FUNCTION storage_of_proposals() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        PERFORM storage_add(NEW.tenant, octet_length(coalesce(NEW.body, '')) + octet_length(NEW.payload::text));
    ELSIF TG_OP = 'DELETE' THEN
        PERFORM storage_add(OLD.tenant, -(octet_length(coalesce(OLD.body, '')) + octet_length(OLD.payload::text)));
    ELSE
        PERFORM storage_add(NEW.tenant, octet_length(coalesce(NEW.body, '')) + octet_length(NEW.payload::text)
            - octet_length(coalesce(OLD.body, '')) - octet_length(OLD.payload::text));
    END IF;
    RETURN NULL;
END
$$;

CREATE TRIGGER proposals_storage AFTER INSERT OR UPDATE OR DELETE ON proposals
    FOR EACH ROW EXECUTE FUNCTION storage_of_proposals();

-- What the proposals there are take, added once as their tenant (row-level security holds for the owner too).
DO $$
DECLARE t record;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM set_config('underdoc.tenant', t.id, true);
        PERFORM storage_add(t.id, (SELECT coalesce(sum(octet_length(coalesce(body, '')) + octet_length(payload::text)), 0)::bigint
            FROM proposals WHERE tenant = t.id));
    END LOOP;
    PERFORM set_config('underdoc.tenant', '', true);
END
$$;
