// Package analytics holds the pure report computations over a child's grades (ТЗ §6.1, §7).
// The average is weighted by the school coefficient only: Σ(value × K) / Σ(K).
// Period/year results (final work types) earn money but stay out of running averages,
// forecasts and trends; they are reported separately (spec open question 4).
package analytics

import (
	"fmt"
	"math"
	"sort"
	"time"
)

const dateLayout = "2006-01-02"

// Grade values: 1..5 are marks, Pass/Fail are «зачёт»/«не зачёт». Pass/fail grades earn
// money but have no number, so they stay out of every average, trend and forecast.
// Their codes sort as "better than 5" and "worse than 1", so a plain comparison such as
// the streak rule (value ≥ 4) still reads them the natural way.
const (
	Pass = 6
	Fail = -1
)

// ValidValue reports whether v is a mark 1..5 or a pass/fail grade.
func ValidValue(v int) bool { return (v >= 1 && v <= 5) || v == Pass || v == Fail }

// IsMark reports whether v is a numeric mark 1..5.
func IsMark(v int) bool { return v >= 1 && v <= 5 }

type Grade struct {
	ID         int64
	Date       string
	SubjectID  int64
	WorkTypeID int64
	Value      int
	Coef       float64
	IsFinal    bool
}

// averaged reports whether the grade counts in running averages: a mark, not a period result.
func (g Grade) averaged() bool { return !g.IsFinal && IsMark(g.Value) }

// Avg is a weighted average accumulator.
type Avg struct {
	Sum, Weight float64
	Count       int
}

func (a *Avg) Add(g Grade) {
	a.Sum += float64(g.Value) * g.Coef
	a.Weight += g.Coef
	a.Count++
}

// Value returns the average rounded to 2 decimals, or nil with no grades.
func (a Avg) Value() *float64 {
	if a.Weight == 0 {
		return nil
	}
	v := math.Round(a.Sum/a.Weight*100) / 100
	return &v
}

func (a Avg) raw() (float64, bool) {
	if a.Weight == 0 {
		return 0, false
	}
	return a.Sum / a.Weight, true
}

// Distribution counts grades by value: marks 1..5 plus pass/fail.
type Distribution struct {
	marks      [6]int
	Pass, Fail int
}

func (d *Distribution) add(v int) {
	switch {
	case IsMark(v):
		d.marks[v]++
	case v == Pass:
		d.Pass++
	case v == Fail:
		d.Fail++
	}
}

// Of returns the count for a mark 1..5.
func (d Distribution) Of(v int) int { return d.marks[v] }

func (d Distribution) MarshalJSON() ([]byte, error) {
	m := d.marks
	return fmt.Appendf(nil, `{"5":%d,"4":%d,"3":%d,"2":%d,"1":%d,"pass":%d,"fail":%d}`, m[5], m[4], m[3], m[2], m[1], d.Pass, d.Fail), nil
}

type SubjectSummary struct {
	SubjectID    int64        `json:"subject_id"`
	Average      *float64     `json:"average"`
	Count        int          `json:"count"` // grades other than period results, pass/fail included
	Distribution Distribution `json:"distribution"`
	Finals       []FinalGrade `json:"finals"`
}

type FinalGrade struct {
	GradeID    int64  `json:"grade_id"`
	WorkTypeID int64  `json:"work_type_id"`
	Date       string `json:"date"`
	Value      int    `json:"value"`
}

type Summary struct {
	Average      *float64          `json:"average"`
	Count        int               `json:"count"`
	Distribution Distribution      `json:"distribution"`
	Subjects     []*SubjectSummary `json:"subjects"`
	ByWorkType   []WorkTypeAverage `json:"by_work_type"`
}

type WorkTypeAverage struct {
	WorkTypeID int64    `json:"work_type_id"`
	Average    *float64 `json:"average"`
	Count      int      `json:"count"`
}

// Summarize builds per-subject averages and grade counts, plus averages by work type.
func Summarize(grades []Grade) *Summary {
	s := &Summary{Subjects: []*SubjectSummary{}, ByWorkType: []WorkTypeAverage{}}
	var total Avg
	bySubj := map[int64]*SubjectSummary{}
	subjAvg := map[int64]*Avg{}
	wtAvg := map[int64]*Avg{}
	var order, wtOrder []int64
	for _, g := range grades {
		ss := bySubj[g.SubjectID]
		if ss == nil {
			ss = &SubjectSummary{SubjectID: g.SubjectID, Finals: []FinalGrade{}}
			bySubj[g.SubjectID] = ss
			subjAvg[g.SubjectID] = &Avg{}
			order = append(order, g.SubjectID)
		}
		if wtAvg[g.WorkTypeID] == nil {
			wtAvg[g.WorkTypeID] = &Avg{}
			wtOrder = append(wtOrder, g.WorkTypeID)
		}
		if IsMark(g.Value) {
			wtAvg[g.WorkTypeID].Add(g)
		}
		if g.IsFinal {
			ss.Finals = append(ss.Finals, FinalGrade{g.ID, g.WorkTypeID, g.Date, g.Value})
			continue
		}
		ss.Distribution.add(g.Value)
		s.Distribution.add(g.Value)
		ss.Count++
		s.Count++
		if g.averaged() {
			subjAvg[g.SubjectID].Add(g)
			total.Add(g)
		}
	}
	for _, id := range order {
		ss := bySubj[id]
		ss.Average = subjAvg[id].Value()
		s.Subjects = append(s.Subjects, ss)
	}
	for _, id := range wtOrder {
		s.ByWorkType = append(s.ByWorkType, WorkTypeAverage{id, wtAvg[id].Value(), wtAvg[id].Count})
	}
	s.Average = total.Value()
	return s
}

