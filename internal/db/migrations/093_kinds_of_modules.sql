-- SPDX-License-Identifier: MIT
-- Kinds of objects that modules add (ADR-38): the database checks only the form of a kind, and the register of the
-- modules in the binary which kinds there are (db.AddKinds). A new kind no longer changes this check, and an object of
-- a module that is switched off or gone stays as it is.

ALTER TABLE objects DROP CONSTRAINT objects_kind_check;
ALTER TABLE objects ADD CONSTRAINT objects_kind_check CHECK (kind ~ '^[a-z][a-z0-9-]{1,30}$');
-- A kind of a module lives among the documents (v1), as pages do; the kinds of the core keep the rule of migration 014.
ALTER TABLE objects DROP CONSTRAINT objects_kind_area_check;
ALTER TABLE objects ADD CONSTRAINT objects_kind_area_check CHECK (
    kind IN ('collection', 'folder', 'line', 'space', 'notes') OR (kind = 'file') = (area = 'files'));
