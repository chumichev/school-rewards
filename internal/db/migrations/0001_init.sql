-- Initial schema. Money amounts are integers in the family currency.
-- Dates are 'YYYY-MM-DD' strings in the server time zone; instants are RFC3339 UTC strings.

CREATE TABLE users (
    id              INTEGER PRIMARY KEY,
    role            TEXT    NOT NULL CHECK (role IN ('admin','parent','observer','child')),
    name            TEXT    NOT NULL,
    email           TEXT    UNIQUE COLLATE NOCASE,
    login           TEXT    UNIQUE COLLATE NOCASE,
    password_hash   TEXT,
    pin_hash        TEXT,
    avatar_file_id  INTEGER REFERENCES files(id) ON DELETE SET NULL,
    disabled        INTEGER NOT NULL DEFAULT 0,
    -- notification preferences
    notify_push     INTEGER NOT NULL DEFAULT 1,
    notify_email    INTEGER NOT NULL DEFAULT 0,
    notify_digest   INTEGER NOT NULL DEFAULT 1,
    -- login throttling
    failed_logins   INTEGER NOT NULL DEFAULT 0,
    locked_until    TEXT,
    created_at      TEXT    NOT NULL,
    updated_at      TEXT    NOT NULL
);

-- Which children an observer may see.
CREATE TABLE observer_children (
    observer_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    child_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (observer_id, child_id)
);

CREATE TABLE sessions (
    token_hash  TEXT    PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    csrf_token  TEXT    NOT NULL,
    created_at  TEXT    NOT NULL,
    expires_at  TEXT    NOT NULL,
    user_agent  TEXT
);
CREATE INDEX sessions_user ON sessions(user_id);

CREATE TABLE invites (
    id          INTEGER PRIMARY KEY,
    token_hash  TEXT    NOT NULL UNIQUE,
    name        TEXT    NOT NULL,
    email       TEXT    NOT NULL COLLATE NOCASE,
    role        TEXT    NOT NULL CHECK (role IN ('admin','parent','observer','child')),
    child_ids   TEXT    NOT NULL DEFAULT '[]', -- JSON array, observers only
    created_by  INTEGER NOT NULL REFERENCES users(id),
    created_at  TEXT    NOT NULL,
    expires_at  TEXT    NOT NULL,
    used_at     TEXT,
    revoked_at  TEXT,
    sent_at     TEXT
);

CREATE TABLE password_resets (
    token_hash  TEXT    PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at  TEXT    NOT NULL,
    expires_at  TEXT    NOT NULL,
    used_at     TEXT
);

-- Key/value settings; values are JSON.
CREATE TABLE settings (
    key         TEXT PRIMARY KEY,
    value       TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);

-- Base scale: amount per grade value and the penalty multiplier, versioned by effective date.
CREATE TABLE scale_versions (
    id                  INTEGER PRIMARY KEY,
    effective_from      TEXT    NOT NULL UNIQUE,
    amount_5            INTEGER NOT NULL,
    amount_4            INTEGER NOT NULL,
    amount_3            INTEGER NOT NULL,
    amount_2            INTEGER NOT NULL,
    amount_1            INTEGER NOT NULL,
    penalty_multiplier  REAL    NOT NULL CHECK (penalty_multiplier > 0),
    created_by          INTEGER REFERENCES users(id),
    created_at          TEXT    NOT NULL
);

CREATE TABLE subjects (
    id          INTEGER PRIMARY KEY,
    name        TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    archived    INTEGER NOT NULL DEFAULT 0,
    sort_order  INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT    NOT NULL
);

CREATE TABLE subject_weight_versions (
    id              INTEGER PRIMARY KEY,
    subject_id      INTEGER NOT NULL REFERENCES subjects(id) ON DELETE CASCADE,
    effective_from  TEXT    NOT NULL,
    weight          REAL    NOT NULL CHECK (weight > 0),
    created_by      INTEGER REFERENCES users(id),
    created_at      TEXT    NOT NULL,
    UNIQUE (subject_id, effective_from)
);

CREATE TABLE work_types (
    id          INTEGER PRIMARY KEY,
    name        TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    -- is_final marks period/year results (quarterly, yearly): they earn money but are
    -- shown apart from the running average and forecast.
    is_final    INTEGER NOT NULL DEFAULT 0,
    is_default  INTEGER NOT NULL DEFAULT 0,
    archived    INTEGER NOT NULL DEFAULT 0,
    sort_order  INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT    NOT NULL
);

CREATE TABLE work_type_coef_versions (
    id              INTEGER PRIMARY KEY,
    work_type_id    INTEGER NOT NULL REFERENCES work_types(id) ON DELETE CASCADE,
    effective_from  TEXT    NOT NULL,
    coef            REAL    NOT NULL CHECK (coef > 0),
    created_by      INTEGER REFERENCES users(id),
    created_at      TEXT    NOT NULL,
    UNIQUE (work_type_id, effective_from)
);

