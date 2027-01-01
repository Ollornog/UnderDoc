-- SPDX-License-Identifier: MIT
-- A reply to a comment tells the people of its thread (T-216, M-16). A notice may now be about a comment: it goes with
-- the comment, and agent says that an agent wrote what it is about, for the account in by. As every notice it carries no
-- title and no text; who may not read the page any more gets neither the notice nor its count.

ALTER TABLE notices DROP CONSTRAINT notices_kind_check;
ALTER TABLE notices ADD CONSTRAINT notices_kind_check CHECK (kind IN ('master', 'copy', 'reply'));
ALTER TABLE notices ADD COLUMN comment bigint;
ALTER TABLE notices ADD COLUMN agent boolean NOT NULL DEFAULT false;
ALTER TABLE notices ADD FOREIGN KEY (tenant, comment) REFERENCES comments (tenant, id) ON DELETE CASCADE;

CREATE INDEX notices_of_comment ON notices (tenant, comment) WHERE comment IS NOT NULL;
