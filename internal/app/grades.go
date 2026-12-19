package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/chumichev/school-rewards/internal/analytics"
	"strconv"
	"strings"

	"github.com/chumichev/school-rewards/internal/clock"
	"github.com/chumichev/school-rewards/internal/money"
)

// EditWindowDays: a grade or payout can be changed on the day it was entered and the
// following 13 days (14 calendar days); from the 15th day it is locked for good (ТЗ §5).
const EditWindowDays = 14

// editableUntil is the last local date on which a record entered on enteredOn can change.
func editableUntil(enteredOn string) string { return clock.AddDays(enteredOn, EditWindowDays-1) }

func (a *App) checkWindow(enteredOn string) error {
	if a.Clock.Today() > editableUntil(enteredOn) {
		return Locked("edit_window_closed", "Запись внесена больше 14 дней назад и заблокирована")
	}
	return nil
}

type Grade struct {
	ID            int64           `json:"id"`
	ChildID       int64           `json:"child_id"`
	SubjectID     int64           `json:"subject_id"`
	SubjectName   string          `json:"subject_name"`
	WorkTypeID    int64           `json:"work_type_id"`
	WorkTypeName  string          `json:"work_type_name"`
	IsFinal       bool            `json:"is_final"`
	Value         int             `json:"value"`
	SchoolCoef    float64         `json:"school_coef"`
	GradeDate     string          `json:"grade_date"`
	YearID        int64           `json:"academic_year_id"`
	Comment       string          `json:"comment"`
	Amount        int64           `json:"amount"`
	Breakdown     json.RawMessage `json:"breakdown"`
	EnteredOn     string          `json:"entered_on"`
	EditableUntil string          `json:"editable_until"`
	Editable      bool            `json:"editable"`
	CreatedBy     int64           `json:"created_by"`
	CreatedAt     string          `json:"created_at"`
	UpdatedAt     string          `json:"updated_at"`
}

type GradeInput struct {
	ChildID    int64    `json:"child_id"`
	SubjectID  int64    `json:"subject_id"`
	WorkTypeID int64    `json:"work_type_id"` // 0 = default work type ("текущая")
	Value      int      `json:"value"`
	SchoolCoef *float64 `json:"school_coef"` // nil = 1
	GradeDate  string   `json:"grade_date"`  // "" = today
	Comment    string   `json:"comment"`
}

// resolved is a validated input with the catalog versions in force on the grade date.
type resolved struct {
	in        GradeInput
	yearID    int64
	breakdown money.Breakdown
}

