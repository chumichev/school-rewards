-- migrate:foreign_keys=off
-- «Зачёт» / «не зачёт» grades (Pavel 2026-12-19): stored in grades.value as 6 / -1
-- (see analytics.Pass / analytics.Fail). They earn money from their own scale amounts
-- and stay out of averages.
ALTER TABLE scale_versions ADD COLUMN amount_pass INTEGER NOT NULL DEFAULT 50;
ALTER TABLE scale_versions ADD COLUMN amount_fail INTEGER NOT NULL DEFAULT -50;

-- SQLite cannot alter a CHECK constraint: rebuild grades (ids kept, so files.grade_id
-- stays valid; foreign keys are off for this migration so the drop cascades nothing).
CREATE TABLE grades_new (
    id              INTEGER PRIMARY KEY,
    child_id        INTEGER NOT NULL REFERENCES users(id),
    subject_id      INTEGER NOT NULL REFERENCES subjects(id),
    work_type_id    INTEGER NOT NULL REFERENCES work_types(id),
    -- 1..5 marks, 6 = зачёт, -1 = не зачёт
    value           INTEGER NOT NULL CHECK (value BETWEEN 1 AND 5 OR value IN (6, -1)),
    school_coef     REAL    NOT NULL CHECK (school_coef > 0),
    grade_date      TEXT    NOT NULL,
    -- school year the grade belongs to, derived from grade_date
    academic_year_id INTEGER NOT NULL REFERENCES academic_years(id),
    comment         TEXT,
    -- frozen accrual and the multipliers it was computed from (JSON)
    amount          INTEGER NOT NULL,
    breakdown       TEXT    NOT NULL,
    entered_on      TEXT    NOT NULL, -- local date of entry; starts the edit window
    created_by      INTEGER NOT NULL REFERENCES users(id),
    created_at      TEXT    NOT NULL,
    updated_at      TEXT    NOT NULL,
    deleted_at      TEXT
);
INSERT INTO grades_new SELECT id, child_id, subject_id, work_type_id, value, school_coef, grade_date,
    academic_year_id, comment, amount, breakdown, entered_on, created_by, created_at, updated_at, deleted_at FROM grades;
DROP TABLE grades;
ALTER TABLE grades_new RENAME TO grades;
CREATE INDEX grades_child_date ON grades(child_id, grade_date);
CREATE INDEX grades_child_year ON grades(child_id, academic_year_id);
CREATE INDEX grades_child_subject ON grades(child_id, subject_id, grade_date);
