-- SPDX-License-Identifier: MIT
-- Who wrote a version where it came from (T-109): the name of the author of a commit of a wiki imported with its Git
-- history. The account of such a version (author) is always whoever imported it, so nothing of the history gives a right
-- or counts as written by an account here; this is only shown, as "<name> (imported)". Empty for every version written
-- here.
ALTER TABLE block_versions ADD COLUMN origin_author text NOT NULL DEFAULT '' CHECK (length(origin_author) <= 200);