func (a *App) resolveGrade(ctx context.Context, ex execer, in GradeInput, allowArchived bool) (*resolved, error) {
	if !analytics.ValidValue(in.Value) {
		return nil, Invalid("bad_value", "Оценка — от 1 до 5, «зачёт» или «не зачёт»")
	}
	coef := 1.0
	if in.SchoolCoef != nil {
		coef = *in.SchoolCoef
	}
	if err := validCoef(coef, "Школьный коэффициент"); err != nil {
		return nil, err
	}
	in.SchoolCoef = &coef
	today := a.Clock.Today()
	if in.GradeDate == "" {
		in.GradeDate = today
	}
	if err := validDate(in.GradeDate); err != nil {
		return nil, err
	}
	if in.GradeDate > today {
		return nil, Invalid("future_date", "Дата оценки не может быть позже сегодняшней")
	}
	in.Comment = strings.TrimSpace(in.Comment)
	if len([]rune(in.Comment)) > 500 {
		return nil, Invalid("bad_comment", "Комментарий — до 500 символов")
	}
	var role string
	if err := ex.QueryRowContext(ctx, `SELECT role FROM users WHERE id=?`, in.ChildID).Scan(&role); err != nil || role != RoleChild {
		return nil, NotFound("child_not_found", "Ребёнок не найден")
	}
	var archived bool
	if err := ex.QueryRowContext(ctx, `SELECT archived FROM subjects WHERE id=?`, in.SubjectID).Scan(&archived); errors.Is(err, sql.ErrNoRows) {
		return nil, Invalid("bad_subject", "Предмет не найден")
	} else if err != nil {
		return nil, err
	}
	if archived && !allowArchived {
		return nil, Invalid("subject_archived", "Предмет в архиве")
	}
	if in.WorkTypeID == 0 {
		if err := ex.QueryRowContext(ctx, `SELECT id FROM work_types WHERE is_default=1 AND archived=0 ORDER BY sort_order LIMIT 1`).Scan(&in.WorkTypeID); err != nil {
			return nil, Invalid("no_default_work_type", "Не задан вид работы по умолчанию")
		}
	}
	if err := ex.QueryRowContext(ctx, `SELECT archived FROM work_types WHERE id=?`, in.WorkTypeID).Scan(&archived); errors.Is(err, sql.ErrNoRows) {
		return nil, Invalid("bad_work_type", "Вид работы не найден")
	} else if err != nil {
		return nil, err
	}
	if archived && !allowArchived {
		return nil, Invalid("work_type_archived", "Вид работы в архиве")
	}
	year, err := a.YearAt(ctx, ex, in.GradeDate)
	if err != nil {
		return nil, err
	}
	if year == nil {
		return nil, Invalid("no_school_year", "Дата оценки вне учебного года. Создайте или продлите учебный год")
	}

	// Versions in force on the grade date, not the entry date (ТЗ §3.2).
	scale, err := scanScale(ex.QueryRowContext(ctx, `SELECT `+scaleCols+` FROM scale_versions WHERE effective_from<=? ORDER BY effective_from DESC LIMIT 1`, in.GradeDate))
	if err != nil {
		return nil, Invalid("no_scale", "Нет версии шкалы на эту дату")
	}
	var weightID, wtID int64
	var weight, wtCoef float64
	if err := ex.QueryRowContext(ctx, `SELECT id, weight FROM subject_weight_versions WHERE subject_id=? AND effective_from<=? ORDER BY effective_from DESC LIMIT 1`, in.SubjectID, in.GradeDate).Scan(&weightID, &weight); err != nil {
		return nil, Invalid("no_weight", "Нет веса предмета на эту дату")
	}
	if err := ex.QueryRowContext(ctx, `SELECT id, coef FROM work_type_coef_versions WHERE work_type_id=? AND effective_from<=? ORDER BY effective_from DESC LIMIT 1`, in.WorkTypeID, in.GradeDate).Scan(&wtID, &wtCoef); err != nil {
		return nil, Invalid("no_work_type_coef", "Нет коэффициента вида работы на эту дату")
	}
	b := money.Compute(money.Inputs{Base: scale.amount(in.Value), SchoolCoef: coef, SubjectWeight: weight, WorkTypeCoef: wtCoef, PenaltyMultiplier: scale.PenaltyMultiplier})
	b.ScaleVersionID, b.WeightVersion, b.WorkTypeVer = scale.ID, weightID, wtID
	return &resolved{in: in, yearID: year.ID, breakdown: b}, nil
}

// PreviewGrade computes the amount before saving, so the form can show it (ТЗ §10.2).
func (a *App) PreviewGrade(ctx context.Context, actor *User, in GradeInput) (*money.Breakdown, error) {
	if !actor.IsParent() {
		return nil, ErrForbidden
	}
	r, err := a.resolveGrade(ctx, a.DB, in, false)
	if err != nil {
		return nil, err
	}
	return &r.breakdown, nil
}

