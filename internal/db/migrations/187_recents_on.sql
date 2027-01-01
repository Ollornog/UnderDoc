-- SPDX-License-Identifier: MIT
-- The instance decides whether a list of what was viewed is kept (T-225): off, optin or on. With optin, the default, an
-- account keeps one only after its person switched it on; that is this column. recents_off stays and wins.
ALTER TABLE accounts ADD COLUMN recents_on boolean NOT NULL DEFAULT false;
