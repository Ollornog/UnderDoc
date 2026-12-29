-- SPDX-License-Identifier: MIT
-- A restore of UnderDoc's own backup brings the versions agents wrote (T-109): they stay marked, as ADR-33 wants every
-- change of an agent visible. Whoever writes a version may now mark it, never unmark it: the mark is the one the writer
-- gives or the one the request gives (request_agent, migration 030), so an agent still writes nothing unmarked.
CREATE OR REPLACE FUNCTION block_version_agent() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        NEW.agent := OLD.agent;
    ELSE
        NEW.agent := NEW.agent OR request_agent();
    END IF;
    RETURN NEW;
END
$$;
