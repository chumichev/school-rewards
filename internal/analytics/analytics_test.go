package analytics

import (
	"encoding/json"
	"testing"
)

func g(date string, subj int64, v int, k float64) Grade {
	return Grade{Date: date, SubjectID: subj, Value: v, Coef: k, WorkTypeID: 1}
}

func TestWeightedAverageAndFinalsApart(t *testing.T) {
	gs := []Grade{g("2026-12-01", 1, 5, 2), g("2026-12-02", 1, 3, 1), {Date: "2026-12-20", SubjectID: 1, Value: 2, Coef: 1, IsFinal: true, WorkTypeID: 9}}
	s := Summarize(gs)
	// (5×2 + 3×1) / 3 = 4.33; the final grade is reported apart.
	if *s.Subjects[0].Average != 4.33 || s.Subjects[0].Count != 2 || len(s.Subjects[0].Finals) != 1 {
		t.Fatalf("%+v", s.Subjects[0])
	}
	if s.Distribution.Of(5) != 1 || s.Distribution.Of(3) != 1 || s.Distribution.Of(2) != 0 {
		t.Fatalf("distribution %+v", s.Distribution)
	}
	if len(s.ByWorkType) != 2 {
		t.Fatalf("by work type %+v", s.ByWorkType)
	}
	b, _ := json.Marshal(s.Distribution)
	if string(b) != `{"5":1,"4":0,"3":1,"2":0,"1":0,"pass":0,"fail":0}` {
		t.Fatalf("json %s", b)
	}
}

func TestForecast(t *testing.T) {
	th := Thresholds{4.5, 3.5, 2.5}
	// avg 4.0 → 4; to reach 4.5 with fives: (8+5n)/(2+n) ≥ 4.5 → n ≥ 2
	f := Forecast([]Grade{g("2026-12-01", 1, 4, 1), g("2026-12-02", 1, 4, 1)}, th)
	if *f[0].Predicted != 4 || *f[0].NextGrade != 5 || *f[0].FivesToNext != 2 {
		t.Fatalf("%+v", f[0])
	}
	// 4.5 already rounds to 5.
	f = Forecast([]Grade{g("2026-12-01", 1, 5, 1), g("2026-12-02", 1, 4, 1)}, th)
	if *f[0].Predicted != 5 || f[0].FivesToNext != nil {
		t.Fatalf("%+v", f[0])
	}
	if n := FivesNeeded(3, 1, 3.5); n != 1 {
		t.Fatalf("3 → 3.5 needs %d", n)
	}
}

func TestStreaks(t *testing.T) {
	gs := []Grade{g("2026-12-01", 1, 5, 1), g("2026-12-02", 1, 4, 1), g("2026-12-03", 2, 5, 1), g("2026-12-04", 1, 3, 1), g("2026-12-05", 1, 5, 1)}
	s := CountStreaks(gs)
	if s.Current != 1 || s.Record != 3 {
		t.Fatalf("%+v", s)
	}
}

func TestNeedsAttention(t *testing.T) {
	today := "2026-12-16"
	gs := []Grade{
		// subject 1: previous window avg 5, recent 4 → dropped by 1 > 0.3
		g("2026-11-25", 1, 5, 1), g("2026-12-10", 1, 4, 1),
		// subject 2: drop 0.25 only, but period avg 3.83 < 4
		g("2026-11-25", 2, 4, 1), g("2026-12-10", 2, 4, 1), g("2026-12-11", 2, 3, 1), g("2026-12-12", 2, 4, 1), g("2026-12-13", 2, 4, 1),
		// subject 3: only recent grades → can't be "dropped"; period avg fine
		g("2026-12-10", 3, 4, 1),
		// outside both windows and the period
		g("2026-11-10", 4, 2, 1),
	}
	period := gs[:8]
	a := NeedsAttention(gs, period, today, 0.3, 4.0)
	if len(a) != 2 || a[0].SubjectID != 1 || !a[0].Dropped || a[1].SubjectID != 2 || a[1].Dropped || !a[1].BelowLow {
		t.Fatalf("%+v", a)
	}
}

func TestTrendDropFlag(t *testing.T) {
	tr := Trend([]Grade{g("2026-12-01", 1, 5, 1), g("2026-12-08", 1, 4, 1), g("2026-12-09", 1, 4, 1), g("2026-12-15", 1, 4, 1)}, 0.3)
	w := tr[0].Weeks
	if len(w) != 3 || w[0].WeekStart != "2026-11-30" || !w[1].Dropped || w[2].Dropped {
		t.Fatalf("%+v", w)
	}
}

func TestPassFailOutOfAverages(t *testing.T) {
	gs := []Grade{g("2026-12-01", 1, 4, 1), g("2026-12-02", 1, Pass, 1), g("2026-12-03", 1, Fail, 1), g("2026-12-04", 2, Pass, 1)}
	s := Summarize(gs)
	if *s.Subjects[0].Average != 4 || s.Subjects[0].Count != 3 || s.Distribution.Pass != 2 || s.Distribution.Fail != 1 || *s.Average != 4 {
		t.Fatalf("%+v %+v", s.Subjects[0], s.Distribution)
	}
	if s.Subjects[1].Average != nil || s.Subjects[1].Count != 1 {
		t.Fatalf("pass-only subject: %+v", s.Subjects[1])
	}
	if f := Forecast(gs, Thresholds{4.5, 3.5, 2.5}); len(f) != 1 || *f[0].Average != 4 {
		t.Fatalf("forecast %+v", f)
	}
	if tr := Trend(gs, 0.3); len(tr) != 1 || tr[0].Weeks[0].Count != 1 {
		t.Fatalf("trend %+v", tr)
	}
	// зачёт keeps the streak, не зачёт breaks it: 4, зачёт | не зачёт, зачёт
	if st := CountStreaks(gs); st.Record != 2 || st.Current != 1 {
		t.Fatalf("streaks %+v", st)
	}
	if a := NeedsAttention([]Grade{g("2026-12-10", 1, Fail, 1)}, []Grade{g("2026-12-10", 1, Fail, 1)}, "2026-12-19", 0.3, 3.5); len(a) != 0 {
		t.Fatalf("не зачёт alone is not a low average: %+v", a)
	}
}
