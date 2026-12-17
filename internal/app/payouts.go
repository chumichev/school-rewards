package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

type Payout struct {
	ID            int64  `json:"id"`
	ChildID       int64  `json:"child_id"`
	Amount        int64  `json:"amount"`
	PayoutDate    string `json:"payout_date"`
	YearID        int64  `json:"academic_year_id"`
	Method        string `json:"method"`
	Comment       string `json:"comment"`
	EnteredOn     string `json:"entered_on"`
	EditableUntil string `json:"editable_until"`
	Editable      bool   `json:"editable"`
	CreatedBy     int64  `json:"created_by"`
	CreatedAt     string `json:"created_at"`
}

type PayoutInput struct {
	ChildID    int64  `json:"child_id"`
	Amount     int64  `json:"amount"`
	PayoutDate string `json:"payout_date"`      // "" = today
	YearID     int64  `json:"academic_year_id"` // 0 = year of the date, or the last ended one
	Method     string `json:"method"`           // card | cash | other; "" = card
	Comment    string `json:"comment"`
}

// payoutYear picks the school year a payout settles: the one containing the date, or —
// in the summer gap — the year that has just ended (spec open question 9).
func (a *App) payoutYear(ctx context.Context, ex execer, date string) (int64, error) {
	y, err := a.YearAt(ctx, ex, date)
	if err != nil {
		return 0, err
	}
	if y != nil {
		return y.ID, nil
	}
	var id int64
	err = ex.QueryRowContext(ctx, `SELECT id FROM academic_years WHERE end_date<? ORDER BY end_date DESC LIMIT 1`, date).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, Invalid("no_school_year", "Нет учебного года, к которому отнести выплату")
	}
	return id, err
}

func (a *App) validatePayout(ctx context.Context, ex execer, in *PayoutInput) error {
	if in.Amount <= 0 || in.Amount > 1_000_000_000 {
		return Invalid("bad_amount", "Сумма выплаты должна быть больше нуля")
	}
	today := a.Clock.Today()
	if in.PayoutDate == "" {
		in.PayoutDate = today
	}
	if err := validDate(in.PayoutDate); err != nil {
		return err
	}
	if in.PayoutDate > today {
		return Invalid("future_date", "Дата выплаты не может быть позже сегодняшней")
	}
	switch in.Method {
	case "":
		in.Method = "card"
	case "card", "cash", "other":
	default:
		return Invalid("bad_method", "Способ выплаты: card, cash или other")
	}
	in.Comment = strings.TrimSpace(in.Comment)
	if len([]rune(in.Comment)) > 500 {
		return Invalid("bad_comment", "Комментарий — до 500 символов")
	}
	var role string
	if err := ex.QueryRowContext(ctx, `SELECT role FROM users WHERE id=?`, in.ChildID).Scan(&role); err != nil || role != RoleChild {
		return NotFound("child_not_found", "Ребёнок не найден")
	}
	if in.YearID == 0 {
		id, err := a.payoutYear(ctx, ex, in.PayoutDate)
		if err != nil {
			return err
		}
		in.YearID = id
	} else {
		var ok bool
		if err := ex.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM academic_years WHERE id=?)`, in.YearID).Scan(&ok); err != nil || !ok {
			return Invalid("bad_year", "Учебный год не найден")
		}
	}
	return nil
}

const payoutSelect = `SELECT id, child_id, amount, payout_date, academic_year_id, method, COALESCE(comment,''), entered_on, created_by, created_at FROM payouts`

func (a *App) scanPayout(sc interface{ Scan(...any) error }) (*Payout, error) {
	p := &Payout{}
	if err := sc.Scan(&p.ID, &p.ChildID, &p.Amount, &p.PayoutDate, &p.YearID, &p.Method, &p.Comment, &p.EnteredOn, &p.CreatedBy, &p.CreatedAt); err != nil {
		return nil, err
	}
	p.EditableUntil = editableUntil(p.EnteredOn)
	p.Editable = a.Clock.Today() <= p.EditableUntil
	return p, nil
}

func (a *App) payoutByID(ctx context.Context, ex execer, id int64) (*Payout, error) {
	p, err := a.scanPayout(ex.QueryRowContext(ctx, payoutSelect+` WHERE id=? AND deleted_at IS NULL`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, NotFound("payout_not_found", "Выплата не найдена")
	}
	return p, err
}

func payoutAuditView(p *Payout) map[string]any {
	return map[string]any{"amount": p.Amount, "payout_date": p.PayoutDate, "academic_year_id": p.YearID, "method": p.Method, "comment": p.Comment}
}

// CreatePayout records a real transfer to the child. Only parents and admins; advances
// beyond the balance are allowed and drive it negative (ТЗ §4).
func (a *App) CreatePayout(ctx context.Context, actor *User, in PayoutInput) (*Payout, error) {
	if !actor.IsParent() {
		return nil, ErrForbidden
	}
	var id int64
	err := a.tx(ctx, func(tx *sql.Tx) error {
		if err := a.validatePayout(ctx, tx, &in); err != nil {
			return err
		}
		now := a.now()
		res, err := tx.ExecContext(ctx, `INSERT INTO payouts(child_id, amount, payout_date, academic_year_id, method, comment, entered_on, created_by, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?)`,
			in.ChildID, in.Amount, in.PayoutDate, in.YearID, in.Method, nullStr(in.Comment), a.Clock.Today(), actor.ID, now, now)
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		p, err := a.payoutByID(ctx, tx, id)
		if err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, "payout", id, "create", in.ChildID, nil, payoutAuditView(p))
	})
	if err != nil {
		return nil, err
	}
	return a.payoutByID(ctx, a.DB, id)
}

func (a *App) UpdatePayout(ctx context.Context, actor *User, id int64, in PayoutInput) (*Payout, error) {
	if !actor.IsParent() {
		return nil, ErrForbidden
	}
	err := a.tx(ctx, func(tx *sql.Tx) error {
		before, err := a.payoutByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := a.checkWindow(before.EnteredOn); err != nil {
			return err
		}
		in.ChildID = before.ChildID
		if err := a.validatePayout(ctx, tx, &in); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE payouts SET amount=?, payout_date=?, academic_year_id=?, method=?, comment=?, updated_at=? WHERE id=?`,
			in.Amount, in.PayoutDate, in.YearID, in.Method, nullStr(in.Comment), a.now(), id); err != nil {
			return err
		}
		after, err := a.payoutByID(ctx, tx, id)
		if err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, "payout", id, "update", before.ChildID, payoutAuditView(before), payoutAuditView(after))
	})
	if err != nil {
		return nil, err
	}
	return a.payoutByID(ctx, a.DB, id)
}