// SubjectAverages returns the running average per subject (finals excluded).
func SubjectAverages(grades []Grade) map[int64]*float64 {
	acc := map[int64]*Avg{}
	for _, g := range grades {
		if !g.averaged() {
			continue
		}
		if acc[g.SubjectID] == nil {
			acc[g.SubjectID] = &Avg{}
		}
		acc[g.SubjectID].Add(g)
	}
	out := map[int64]*float64{}
	for k, a := range acc {
		out[k] = a.Value()
	}
	return out
}

// --- weekly trend ---

type WeekPoint struct {
	WeekStart string   `json:"week_start"` // Monday
	Average   *float64 `json:"average"`
	Count     int      `json:"count"`
	Dropped   bool     `json:"dropped"` // lower than the previous week with grades by more than the threshold
}

type SubjectTrend struct {
	SubjectID int64       `json:"subject_id"`
	Weeks     []WeekPoint `json:"weeks"`
}

// WeekStart returns the Monday of the week containing date.
func WeekStart(date string) string {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return date
	}
	wd := (int(t.Weekday()) + 6) % 7 // Monday = 0
	return t.AddDate(0, 0, -wd).Format(dateLayout)
}

// Trend returns weekly averages per subject, flagging weeks where the average fell.
func Trend(grades []Grade, dropThreshold float64) []SubjectTrend {
	type key struct {
		subj int64
		week string
	}
	acc := map[key]*Avg{}
	weeksBySubj := map[int64]map[string]bool{}
	var subjects []int64
	for _, g := range grades {
		if !g.averaged() {
			continue
		}
		k := key{g.SubjectID, WeekStart(g.Date)}
		if acc[k] == nil {
			acc[k] = &Avg{}
		}
		acc[k].Add(g)
		if weeksBySubj[g.SubjectID] == nil {
			weeksBySubj[g.SubjectID] = map[string]bool{}
			subjects = append(subjects, g.SubjectID)
		}
		weeksBySubj[g.SubjectID][k.week] = true
	}
	out := []SubjectTrend{}
	for _, s := range subjects {
		var weeks []string
		for w := range weeksBySubj[s] {
			weeks = append(weeks, w)
		}
		sort.Strings(weeks)
		st := SubjectTrend{SubjectID: s, Weeks: []WeekPoint{}}
		var prev *float64
		for _, w := range weeks {
			a := acc[key{s, w}]
			v, _ := a.raw()
			p := WeekPoint{WeekStart: w, Average: a.Value(), Count: a.Count}
			if prev != nil && *prev-v > dropThreshold+1e-9 {
				p.Dropped = true
			}
			prev = &v
			st.Weeks = append(st.Weeks, p)
		}
		out = append(out, st)
	}
	return out
}

// --- forecast ---

type Thresholds struct{ T5, T4, T3 float64 }

// Predict turns an average into the expected final grade.
func (t Thresholds) Predict(avg float64) int {
	switch {
	case avg >= t.T5-1e-9:
		return 5
	case avg >= t.T4-1e-9:
		return 4
	case avg >= t.T3-1e-9:
		return 3
	default:
		return 2
	}
}

func (t Thresholds) next(grade int) (int, float64, bool) {
	switch grade {
	case 2:
		return 3, t.T3, true
	case 3:
		return 4, t.T4, true
	case 4:
		return 5, t.T5, true
	}
	return 0, 0, false
}

type SubjectForecast struct {
	SubjectID     int64    `json:"subject_id"`
	Average       *float64 `json:"average"`
	Count         int      `json:"count"`
	Predicted     *int     `json:"predicted"`
	NextGrade     *int     `json:"next_grade"`
	FivesToNext   *int     `json:"fives_to_next"` // fives with coefficient 1 needed to reach the next grade
	NextThreshold *float64 `json:"next_threshold"`
}

