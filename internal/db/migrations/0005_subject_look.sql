-- Subject mark look (Pavel 2026-12-19): colour and icon picked from the design-system sets.
-- Ids are design-system names; '' = default (neutral tile with the subject's letters).
ALTER TABLE subjects ADD COLUMN color TEXT NOT NULL DEFAULT '';
ALTER TABLE subjects ADD COLUMN icon  TEXT NOT NULL DEFAULT '';
