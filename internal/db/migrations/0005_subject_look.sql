-- Subject mark look (Pavel 2026-12-19): colour and icon picked from the design-system sets
-- (design/subject-icons-spec.md). Existing subjects keep their letters on a neutral tile.
ALTER TABLE subjects ADD COLUMN color TEXT NOT NULL DEFAULT 'slate';
ALTER TABLE subjects ADD COLUMN icon  TEXT NOT NULL DEFAULT 'letters';
