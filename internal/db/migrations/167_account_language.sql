-- SPDX-License-Identifier: MIT
-- The language of the interface belongs to the account (T-179), so it follows it from browser to browser and the pages
-- the server renders (a share link, the administration) speak it too. Empty means: what the browser asks for.

ALTER TABLE accounts ADD COLUMN language text NOT NULL DEFAULT '' CHECK (language IN ('', 'en', 'de'));
