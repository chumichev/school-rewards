package app

import (
	"context"
	"time"

	"github.com/chumichev/school-rewards/internal/analytics"
	"github.com/chumichev/school-rewards/internal/clock"
)

// Range selects grades for a report. Default: the current school year (ТЗ §7).
type Range struct {
	YearID   int64
	PeriodID int64
	From, To string
}

type ResolvedRange struct {
	From     string `json:"from"`
	To       string `json:"to"`
	YearID   int64  `json:"academic_year_id,omitempty"`
	PeriodID int64  `json:"period_id,omitempty"`
	Label    string `json:"label"`
}

func (a *App) resolveRange(ctx context.Context, r Range) (*ResolvedRange, error) {
	out := &ResolvedRange{}
	switch {
	case r.PeriodID > 0:
		p, err := a.GetPeriod(ctx, r.PeriodID)
		if err != nil {
			return nil, err
		}
		out.From, out.To, out.PeriodID, out.YearID, out.Label = p.StartDate, p.EndDate, p.ID, p.YearID, p.Name
	case r.YearID > 0 || (r.From == "" && r.To == ""):
		id := r.YearID
		if id == 0 {
			var err error
			if id, err = a.CurrentYearID(ctx); err != nil {
				return nil, err
			}
		}
		y, err := a.GetYear(ctx, id)
		if err != nil {
			return nil, err
		}
		out.From, out.To, out.YearID, out.Label = y.StartDate, y.EndDate, y.ID, y.Name
	default:
		out.From, out.To = "0000-01-01", "9999-12-31"
	}
	if r.From != "" {
		if err := validDate(r.From); err != nil {
			return nil, err
		}
		if r.From > out.From {
			out.From = r.From
		}
	}
	if r.To != "" {
		if err := validDate(r.To); err != nil {
			return nil, err
		}
		if r.To < out.To {
			out.To = r.To
		}
	}
	if out.Label == "" {
		out.Label = out.From + " — " + out.To
	}
	return out, nil
}

