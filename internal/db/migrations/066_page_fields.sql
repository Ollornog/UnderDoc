-- SPDX-License-Identifier: MIT
-- The fields of a page (T-65, T-66): short facts a page holds besides its text, as a team wiki keeps them in its front
-- matter: category, by, plus, status, and the files of a network plan (netplan, netplan_target). One JSON object per
-- object, its keys fixed by the program (db.Fields); an empty object is none.
ALTER TABLE objects ADD COLUMN fields jsonb NOT NULL DEFAULT '{}'::jsonb
    CONSTRAINT fields_object CHECK (jsonb_typeof(fields) = 'object');
