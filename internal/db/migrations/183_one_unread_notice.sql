-- SPDX-License-Identifier: MIT

-- One unread notice of replies and one of mentions per person and page (T-217): a further one counts into it and moves
-- its time, so that a flood of comments stays one line of the inbox. times is how many it stands for.
ALTER TABLE notices ADD COLUMN times integer NOT NULL DEFAULT 1 CHECK (times > 0);

-- What is unread already is drawn together, tenant by tenant (the policy of the table).
DO $$
DECLARE t record;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM set_config('underdoc.tenant', t.id, true);
        UPDATE notices n SET times = d.times
        FROM (SELECT max(id) AS id, count(*) AS times FROM notices
              WHERE tenant = t.id AND read_at IS NULL AND kind IN ('reply', 'mention')
              GROUP BY account, kind, page) d
        WHERE n.tenant = t.id AND n.id = d.id;
        DELETE FROM notices n USING notices newer
        WHERE n.tenant = t.id AND newer.tenant = n.tenant AND newer.account = n.account AND newer.kind = n.kind
          AND newer.page = n.page AND newer.id > n.id AND n.read_at IS NULL AND newer.read_at IS NULL
          AND n.kind IN ('reply', 'mention');
    END LOOP;
    PERFORM set_config('underdoc.tenant', '', true);
END
$$;

CREATE UNIQUE INDEX notices_one_unread ON notices (tenant, account, kind, page)
    WHERE read_at IS NULL AND kind IN ('reply', 'mention');
