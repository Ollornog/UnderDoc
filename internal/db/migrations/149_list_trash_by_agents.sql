-- SPDX-License-Identifier: MIT
-- Agents move rows and fields of a list to its trash (T-185, docs/lists.md#changes-by-agents). deleted_agent tells that an
-- agent did, taken from the sign-in of the request (request_agent()), never from what a client sends: it is the hint
-- Deleted by AI, not checked, until a person checks it, restores the row or field (Take back) or the trash goes. It is
-- set and cleared with deleted_at (migration 152); this migration names nothing of that one, which may come after it.

ALTER TABLE list_rows ADD COLUMN deleted_agent boolean NOT NULL DEFAULT false;
ALTER TABLE list_fields ADD COLUMN deleted_agent boolean NOT NULL DEFAULT false;