-- School years (e.g. 2026–2027: 2026-09-01 … 2027-05-31). Every grade belongs to one.
CREATE TABLE academic_years (
    id          INTEGER PRIMARY KEY,
    name        TEXT NOT NULL UNIQUE,
    start_date  TEXT NOT NULL,
    end_date    TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    CHECK (end_date > start_date)
);

-- Quarters / trimesters inside a school year.
CREATE TABLE academic_periods (
    id          INTEGER PRIMARY KEY,
    year_id     INTEGER NOT NULL REFERENCES academic_years(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    start_date  TEXT NOT NULL,
    end_date    TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    CHECK (end_date >= start_date)
);

CREATE TABLE files (
    id          INTEGER PRIMARY KEY,
    owner_id    INTEGER NOT NULL REFERENCES users(id),
    child_id    INTEGER REFERENCES users(id),
    kind        TEXT    NOT NULL CHECK (kind IN ('avatar','photo')),
    grade_id    INTEGER REFERENCES grades(id) ON DELETE SET NULL,
    caption     TEXT,
    mime        TEXT    NOT NULL,
    size        INTEGER NOT NULL,
    width       INTEGER NOT NULL,
    height      INTEGER NOT NULL,
    path        TEXT    NOT NULL,
    thumb_path  TEXT    NOT NULL,
    created_at  TEXT    NOT NULL,
    deleted_at  TEXT
);
CREATE INDEX files_child ON files(child_id, created_at);

-- Every child has fully separate grades, accruals, payouts and balance (keyed by child_id).
CREATE TABLE grades (
    id              INTEGER PRIMARY KEY,
    child_id        INTEGER NOT NULL REFERENCES users(id),
    subject_id      INTEGER NOT NULL REFERENCES subjects(id),
    work_type_id    INTEGER NOT NULL REFERENCES work_types(id),
    value           INTEGER NOT NULL CHECK (value BETWEEN 1 AND 5),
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
CREATE INDEX grades_child_date ON grades(child_id, grade_date);
CREATE INDEX grades_child_year ON grades(child_id, academic_year_id);
CREATE INDEX grades_child_subject ON grades(child_id, subject_id, grade_date);

-- Reserved for manual bonuses/fines (not in v1, see spec open question 2).
-- Kept as a ledger kind so the balance query does not need to change later.

CREATE TABLE payouts (
    id          INTEGER PRIMARY KEY,
    child_id    INTEGER NOT NULL REFERENCES users(id),
    amount      INTEGER NOT NULL CHECK (amount > 0),
    payout_date TEXT    NOT NULL,
    -- balance restarts every school year, so each payout settles one year's accruals;
    -- defaults to the year of payout_date or the last year that ended before it (summer)
    academic_year_id INTEGER NOT NULL REFERENCES academic_years(id),
    comment     TEXT,
    entered_on  TEXT    NOT NULL,
    created_by  INTEGER NOT NULL REFERENCES users(id),
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    deleted_at  TEXT
);
CREATE INDEX payouts_child_date ON payouts(child_id, payout_date);
CREATE INDEX payouts_child_year ON payouts(child_id, academic_year_id);

-- Append-only audit log.
CREATE TABLE audit_log (
    id          INTEGER PRIMARY KEY,
    at          TEXT    NOT NULL,
    actor_id    INTEGER REFERENCES users(id),
    entity      TEXT    NOT NULL,
    entity_id   INTEGER,
    action      TEXT    NOT NULL CHECK (action IN ('create','update','delete')),
    child_id    INTEGER,
    before      TEXT,
    after       TEXT
);
CREATE INDEX audit_child ON audit_log(child_id, at);
CREATE INDEX audit_entity ON audit_log(entity, entity_id);
CREATE TRIGGER audit_log_no_update BEFORE UPDATE ON audit_log
BEGIN SELECT RAISE(ABORT, 'audit_log is append-only'); END;
CREATE TRIGGER audit_log_no_delete BEFORE DELETE ON audit_log
BEGIN SELECT RAISE(ABORT, 'audit_log is append-only'); END;

CREATE TABLE push_subscriptions (
    id          INTEGER PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint    TEXT    NOT NULL UNIQUE,
    p256dh      TEXT    NOT NULL,
    auth        TEXT    NOT NULL,
    user_agent  TEXT,
    created_at  TEXT    NOT NULL
);

CREATE TABLE backups (
    id          INTEGER PRIMARY KEY,
    started_at  TEXT    NOT NULL,
    finished_at TEXT,
    status      TEXT    NOT NULL CHECK (status IN ('running','ok','partial','failed')),
    trigger     TEXT    NOT NULL CHECK (trigger IN ('schedule','manual')),
    filename    TEXT,
    size        INTEGER,
    results     TEXT, -- JSON: per-target outcome
    error       TEXT
);
