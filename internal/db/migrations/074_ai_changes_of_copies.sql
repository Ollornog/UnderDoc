-- SPDX-License-Identifier: MIT
-- A copy of a page keeps the hints of changes by agents (T-110). The blocks of a copy start their history with whoever
-- copied, so the hint names the account the agent worked for itself: author, empty where the version of head says it. Its
-- at is then the time of the change in the original.
ALTER TABLE ai_changes ADD COLUMN author text NOT NULL DEFAULT '';
