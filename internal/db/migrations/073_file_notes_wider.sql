-- SPDX-License-Identifier: MIT
-- The mark of an agent's change to the notes or the summary of a file after it read content fewer people may see (T-88,
-- like the mark of blocks, T-38, and of uploads, T-40): one per field, set by an agent's change, kept through later
-- changes of agents and ended by a person who changes the field or checks the notes.
ALTER TABLE file_notes ADD COLUMN notes_wider boolean NOT NULL DEFAULT false;
ALTER TABLE file_notes ADD COLUMN summary_wider boolean NOT NULL DEFAULT false;
