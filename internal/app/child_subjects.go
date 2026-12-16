package app

import (
	"context"
	"database/sql"
)

// ChildSubjects lists the subjects a child studies in a year. Empty means all active subjects.
func (a *App) ChildSubjects(ctx context.Context, viewer *User, childID, yearID int64) ([]int64, error) {
	if err := a.requireChild(ctx, viewer, childID); err != nil {
		return nil, err
	}
	rows, err := a.DB.QueryContext(ctx, `SELECT cs.subject_id FROM child_subjects cs JOIN subjects s ON s.id=cs.subject_id
		WHERE cs.child_id=? AND cs.year_id=? ORDER BY s.sort_order, s.name`, childID, yearID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// SetChildSubjects replaces a child's subject list for a year.
func (a *App) SetChildSubjects(ctx context.Context, actor *User, childID, yearID int64, ids []int64) error {
	if !actor.IsParent() {
		return ErrForbidden
	}
	if err := a.requireChild(ctx, actor, childID); err != nil {
		return err
	}
	return a.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM academic_years WHERE id=?)`, yearID).Scan(&ok); err != nil || !ok {
			return NotFound("year_not_found", "Учебный год не найден")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM child_subjects WHERE child_id=? AND year_id=?`, childID, yearID); err != nil {
			return err
		}
		for _, s := range ids {
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM subjects WHERE id=?)`, s).Scan(&ok); err != nil || !ok {
				return Invalid("bad_subject", "Предмет не найден")
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO child_subjects(child_id, year_id, subject_id) VALUES (?,?,?)`, childID, yearID, s); err != nil {
				return err
			}
		}
		return a.audit(ctx, tx, actor, "child_subjects", 0, "update", childID, nil, map[string]any{"year_id": yearID, "subject_ids": ids})
	})
}

// CopyChildSubjects carries a child's subject list from one year to another (ТЗ §3.2).
func (a *App) CopyChildSubjects(ctx context.Context, actor *User, childID, fromYear, toYear int64) ([]int64, error) {
	ids, err := a.ChildSubjects(ctx, actor, childID, fromYear)
	if err != nil {
		return nil, err
	}
	// Archived subjects are not carried into a new year.
	active := []int64{}
	for _, id := range ids {
		var archived bool
		a.DB.QueryRowContext(ctx, `SELECT archived FROM subjects WHERE id=?`, id).Scan(&archived)
		if !archived {
			active = append(active, id)
		}
	}
	return active, a.SetChildSubjects(ctx, actor, childID, toYear, active)
}