// CreateGrades saves one or many grades atomically (a batch from the e-diary, ТЗ §10.2).
func (a *App) CreateGrades(ctx context.Context, actor *User, list []GradeInput) ([]*Grade, error) {
	if !actor.IsParent() {
		return nil, ErrForbidden
	}
	if len(list) == 0 || len(list) > 200 {
		return nil, Invalid("bad_batch", "За раз можно внести от 1 до 200 оценок")
	}
	ids := make([]int64, 0, len(list))
	err := a.tx(ctx, func(tx *sql.Tx) error {
		for i, in := range list {
			r, err := a.resolveGrade(ctx, tx, in, false)
			if err != nil {
				if e, ok := AsError(err); ok && len(list) > 1 {
					return &Error{e.Kind, e.Code, rowPrefix(i) + e.Message}
				}
				return err
			}
			bd, _ := json.Marshal(r.breakdown)
			now := a.now()
			res, err := tx.ExecContext(ctx, `INSERT INTO grades(child_id, subject_id, work_type_id, value, school_coef, grade_date, academic_year_id, comment, amount, breakdown, entered_on, created_by, created_at, updated_at)
				VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				r.in.ChildID, r.in.SubjectID, r.in.WorkTypeID, r.in.Value, *r.in.SchoolCoef, r.in.GradeDate, r.yearID, nullStr(r.in.Comment),
				r.breakdown.Amount, string(bd), a.Clock.Today(), actor.ID, now, now)
			if err != nil {
				return err
			}
			id, _ := res.LastInsertId()
			ids = append(ids, id)
			g, err := a.gradeByID(ctx, tx, id)
			if err != nil {
				return err
			}
			if err := a.audit(ctx, tx, actor, "grade", id, "create", g.ChildID, nil, gradeAuditView(g)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]*Grade, 0, len(ids))
	for _, id := range ids {
		g, err := a.gradeByID(ctx, a.DB, id)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, nil
}

func rowPrefix(i int) string { return "Строка " + strconv.Itoa(i+1) + ": " }

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// gradeAuditView keeps the journal readable: what changed, in people's terms.
func gradeAuditView(g *Grade) map[string]any {
	return map[string]any{
		"subject": g.SubjectName, "work_type": g.WorkTypeName, "value": g.Value, "school_coef": g.SchoolCoef,
		"grade_date": g.GradeDate, "comment": g.Comment, "amount": g.Amount,
	}
}

const gradeSelect = `SELECT g.id, g.child_id, g.subject_id, s.name, g.work_type_id, w.name, w.is_final, g.value, g.school_coef, g.grade_date,
	g.academic_year_id, COALESCE(g.comment,''), g.amount, g.breakdown, g.entered_on, g.created_by, g.created_at, g.updated_at
	FROM grades g JOIN subjects s ON s.id=g.subject_id JOIN work_types w ON w.id=g.work_type_id`

func (a *App) scanGrade(sc interface{ Scan(...any) error }) (*Grade, error) {
	g := &Grade{}
	var bd string
	err := sc.Scan(&g.ID, &g.ChildID, &g.SubjectID, &g.SubjectName, &g.WorkTypeID, &g.WorkTypeName, &g.IsFinal, &g.Value, &g.SchoolCoef,
		&g.GradeDate, &g.YearID, &g.Comment, &g.Amount, &bd, &g.EnteredOn, &g.CreatedBy, &g.CreatedAt, &g.UpdatedAt)
	if err != nil {
		return nil, err
	}
	g.Breakdown = json.RawMessage(bd)
	g.EditableUntil = editableUntil(g.EnteredOn)
	g.Editable = a.Clock.Today() <= g.EditableUntil
	return g, nil
}

func (a *App) gradeByID(ctx context.Context, ex execer, id int64) (*Grade, error) {
	g, err := a.scanGrade(ex.QueryRowContext(ctx, gradeSelect+` WHERE g.id=? AND g.deleted_at IS NULL`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, NotFound("grade_not_found", "Оценка не найдена")
	}
	return g, err
}

func (a *App) GetGrade(ctx context.Context, viewer *User, id int64) (*Grade, error) {
	g, err := a.gradeByID(ctx, a.DB, id)
	if err != nil {
		return nil, err
	}
	if !viewer.CanViewChild(g.ChildID) {
		return nil, NotFound("grade_not_found", "Оценка не найдена")
	}
	if !viewer.IsParent() {
		g.Editable = false
	}
	return g, nil
}

// UpdateGrade edits a grade inside the window and recomputes its amount with the
// versions in force on the (possibly new) grade date (ТЗ §5).
func (a *App) UpdateGrade(ctx context.Context, actor *User, id int64, in GradeInput) (*Grade, error) {
	if !actor.IsParent() {
		return nil, ErrForbidden
	}
	err := a.tx(ctx, func(tx *sql.Tx) error {
		before, err := a.gradeByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := a.checkWindow(before.EnteredOn); err != nil {
			return err
		}
		in.ChildID = before.ChildID // a grade doesn't move between children
		// Archived subject/work type stay allowed when unchanged.
		r, err := a.resolveGrade(ctx, tx, in, in.SubjectID == before.SubjectID && in.WorkTypeID == before.WorkTypeID)
		if err != nil {
			return err
		}
		bd, _ := json.Marshal(r.breakdown)
		if _, err := tx.ExecContext(ctx, `UPDATE grades SET subject_id=?, work_type_id=?, value=?, school_coef=?, grade_date=?, academic_year_id=?, comment=?, amount=?, breakdown=?, updated_at=? WHERE id=?`,
			r.in.SubjectID, r.in.WorkTypeID, r.in.Value, *r.in.SchoolCoef, r.in.GradeDate, r.yearID, nullStr(r.in.Comment), r.breakdown.Amount, string(bd), a.now(), id); err != nil {
			return err
		}
		after, err := a.gradeByID(ctx, tx, id)
		if err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, "grade", id, "update", before.ChildID, gradeAuditView(before), gradeAuditView(after))
	})
	if err != nil {
		return nil, err
	}
	return a.gradeByID(ctx, a.DB, id)
}

// DeleteGrade removes a grade and its accrual inside the window; the journal keeps it.
func (a *App) DeleteGrade(ctx context.Context, actor *User, id int64) error {
	if !actor.IsParent() {
		return ErrForbidden
	}
	return a.tx(ctx, func(tx *sql.Tx) error {
		before, err := a.gradeByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := a.checkWindow(before.EnteredOn); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE grades SET deleted_at=? WHERE id=?`, a.now(), id); err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, "grade", id, "delete", before.ChildID, gradeAuditView(before), nil)
	})
}