func (a *App) DeletePayout(ctx context.Context, actor *User, id int64) error {
	if !actor.IsParent() {
		return ErrForbidden
	}
	return a.tx(ctx, func(tx *sql.Tx) error {
		before, err := a.payoutByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := a.checkWindow(before.EnteredOn); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE payouts SET deleted_at=? WHERE id=?`, a.now(), id); err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, "payout", id, "delete", before.ChildID, payoutAuditView(before), nil)
	})
}

func (a *App) ListPayouts(ctx context.Context, viewer *User, childID, yearID int64) ([]*Payout, error) {
	if err := a.requireChild(ctx, viewer, childID); err != nil {
		return nil, err
	}
	q := payoutSelect + ` WHERE deleted_at IS NULL AND child_id=?`
	args := []any{childID}
	if yearID > 0 {
		q += ` AND academic_year_id=?`
		args = append(args, yearID)
	}
	rows, err := a.DB.QueryContext(ctx, q+` ORDER BY payout_date DESC, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Payout{}
	for rows.Next() {
		p, err := a.scanPayout(rows)
		if err != nil {
			return nil, err
		}
		if !viewer.IsParent() {
			p.Editable = false
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Balance is one child's account for one school year; it starts at zero each year.
type Balance struct {
	YearID    int64  `json:"academic_year_id"`
	YearName  string `json:"year_name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Rewards   int64  `json:"rewards"`   // sum of positive accruals
	Penalties int64  `json:"penalties"` // sum of negative accruals (≤ 0)
	Accrued   int64  `json:"accrued"`   // rewards + penalties
	Paid      int64  `json:"paid"`
	Remaining int64  `json:"remaining"` // accrued − paid; may be negative
}

// Balances returns the per-year balance for every school year, newest first (current + archive).
func (a *App) Balances(ctx context.Context, viewer *User, childID int64) ([]*Balance, error) {
	if err := a.requireChild(ctx, viewer, childID); err != nil {
		return nil, err
	}
	rows, err := a.DB.QueryContext(ctx, `SELECT y.id, y.name, y.start_date, y.end_date,
		COALESCE((SELECT SUM(amount) FROM grades WHERE child_id=?1 AND academic_year_id=y.id AND deleted_at IS NULL AND amount>0),0),
		COALESCE((SELECT SUM(amount) FROM grades WHERE child_id=?1 AND academic_year_id=y.id AND deleted_at IS NULL AND amount<0),0),
		COALESCE((SELECT SUM(amount) FROM payouts WHERE child_id=?1 AND academic_year_id=y.id AND deleted_at IS NULL),0)
		FROM academic_years y ORDER BY y.start_date DESC`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Balance{}
	for rows.Next() {
		b := &Balance{}
		if err := rows.Scan(&b.YearID, &b.YearName, &b.StartDate, &b.EndDate, &b.Rewards, &b.Penalties, &b.Paid); err != nil {
			return nil, err
		}
		b.Accrued = b.Rewards + b.Penalties
		b.Remaining = b.Accrued - b.Paid
		out = append(out, b)
	}
	return out, rows.Err()
}

// Balance returns one year's balance (0 = the current year, or the most recent one).
func (a *App) Balance(ctx context.Context, viewer *User, childID, yearID int64) (*Balance, error) {
	all, err := a.Balances(ctx, viewer, childID)
	if err != nil {
		return nil, err
	}
	if yearID == 0 {
		id, err := a.CurrentYearID(ctx)
		if err != nil {
			return nil, err
		}
		yearID = id
	}
	for _, b := range all {
		if b.YearID == yearID {
			return b, nil
		}
	}
	return nil, NotFound("year_not_found", "Учебный год не найден")
}

// CurrentYearID is the year containing today, else the latest one that started before today,
// else the earliest upcoming one.
func (a *App) CurrentYearID(ctx context.Context) (int64, error) {
	today := a.Clock.Today()
	var id int64
	err := a.DB.QueryRowContext(ctx, `SELECT id FROM academic_years ORDER BY (start_date<=?1) DESC, CASE WHEN start_date<=?1 THEN start_date END DESC, start_date LIMIT 1`, today).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, NotFound("year_not_found", "Учебный год не задан")
	}
	return id, err
}
