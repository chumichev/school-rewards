package api

import "testing"

func TestAnalyticsEndpoints(t *testing.T) {
	e := newEnv(t)
	f := e.family(t)
	var years struct {
		Years []struct{ ID int64 } `json:"years"`
	}
	f.admin.must(200, "GET", "/api/catalog", nil).decode(t, &years)
	y := itoa(years.Years[0].ID)
	f.admin.must(201, "POST", "/api/years/"+y+"/periods", map[string]string{"name": "1 четверть", "start_date": "2026-09-01", "end_date": "2026-10-31"})
	var q2 struct{ ID int64 }
	f.admin.must(201, "POST", "/api/years/"+y+"/periods", map[string]string{"name": "2 четверть", "start_date": "2026-11-05", "end_date": "2026-12-28"}).decode(t, &q2)

	for _, gr := range []map[string]any{
		{"subject_id": f.math, "value": 5, "grade_date": "2026-10-10"},
		{"subject_id": f.math, "value": 5, "grade_date": "2026-11-20"},
		{"subject_id": f.math, "value": 5, "grade_date": "2026-11-25"},
		{"subject_id": f.math, "value": 3, "grade_date": "2026-12-08", "school_coef": 2},
		{"subject_id": f.math, "value": 4, "grade_date": "2026-12-14"},
		{"subject_id": f.pe, "value": 5, "grade_date": "2026-12-14"},
	} {
		f.grade(t, gr)
	}
	child := "/api/children/" + itoa(f.child)

	var sum struct {
		Summary struct {
			Count    int `json:"count"`
			Subjects []struct {
				SubjectID    int64          `json:"subject_id"`
				Average      float64        `json:"average"`
				Distribution map[string]int `json:"distribution"`
			} `json:"subjects"`
		} `json:"summary"`
		Streaks struct{ Current, Record int } `json:"streaks"`
	}
	f.admin.must(200, "GET", child+"/analytics/summary", nil).decode(t, &sum)
	// math: (5+5+5+3×2+4)/6 = 4.17
	if sum.Summary.Count != 6 || sum.Summary.Subjects[0].Average != 4.17 || sum.Summary.Subjects[0].Distribution["3"] != 1 {
		t.Fatalf("summary: %+v", sum)
	}
	if sum.Streaks.Record != 3 || sum.Streaks.Current != 2 {
		t.Fatalf("streaks: %+v", sum.Streaks)
	}

	var fc struct {
		Range struct {
			PeriodID int64 `json:"period_id"`
		} `json:"range"`
		Subjects []struct {
			SubjectID   int64 `json:"subject_id"`
			Predicted   int   `json:"predicted"`
			FivesToNext *int  `json:"fives_to_next"`
		} `json:"subjects"`
	}
	f.admin.must(200, "GET", child+"/analytics/forecast", nil).decode(t, &fc)
	// Q2 math: (5+5+6+4)/5 = 4.0 → 4; fives to 4.5: (20+5n)/(5+n) ≥ 4.5 → n ≥ 5
	if fc.Range.PeriodID != q2.ID || fc.Subjects[0].Predicted != 4 || *fc.Subjects[0].FivesToNext != 5 {
		t.Fatalf("forecast: %+v", fc)
	}

	var cmp struct {
		Current  struct{ Subjects map[string]float64 } `json:"current"`
		Previous struct{ Subjects map[string]float64 } `json:"previous"`
	}
	f.admin.must(200, "GET", child+"/analytics/compare?kind=period", nil).decode(t, &cmp)
	if cmp.Previous.Subjects[itoa(f.math)] != 5 || cmp.Current.Subjects[itoa(f.math)] != 4 {
		t.Fatalf("compare: %+v", cmp)
	}

	var att struct {
		Subjects []struct {
			SubjectID int64 `json:"subject_id"`
			Dropped   bool  `json:"dropped"`
		} `json:"subjects"`
	}
	f.admin.must(200, "GET", child+"/analytics/attention", nil).decode(t, &att)
	// math: 11-19..12-02 avg 5, 12-03..12-16 avg (6+4)/3 = 3.33 → dropped
	if len(att.Subjects) != 1 || att.Subjects[0].SubjectID != f.math || !att.Subjects[0].Dropped {
		t.Fatalf("attention: %+v", att)
	}

	var bal struct {
		Points []struct {
			Remaining int64 `json:"remaining"`
		} `json:"points"`
	}
	f.admin.must(200, "GET", child+"/analytics/balance", nil).decode(t, &bal)
	if len(bal.Points) == 0 {
		t.Fatal("no balance points")
	}
	f.admin.must(200, "GET", child+"/analytics/trend?period_id="+itoa(q2.ID), nil)
	f.admin.must(200, "GET", child+"/analytics/compare?kind=year", nil)
	f.admin.must(200, "GET", child+"/analytics/compare?kind=month", nil)
}

func TestAnalyticsLedger(t *testing.T) {
	e := newEnv(t)
	f := e.family(t)
	f.grade(t, map[string]any{"subject_id": f.math, "work_type_id": f.test, "value": 5, "grade_date": "2026-10-05"}) // +300
	f.grade(t, map[string]any{"subject_id": f.math, "value": 2, "grade_date": "2026-12-14"})                         // -225
	f.admin.must(201, "POST", "/api/payouts", map[string]any{"child_id": f.child, "amount": 100, "payout_date": "2026-12-15"})
	var rep struct {
		Periods struct {
			Year struct{ Count, Plus, Minus, Paid, Balance int64 } `json:"year"`
		} `json:"periods"`
		Months []struct {
			Month                             string
			Count, Plus, Minus, Paid, Balance int64
		} `json:"months"`
	}
	path := "/api/children/" + itoa(f.child) + "/analytics/ledger"
	f.admin.must(200, "GET", path, nil).decode(t, &rep)
	y := rep.Periods.Year
	if y.Count != 2 || y.Plus != 300 || y.Minus != -225 || y.Paid != 100 || y.Balance != -25 {
		t.Fatalf("year: %+v", y)
	}
	// September..December, the future is not returned.
	if len(rep.Months) != 4 || rep.Months[1].Month != "2026-10" || rep.Months[1].Plus != 300 || rep.Months[1].Balance != 300 || rep.Months[3].Balance != -25 {
		t.Fatalf("months: %+v", rep.Months)
	}
	e.client().login("masha", "1234").must(403, "GET", path, nil)
}