type GradeFilter struct {
	ChildID    int64
	YearID     int64
	From, To   string
	SubjectID  int64
	WorkTypeID int64
	Value      int
	Final      *bool
	Limit      int
	Offset     int
}

type GradePage struct {
	Items []*Grade `json:"items"`
	Total int      `json:"total"`
}

// ListGrades returns a child's grades, newest first. Reports link here with the same filter (ТЗ §7).
func (a *App) ListGrades(ctx context.Context, viewer *User, f GradeFilter) (*GradePage, error) {
	if err := a.requireChild(ctx, viewer, f.ChildID); err != nil {
		return nil, err
	}
	where := ` WHERE g.deleted_at IS NULL AND g.child_id=?`
	args := []any{f.ChildID}
	if f.YearID > 0 {
		where += ` AND g.academic_year_id=?`
		args = append(args, f.YearID)
	}
	if f.From != "" {
		where += ` AND g.grade_date>=?`
		args = append(args, f.From)
	}
	if f.To != "" {
		where += ` AND g.grade_date<=?`
		args = append(args, f.To)
	}
	if f.SubjectID > 0 {
		where += ` AND g.subject_id=?`
		args = append(args, f.SubjectID)
	}
	if f.WorkTypeID > 0 {
		where += ` AND g.work_type_id=?`
		args = append(args, f.WorkTypeID)
	}
	if f.Value != 0 {
		where += ` AND g.value=?`
		args = append(args, f.Value)
	}
	if f.Final != nil {
		where += ` AND w.is_final=?`
		args = append(args, boolInt(*f.Final))
	}
	page := &GradePage{Items: []*Grade{}}
	if err := a.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM grades g JOIN work_types w ON w.id=g.work_type_id`+where, args...).Scan(&page.Total); err != nil {
		return nil, err
	}
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	rows, err := a.DB.QueryContext(ctx, gradeSelect+where+` ORDER BY g.grade_date DESC, g.id DESC LIMIT ? OFFSET ?`, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		g, err := a.scanGrade(rows)
		if err != nil {
			return nil, err
		}
		if !viewer.IsParent() {
			g.Editable = false
		}
		page.Items = append(page.Items, g)
	}
	return page, rows.Err()
}