func (a *App) loadGrades(ctx context.Context, childID int64, from, to string) ([]analytics.Grade, error) {
	rows, err := a.DB.QueryContext(ctx, `SELECT g.id, g.grade_date, g.subject_id, g.work_type_id, g.value, g.school_coef, w.is_final
		FROM grades g JOIN work_types w ON w.id=g.work_type_id
		WHERE g.child_id=? AND g.deleted_at IS NULL AND g.grade_date>=? AND g.grade_date<=? ORDER BY g.grade_date, g.id`, childID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []analytics.Grade{}
	for rows.Next() {
		var g analytics.Grade
		if err := rows.Scan(&g.ID, &g.Date, &g.SubjectID, &g.WorkTypeID, &g.Value, &g.Coef, &g.IsFinal); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

type SummaryReport struct {
	Range   *ResolvedRange     `json:"range"`
	Summary *analytics.Summary `json:"summary"`
	Streaks analytics.Streaks  `json:"streaks"`
}

// AnalyticsSummary: per-subject averages, grade counts, by work type, streaks.
func (a *App) AnalyticsSummary(ctx context.Context, viewer *User, childID int64, r Range) (*SummaryReport, error) {
	if err := a.requireChild(ctx, viewer, childID); err != nil {
		return nil, err
	}
	rr, err := a.resolveRange(ctx, r)
	if err != nil {
		return nil, err
	}
	gs, err := a.loadGrades(ctx, childID, rr.From, rr.To)
	if err != nil {
		return nil, err
	}
	return &SummaryReport{Range: rr, Summary: analytics.Summarize(gs), Streaks: analytics.CountStreaks(gs)}, nil
}

type TrendReport struct {
	Range    *ResolvedRange           `json:"range"`
	Subjects []analytics.SubjectTrend `json:"subjects"`
}

func (a *App) AnalyticsTrend(ctx context.Context, viewer *User, childID int64, r Range) (*TrendReport, error) {
	if err := a.requireChild(ctx, viewer, childID); err != nil {
		return nil, err
	}
	rr, err := a.resolveRange(ctx, r)
	if err != nil {
		return nil, err
	}
	gs, err := a.loadGrades(ctx, childID, rr.From, rr.To)
	if err != nil {
		return nil, err
	}
	g, err := a.General(ctx)
	if err != nil {
		return nil, err
	}
	return &TrendReport{Range: rr, Subjects: analytics.Trend(gs, g.DropThreshold)}, nil
}

type ForecastReport struct {
	Range    *ResolvedRange              `json:"range"`
	Subjects []analytics.SubjectForecast `json:"subjects"`
}

// AnalyticsForecast predicts the period result; default period = the one containing today,
// falling back to the current school year.
func (a *App) AnalyticsForecast(ctx context.Context, viewer *User, childID, periodID int64) (*ForecastReport, error) {
	if err := a.requireChild(ctx, viewer, childID); err != nil {
		return nil, err
	}
	r := Range{PeriodID: periodID}
	if periodID == 0 {
		p, err := a.PeriodAt(ctx, a.Clock.Today())
		if err != nil {
			return nil, err
		}
		if p != nil {
			r.PeriodID = p.ID
		}
	}
	rr, err := a.resolveRange(ctx, r)
	if err != nil {
		return nil, err
	}
	gs, err := a.loadGrades(ctx, childID, rr.From, rr.To)
	if err != nil {
		return nil, err
	}
	g, err := a.General(ctx)
	if err != nil {
		return nil, err
	}
	return &ForecastReport{Range: rr, Subjects: analytics.Forecast(gs, analytics.Thresholds{T5: g.Forecast5, T4: g.Forecast4, T3: g.Forecast3})}, nil
}

type CompareSide struct {
	Range    *ResolvedRange     `json:"range"`
	Average  *float64           `json:"average"`
	Subjects map[int64]*float64 `json:"subjects"`
}

type CompareReport struct {
	Kind     string       `json:"kind"`
	Current  *CompareSide `json:"current"`
	Previous *CompareSide `json:"previous"` // nil when there is nothing to compare with
}

// AnalyticsCompare compares this period/year/month with the previous one (ТЗ §7).
func (a *App) AnalyticsCompare(ctx context.Context, viewer *User, childID int64, kind string) (*CompareReport, error) {
	if err := a.requireChild(ctx, viewer, childID); err != nil {
		return nil, err
	}
	today := a.Clock.Today()
	var cur, prev *ResolvedRange
	switch kind {
	case "period":
		// Current = the latest period that has started; previous = the one before it.
		var curID, prevID int64
		a.DB.QueryRowContext(ctx, `SELECT id FROM academic_periods WHERE start_date<=? ORDER BY start_date DESC LIMIT 1`, today).Scan(&curID)
		if curID == 0 {
			return nil, NotFound("no_period", "Учебные периоды не заданы")
		}
		cp, _ := a.GetPeriod(ctx, curID)
		a.DB.QueryRowContext(ctx, `SELECT id FROM academic_periods WHERE start_date<? ORDER BY start_date DESC LIMIT 1`, cp.StartDate).Scan(&prevID)
		var err error
		if cur, err = a.resolveRange(ctx, Range{PeriodID: curID}); err != nil {
			return nil, err
		}
		if prevID > 0 {
			if prev, err = a.resolveRange(ctx, Range{PeriodID: prevID}); err != nil {
				return nil, err
			}
		}
	case "year":
		id, err := a.CurrentYearID(ctx)
		if err != nil {
			return nil, err
		}
		if cur, err = a.resolveRange(ctx, Range{YearID: id}); err != nil {
			return nil, err
		}
		var prevID int64
		a.DB.QueryRowContext(ctx, `SELECT id FROM academic_years WHERE start_date<? ORDER BY start_date DESC LIMIT 1`, cur.From).Scan(&prevID)
		if prevID > 0 {
			if prev, err = a.resolveRange(ctx, Range{YearID: prevID}); err != nil {
				return nil, err
			}
		}
	case "month", "":
		kind = "month"
		t, _ := clock.ParseDate(today)
		first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
		cur = &ResolvedRange{From: first.Format(clock.DateLayout), To: first.AddDate(0, 1, -1).Format(clock.DateLayout), Label: monthName(first)}
		pf := first.AddDate(0, -1, 0)
		prev = &ResolvedRange{From: pf.Format(clock.DateLayout), To: first.AddDate(0, 0, -1).Format(clock.DateLayout), Label: monthName(pf)}
	default:
		return nil, Invalid("bad_kind", "Сравнение: period, year или month")
	}
	side := func(rr *ResolvedRange) (*CompareSide, error) {
		if rr == nil {
			return nil, nil
		}
		gs, err := a.loadGrades(ctx, childID, rr.From, rr.To)
		if err != nil {
			return nil, err
		}
		return &CompareSide{Range: rr, Average: analytics.Summarize(gs).Average, Subjects: analytics.SubjectAverages(gs)}, nil
	}
	rep := &CompareReport{Kind: kind}
	var err error
	if rep.Current, err = side(cur); err != nil {
		return nil, err
	}
	if rep.Previous, err = side(prev); err != nil {
		return nil, err
	}
	return rep, nil
}

var monthsRu = [...]string{"январь", "февраль", "март", "апрель", "май", "июнь", "июль", "август", "сентябрь", "октябрь", "ноябрь", "декабрь"}

func monthName(t time.Time) string { return monthsRu[t.Month()-1] + " " + t.Format("2006") }

type BalancePoint struct {
	WeekStart string `json:"week_start"`
	Rewards   int64  `json:"rewards"`   // cumulative
	Penalties int64  `json:"penalties"` // cumulative, ≤ 0
	Paid      int64  `json:"paid"`      // cumulative
	Remaining int64  `json:"remaining"`
}

type BalanceSeries struct {
	YearID int64          `json:"academic_year_id"`
	Points []BalancePoint `json:"points"`
}

// AnalyticsBalance is the year's balance over time, one point per week with activity.
func (a *App) AnalyticsBalance(ctx context.Context, viewer *User, childID, yearID int64) (*BalanceSeries, error) {
	if err := a.requireChild(ctx, viewer, childID); err != nil {
		return nil, err
	}
	rr, err := a.resolveRange(ctx, Range{YearID: yearID})
	if err != nil {
		return nil, err
	}
	type ev struct {
		date   string
		amount int64
		payout bool
	}
	rows, err := a.DB.QueryContext(ctx, `SELECT grade_date, amount, 0 FROM grades WHERE child_id=?1 AND academic_year_id=?2 AND deleted_at IS NULL
		UNION ALL SELECT payout_date, amount, 1 FROM payouts WHERE child_id=?1 AND academic_year_id=?2 AND deleted_at IS NULL
		ORDER BY 1`, childID, rr.YearID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &BalanceSeries{YearID: rr.YearID, Points: []BalancePoint{}}
	var cur BalancePoint
	for rows.Next() {
		var e ev
		if err := rows.Scan(&e.date, &e.amount, &e.payout); err != nil {
			return nil, err
		}
		w := analytics.WeekStart(e.date)
		if cur.WeekStart != "" && w != cur.WeekStart {
			out.Points = append(out.Points, cur)
		}
		cur.WeekStart = w
		switch {
		case e.payout:
			cur.Paid += e.amount
		case e.amount >= 0:
			cur.Rewards += e.amount
		default:
			cur.Penalties += e.amount
		}
		cur.Remaining = cur.Rewards + cur.Penalties - cur.Paid
	}
	if cur.WeekStart != "" {
		out.Points = append(out.Points, cur)
	}
	return out, rows.Err()
}

type AttentionReport struct {
	Today    string                `json:"today"`
	Subjects []analytics.Attention `json:"subjects"`
}

// AnalyticsAttention lists subjects to work on by the weekly digest rules (ТЗ §6.1).
func (a *App) AnalyticsAttention(ctx context.Context, viewer *User, childID int64) (*AttentionReport, error) {
	if err := a.requireChild(ctx, viewer, childID); err != nil {
		return nil, err
	}
	return a.attention(ctx, childID)
}

func (a *App) attention(ctx context.Context, childID int64) (*AttentionReport, error) {
	today := a.Clock.Today()
	g, err := a.General(ctx)
	if err != nil {
		return nil, err
	}
	recent, err := a.loadGrades(ctx, childID, clock.AddDays(today, -27), today)
	if err != nil {
		return nil, err
	}
	// "Below threshold" is measured over the current period (spec open question 6),
	// falling back to the school year when no periods are set.
	var from, to string
	if p, err := a.PeriodAt(ctx, today); err != nil {
		return nil, err
	} else if p != nil {
		from, to = p.StartDate, today
	} else if y, err := a.YearAt(ctx, a.DB, today); err != nil {
		return nil, err
	} else if y != nil {
		from, to = y.StartDate, today
	}
	var period []analytics.Grade
	if from != "" {
		if period, err = a.loadGrades(ctx, childID, from, to); err != nil {
			return nil, err
		}
	}
	return &AttentionReport{Today: today, Subjects: analytics.NeedsAttention(recent, period, today, g.DropThreshold, g.LowAverage)}, nil
}
