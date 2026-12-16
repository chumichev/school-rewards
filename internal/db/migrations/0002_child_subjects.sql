-- Each child studies their own list of subjects per school year (spec open question 11).
-- Catalogs stay shared; an empty list means "all active subjects".
CREATE TABLE child_subjects (
    child_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    year_id     INTEGER NOT NULL REFERENCES academic_years(id) ON DELETE CASCADE,
    subject_id  INTEGER NOT NULL REFERENCES subjects(id) ON DELETE CASCADE,
    PRIMARY KEY (child_id, year_id, subject_id)
);
