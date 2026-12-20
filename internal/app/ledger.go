package app

import (
	"context"
	"time"

	"github.com/chumichev/school-rewards/internal/analytics"
)

// LedgerRow is one line of the «Сводка» tables: counts, accrued/withheld money, payouts, balance.
type LedgerRow struct {
	Count   int            `json:"count"`
	Average *float64       `json:"average"`
	Dist    map[string]int `json:"dist"`
	Plus    int64          `json:"plus"`    // sum of positive records (pass included)
	Minus   int64          `json:"minus"`   // sum of negative records, ≤ 0 (fail and ×1.5 penalty included)
	Paid    int64          `json:"paid"`    // payouts dated inside the period
	Balance int64          `json:"balance"` // cumulative since the year start, up to the period end (or today)
}

type LedgerPeriod struct {
	From string `json:"from"`
	To   string `json:"to"`
	LedgerRow
}

type LedgerMonth struct {
	Month string `json:"month"` // 2026-09
	From  string `json:"from"`
	To    string `json:"to"`
	LedgerRow
}

type LedgerReport struct {
	YearID  int64  `json:"academic_year_id"`
	Today   string `json:"today"` // the anchor: today, or the year's end for an archived year
	Periods struct {
		Today LedgerPeriod `json:"today"`
		Week  LedgerPeriod `json:"week"`
		Year  LedgerPeriod `json:"year"`
	} `json:"periods"`
	Months []LedgerMonth `json:"months"` // from the year's first month up to the current one
}

type ledgerGrade struct {
	g      analytics.Grade
	amount int64
}
type ledgerPayout struct {
	date   string
	amount int64
}

func clampDate(d, lo, hi string) string {
	if d < lo {
		return lo
	}
	if d > hi {
		return hi
	}
	return d
}

// AnalyticsLedger builds the «Сводка» report for a school year. Parents only.
func (a *App) AnalyticsLedger(ctx context.Context, viewer *User, childID, yearID int64) (*LedgerReport, error) {
	if !viewer.IsParent() {
		return nil, Forbidden("forbidden", "Сводка доступна только родителям")
	}
	if err := a.requireChild(ctx, viewer, childID); err != nil {
		return nil, err
	}
	rr, err := a.resolveRange(ctx, Range{YearID: yearID})
	if err != nil {
		return nil, err
	}
	rows, err := a.DB.QueryContext(ctx, `SELECT g.id, g.grade_date, g.subject_id, g.work_type_id, g.value, g.school_coef, w.is_final, g.amount
		FROM grades g JOIN work_types w ON w.id=g.work_type_id
		WHERE g.child_id=? AND g.academic_year_id=? AND g.deleted_at IS NULL ORDER BY g.grade_date, g.id`, childID, rr.YearID)
	if err != nil {
		return nil, err
	}
	var grades []ledgerGrade
	for rows.Next() {
		var lg ledgerGrade
		if err := rows.Scan(&lg.g.ID, &lg.g.Date, &lg.g.SubjectID, &lg.g.WorkTypeID, &lg.g.Value, &lg.g.Coef, &lg.g.IsFinal, &lg.amount); err != nil {
			rows.Close()
			return nil, err
		}
		grades = append(grades, lg)
	}
	rows.Close()
	prows, err := a.DB.QueryContext(ctx, `SELECT payout_date, amount FROM payouts WHERE child_id=? AND academic_year_id=? AND deleted_at IS NULL ORDER BY payout_date`, childID, rr.YearID)
	if err != nil {
		return nil, err
	}
	var payouts []ledgerPayout
	for prows.Next() {
		var p ledgerPayout
		if err := prows.Scan(&p.date, &p.amount); err != nil {
			prows.Close()
			return nil, err
		}
		// summer payouts count to the month the year ended in
		p.date = clampDate(p.date, rr.From, rr.To)
		payouts = append(payouts, p)
	}
	prows.Close()

	anchor := a.Clock.Today()
	if anchor > rr.To {
		anchor = rr.To
	}
	if anchor < rr.From {
		anchor = rr.From
	}
	// row builds the line for [from, to]; balance is cumulative up to min(to, anchor).
	row := func(from, to string) LedgerRow {
		var gs []analytics.Grade
		var r LedgerRow
		cut := to
		if cut > anchor {
			cut = anchor
		}
		var cum int64
		for _, lg := range grades {
			if lg.g.Date <= cut {
				cum += lg.amount
			}
			if lg.g.Date < from || lg.g.Date > to {
				continue
			}
			gs = append(gs, lg.g)
			if lg.amount >= 0 {
				r.Plus += lg.amount
			} else {
				r.Minus += lg.amount
			}
		}
		for _, p := range payouts {
			if p.date <= cut {
				cum -= p.amount
			}
			if p.date >= from && p.date <= to {
				r.Paid += p.amount
			}
		}
		s := analytics.Summarize(gs)
		r.Count, r.Average = s.Count-s.Distribution.Pass-s.Distribution.Fail, s.Average
		r.Dist = map[string]int{}
		for _, k := range []string{"5", "4", "3", "2", "1"} {
			r.Dist[k] = s.Distribution.Of(int(k[0] - '0'))
		}
		r.Balance = cum
		return r
	}

	out := &LedgerReport{YearID: rr.YearID, Today: anchor, Months: []LedgerMonth{}}
	out.Periods.Today = LedgerPeriod{anchor, anchor, row(anchor, anchor)}
	ws := analytics.WeekStart(anchor)
	we := addDaysISO(ws, 6)
	out.Periods.Week = LedgerPeriod{ws, we, row(clampDate(ws, rr.From, rr.To), clampDate(we, rr.From, rr.To))}
	out.Periods.Year = LedgerPeriod{rr.From, rr.To, row(rr.From, rr.To)}

	start, _ := time.Parse("2006-01-02", rr.From)
	end, _ := time.Parse("2006-01-02", rr.To)
	for m := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC); !m.After(end); m = m.AddDate(0, 1, 0) {
		from := clampDate(m.Format("2006-01-02"), rr.From, rr.To)
		if from > anchor {
			break
		}
		to := clampDate(m.AddDate(0, 1, -1).Format("2006-01-02"), rr.From, rr.To)
		out.Months = append(out.Months, LedgerMonth{m.Format("2006-01"), from, to, row(from, to)})
	}
	return out, nil
}

func addDaysISO(d string, n int) string {
	t, _ := time.Parse("2006-01-02", d)
	return t.AddDate(0, 0, n).Format("2006-01-02")
}
