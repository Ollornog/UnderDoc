-- SPDX-License-Identifier: MIT
-- Agents and widened readers (T-40, the open paths of T-38).
--
-- widened: when the readers of an object may have grown last, by a change on it (an entry that allows reading, the
-- inheritance restored, a move to another place, a link that shows it). horizon: the same moment, unless the person who
-- widened it gave the history along: versions of a page or a file older than the latest horizon on it or above it are for
-- its owner and whoever manages it, not for its new readers. A restore by an agent refuses to bring something back
-- where the readers grew since it was deleted.
ALTER TABLE objects ADD COLUMN widened timestamptz;
ALTER TABLE objects ADD COLUMN horizon timestamptz;

CREATE FUNCTION object_horizon(obj text) RETURNS timestamptz LANGUAGE sql STABLE AS $$
    WITH RECURSIVE up AS (
        SELECT id, parent, horizon, 0 AS depth FROM objects WHERE id = obj
        UNION ALL SELECT o.id, o.parent, o.horizon, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent WHERE up.depth < 200
    ) SELECT max(horizon) FROM up
$$;

CREATE FUNCTION object_widened(obj text) RETURNS timestamptz LANGUAGE sql STABLE AS $$
    WITH RECURSIVE up AS (
        SELECT id, parent, widened, 0 AS depth FROM objects WHERE id = obj
        UNION ALL SELECT o.id, o.parent, o.widened, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent WHERE up.depth < 200
    ) SELECT max(widened) FROM up
$$;

-- Download and upload again (path 11): an agent that uploads the content of a file it read within its window, to where
-- more may read it than read that file, marks the version or the attachment it made, as a write after reading narrower
-- content is marked (T-38); nothing is refused, and nothing is compared with files the agent did not read.
ALTER TABLE file_versions ADD COLUMN wider boolean NOT NULL DEFAULT false;
ALTER TABLE attachments ADD COLUMN wider boolean NOT NULL DEFAULT false;
