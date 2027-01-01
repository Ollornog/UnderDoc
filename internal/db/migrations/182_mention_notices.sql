-- SPDX-License-Identifier: MIT
-- @name in a comment or a page tells the person it names (T-217, M-16). The notice is all that is kept of a mention:
-- only who may read the page at that moment gets one, and it grants nothing.

ALTER TABLE notices DROP CONSTRAINT notices_kind_check;
ALTER TABLE notices ADD CONSTRAINT notices_kind_check CHECK (kind IN ('master', 'copy', 'reply', 'mention'));

CREATE INDEX notices_of_mention ON notices (tenant, page, account) WHERE kind = 'mention';
