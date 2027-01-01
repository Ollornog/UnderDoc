-- SPDX-License-Identifier: MIT
-- The owner of a page that embeds something deleted everywhere or moved is told (T-223, M-16): the kinds removed and
-- moved. As replies and mentions (T-217), at most one unread notice of each stands per person and page.

ALTER TABLE notices DROP CONSTRAINT notices_kind_check;
ALTER TABLE notices ADD CONSTRAINT notices_kind_check CHECK (kind IN ('master', 'copy', 'reply', 'mention', 'removed', 'moved'));

DROP INDEX notices_one_unread;
CREATE UNIQUE INDEX notices_one_unread ON notices (tenant, account, kind, page)
    WHERE read_at IS NULL AND kind IN ('reply', 'mention', 'removed', 'moved');