// FivesNeeded is the least n with (S + 5n) / (W + n) ≥ target.
func FivesNeeded(sum, weight, target float64) int {
	if weight > 0 && sum/weight >= target-1e-9 {
		return 0
	}
	n := (target*weight - sum) / (5 - target)
	c := int(math.Ceil(n - 1e-9))
	if c < 1 {
		c = 1
	}
	return c
}

// Forecast predicts the period grade per subject from its current average.
func Forecast(grades []Grade, th Thresholds) []SubjectForecast {
	acc := map[int64]*Avg{}
	var order []int64
	for _, g := range grades {
		if !g.averaged() {
			continue
		}
		if acc[g.SubjectID] == nil {
			acc[g.SubjectID] = &Avg{}
			order = append(order, g.SubjectID)
		}
		acc[g.SubjectID].Add(g)
	}
	out := []SubjectForecast{}
	for _, s := range order {
		a := acc[s]
		f := SubjectForecast{SubjectID: s, Average: a.Value(), Count: a.Count}
		if avg, ok := a.raw(); ok {
			p := th.Predict(avg)
			f.Predicted = &p
			if ng, target, ok := th.next(p); ok {
				n := FivesNeeded(a.Sum, a.Weight, target)
				f.NextGrade, f.FivesToNext, f.NextThreshold = &ng, &n, &target
			}
		}
		out = append(out, f)
	}
	return out
}

// --- streaks ---

type Streaks struct {
	Current int `json:"current"`
	Record  int `json:"record"`
}

// CountStreaks counts grades in a row without a 3 or lower, in date order (ТЗ §7).
// A «зачёт» continues the streak and a «не зачёт» breaks it.
func CountStreaks(grades []Grade) Streaks {
	gs := append([]Grade(nil), grades...)
	sort.SliceStable(gs, func(i, j int) bool {
		if gs[i].Date != gs[j].Date {
			return gs[i].Date < gs[j].Date
		}
		return gs[i].ID < gs[j].ID
	})
	var s Streaks
	for _, g := range gs {
		if g.IsFinal {
			continue
		}
		if g.Value >= 4 {
			s.Current++
			if s.Current > s.Record {
				s.Record = s.Current
			}
		} else {
			s.Current = 0
		}
	}
	return s
}

// --- weekly digest rules (ТЗ §6.1) ---

type Attention struct {
	SubjectID    int64    `json:"subject_id"`
	Dropped      bool     `json:"dropped"`
	RecentAvg    *float64 `json:"recent_average"`   // last 14 days
	PreviousAvg  *float64 `json:"previous_average"` // the 14 days before
	BelowLow     bool     `json:"below_threshold"`
	PeriodAvg    *float64 `json:"period_average"`
	LowThreshold float64  `json:"threshold"`
}

// NeedsAttention applies the digest rules on today's date:
//   - dropped: average of the last 14 days (today included) is lower than the previous
//     14 days by more than dropThreshold; both windows need at least one grade;
//   - below threshold: average over the current academic period (periodGrades) < low (0 = off).
func NeedsAttention(grades, periodGrades []Grade, today string, dropThreshold, low float64) []Attention {
	t, _ := time.Parse(dateLayout, today)
	recentFrom := t.AddDate(0, 0, -13).Format(dateLayout)
	prevFrom := t.AddDate(0, 0, -27).Format(dateLayout)
	recent, prev, period := map[int64]*Avg{}, map[int64]*Avg{}, map[int64]*Avg{}
	var order []int64
	seen := map[int64]bool{}
	add := func(m map[int64]*Avg, g Grade) {
		if m[g.SubjectID] == nil {
			m[g.SubjectID] = &Avg{}
		}
		m[g.SubjectID].Add(g)
		if !seen[g.SubjectID] {
			seen[g.SubjectID] = true
			order = append(order, g.SubjectID)
		}
	}
	for _, g := range grades {
		if !g.averaged() || g.Date > today {
			continue
		}
		if g.Date >= recentFrom {
			add(recent, g)
		} else if g.Date >= prevFrom {
			add(prev, g)
		}
	}
	for _, g := range periodGrades {
		if g.averaged() {
			add(period, g)
		}
	}
	out := []Attention{}
	for _, s := range order {
		a := Attention{SubjectID: s, LowThreshold: low}
		if r, p := recent[s], prev[s]; r != nil && p != nil {
			rv, _ := r.raw()
			pv, _ := p.raw()
			a.RecentAvg, a.PreviousAvg = r.Value(), p.Value()
			a.Dropped = pv-rv > dropThreshold+1e-9
		}
		if p := period[s]; p != nil && low > 0 {
			v, _ := p.raw()
			a.PeriodAvg = p.Value()
			a.BelowLow = v < low-1e-9
		}
		if a.Dropped || a.BelowLow {
			out = append(out, a)
		}
	}
	return out
}
