package api

import (
	"testing"
	"time"
)

type fam struct {
	admin                 *client
	child                 int64
	math, pe              int64
	current, test, yearID int64
}

func (e *env) family(t *testing.T) *fam {
	f := &fam{admin: e.setupFamily()}
	var cat struct {
		Subjects []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"subjects"`
		WorkTypes []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"work_types"`
		Years []struct{ ID int64 } `json:"years"`
	}
	f.admin.must(200, "GET", "/api/catalog", nil).decode(t, &cat)
	for _, s := range cat.Subjects {
		switch s.Name {
		case "Математика":
			f.math = s.ID
		case "Физкультура":
			f.pe = s.ID
		}
	}
	for _, w := range cat.WorkTypes {
		switch w.Name {
		case "Текущая":
			f.current = w.ID
		case "Контрольная":
			f.test = w.ID
		}
	}
	f.yearID = cat.Years[0].ID
	var kids []struct{ ID int64 }
	f.admin.must(200, "GET", "/api/children", nil).decode(t, &kids)
	f.child = kids[0].ID
	return f
}

type gradeResp struct {
	ID            int64  `json:"id"`
	Amount        int64  `json:"amount"`
	Editable      bool   `json:"editable"`
	EditableUntil string `json:"editable_until"`
	YearID        int64  `json:"academic_year_id"`
}

func (f *fam) grade(t *testing.T, body map[string]any) gradeResp {
	t.Helper()
	body["child_id"] = f.child
	var g gradeResp
	f.admin.must(201, "POST", "/api/grades", body).decode(t, &g)
	return g
}

func TestSpecExamplesThroughAPI(t *testing.T) {
	e := newEnv(t)
	f := e.family(t)
	if g := f.grade(t, map[string]any{"subject_id": f.math, "work_type_id": f.test, "value": 5}); g.Amount != 300 {
		t.Errorf("5 test math = %d, want 300", g.Amount)
	}
	if g := f.grade(t, map[string]any{"subject_id": f.math, "value": 2}); g.Amount != -225 { // default work type = current
		t.Errorf("2 current math = %d, want -225", g.Amount)
	}
	if g := f.grade(t, map[string]any{"subject_id": f.pe, "work_type_id": f.current, "value": 5, "school_coef": 2}); g.Amount != 100 {
		t.Errorf("5 PE coef 2 = %d, want 100", g.Amount)
	}
	if g := f.grade(t, map[string]any{"subject_id": f.pe, "value": 3}); g.Amount != -38 {
		t.Errorf("3 PE = %d, want -38", g.Amount)
	}
	var prev struct {
		Amount int64 `json:"amount"`
	}
	f.admin.must(200, "POST", "/api/grades/preview", map[string]any{"child_id": f.child, "subject_id": f.math, "value": 4}).decode(t, &prev)
	if prev.Amount != 75 {
		t.Errorf("preview 4 math = %d, want 75", prev.Amount)
	}
}

func TestVersionsByGradeDateAndNoRetroactiveChange(t *testing.T) {
	e := newEnv(t)
	f := e.family(t)
	old := f.grade(t, map[string]any{"subject_id": f.math, "value": 5, "grade_date": "2026-12-10"})
	// Raise the math weight from 2026-12-12 and the 5-grade amount from 2026-12-14.
	f.admin.must(201, "POST", "/api/subjects/"+itoa(f.math)+"/weights", map[string]any{"effective_from": "2026-12-12", "value": 2})
	f.admin.must(201, "POST", "/api/scale-versions", map[string]any{"effective_from": "2026-12-14", "amount_5": 200, "amount_4": 50, "amount_3": -50, "amount_2": -100, "amount_1": -200, "penalty_multiplier": 1.5})

	var again gradeResp
	f.admin.must(200, "GET", "/api/grades/"+itoa(old.ID), nil).decode(t, &again)
	if again.Amount != 150 {
		t.Fatalf("existing accrual changed: %d", again.Amount)
	}
	if g := f.grade(t, map[string]any{"subject_id": f.math, "value": 5, "grade_date": "2026-12-11"}); g.Amount != 150 {
		t.Errorf("dated before both versions: %d, want 150", g.Amount)
	}
	if g := f.grade(t, map[string]any{"subject_id": f.math, "value": 5, "grade_date": "2026-12-13"}); g.Amount != 200 {
		t.Errorf("new weight only: %d, want 200", g.Amount)
	}
	if g := f.grade(t, map[string]any{"subject_id": f.math, "value": 5, "grade_date": "2026-12-15"}); g.Amount != 400 {
		t.Errorf("new weight and scale: %d, want 400", g.Amount)
	}
}

func TestEditWindowAndAudit(t *testing.T) {
	e := newEnv(t)
	f := e.family(t)
	// A grade from last month entered today is editable for 14 days from today.
	g := f.grade(t, map[string]any{"subject_id": f.math, "value": 4, "grade_date": "2026-11-20"})
	if !g.Editable || g.EditableUntil != "2026-12-29" {
		t.Fatalf("window: %+v", g)
	}
	e.advance(13 * 24 * time.Hour) // 14th day
	f.admin.must(200, "PUT", "/api/grades/"+itoa(g.ID), map[string]any{"subject_id": f.math, "value": 5, "grade_date": "2026-11-20"})
	e.advance(24 * time.Hour) // 15th day
	r := f.admin.do("PUT", "/api/grades/"+itoa(g.ID), map[string]any{"subject_id": f.math, "value": 3, "grade_date": "2026-11-20"})
	if r.Status != 423 || r.code() != "edit_window_closed" {
		t.Fatalf("15th day edit: %d %s", r.Status, r.Body)
	}
	if r := f.admin.do("DELETE", "/api/grades/"+itoa(g.ID), nil); r.Status != 423 {
		t.Fatalf("15th day delete: %d", r.Status)
	}
	var log []struct {
		Action string         `json:"action"`
		Before map[string]any `json:"before"`
		After  map[string]any `json:"after"`
	}
	f.admin.must(200, "GET", "/api/audit?entity=grade&child_id="+itoa(f.child), nil).decode(t, &log)
	if len(log) != 2 || log[0].Action != "update" || log[0].Before["value"] != 4.0 || log[0].After["value"] != 5.0 || log[0].After["amount"] != 150.0 {
		t.Fatalf("audit: %+v", log)
	}
}

func TestGradeValidation(t *testing.T) {
	e := newEnv(t)
	f := e.family(t)
	if r := f.admin.do("POST", "/api/grades", map[string]any{"child_id": f.child, "subject_id": f.math, "value": 5, "grade_date": "2026-08-20"}); r.code() != "no_school_year" {
		t.Fatalf("summer grade: %s", r.Body)
	}
	if r := f.admin.do("POST", "/api/grades", map[string]any{"child_id": f.child, "subject_id": f.math, "value": 5, "grade_date": "2026-12-17"}); r.code() != "future_date" {
		t.Fatalf("future grade: %s", r.Body)
	}
	if r := f.admin.do("POST", "/api/grades", map[string]any{"child_id": f.child, "subject_id": f.math, "value": 7}); r.code() != "bad_value" {
		t.Fatalf("value 7: %s", r.Body)
	}
	// Batches are atomic: one bad row, nothing saved.
	r := f.admin.do("POST", "/api/grades", map[string]any{"grades": []map[string]any{
		{"child_id": f.child, "subject_id": f.math, "value": 5},
		{"child_id": f.child, "subject_id": f.math, "value": 0},
	}})
	if r.Status != 400 {
		t.Fatalf("bad batch: %d", r.Status)
	}
	var page struct {
		Total int `json:"total"`
	}
	f.admin.must(200, "GET", "/api/children/"+itoa(f.child)+"/grades", nil).decode(t, &page)
	if page.Total != 0 {
		t.Fatalf("partial batch saved %d", page.Total)
	}
	f.admin.must(201, "POST", "/api/grades", map[string]any{"grades": []map[string]any{
		{"child_id": f.child, "subject_id": f.math, "value": 5},
		{"child_id": f.child, "subject_id": f.pe, "value": 4, "grade_date": "2026-12-15"},
	}})
	f.admin.must(200, "GET", "/api/children/"+itoa(f.child)+"/grades", nil).decode(t, &page)
	if page.Total != 2 {
		t.Fatalf("batch saved %d", page.Total)
	}
	// Children can't enter grades.
	child := e.client().login("masha", "1234")
	child.must(403, "POST", "/api/grades", map[string]any{"child_id": f.child, "subject_id": f.math, "value": 5})
}

func TestPayoutsAndYearlyBalance(t *testing.T) {
	e := newEnv(t)
	f := e.family(t)
	f.grade(t, map[string]any{"subject_id": f.math, "work_type_id": f.test, "value": 5}) // +300
	f.grade(t, map[string]any{"subject_id": f.math, "value": 2})                         // -225
	// Advance beyond the balance is accepted and drives it negative.
	f.admin.must(201, "POST", "/api/payouts", map[string]any{"child_id": f.child, "amount": 200, "comment": "перевод на карту"})
	var b struct {
		Rewards, Penalties, Accrued, Paid, Remaining int64
	}
	f.admin.must(200, "GET", "/api/children/"+itoa(f.child)+"/balance", nil).decode(t, &b)
	if b.Rewards != 300 || b.Penalties != -225 || b.Accrued != 75 || b.Paid != 200 || b.Remaining != -125 {
		t.Fatalf("balance: %+v", b)
	}
	child := e.client().login("masha", "1234")
	child.must(403, "POST", "/api/payouts", map[string]any{"child_id": f.child, "amount": 10})
	child.must(200, "GET", "/api/children/"+itoa(f.child)+"/payouts", nil)

	// Next school year starts from zero; a summer payout settles the year that just ended.
	f.admin.must(201, "POST", "/api/years", map[string]string{"name": "2027–2028", "start_date": "2027-09-01", "end_date": "2028-05-31"})
	e.advance(200 * 24 * time.Hour) // 2027-07-04; the session has expired meanwhile
	f.admin.login("pavel@example.com", "secret-pass")
	var p struct {
		YearID int64 `json:"academic_year_id"`
	}
	f.admin.must(201, "POST", "/api/payouts", map[string]any{"child_id": f.child, "amount": 25}).decode(t, &p)
	if p.YearID != f.yearID {
		t.Fatalf("summer payout went to year %d", p.YearID)
	}
	e.advance(70 * 24 * time.Hour) // 2027-09-12
	f.admin.login("pavel@example.com", "secret-pass")
	f.admin.must(200, "GET", "/api/children/"+itoa(f.child)+"/balance", nil).decode(t, &b)
	if b.Accrued != 0 || b.Paid != 0 || b.Remaining != 0 {
		t.Fatalf("new year balance should start at zero: %+v", b)
	}
	var all []struct {
		YearName  string `json:"year_name"`
		Remaining int64  `json:"remaining"`
	}
	f.admin.must(200, "GET", "/api/children/"+itoa(f.child)+"/balances", nil).decode(t, &all)
	if len(all) != 2 || all[1].Remaining != -150 {
		t.Fatalf("archive: %+v", all)
	}
}

func TestObserverSeesOnlyAssignedChild(t *testing.T) {
	e := newEnv(t)
	f := e.family(t)
	var petya struct{ ID int64 }
	f.admin.must(201, "POST", "/api/children", map[string]string{"name": "Петя", "login": "petya", "pin": "5678"}).decode(t, &petya)
	g := f.grade(t, map[string]any{"subject_id": f.math, "value": 5})
	var pg gradeResp
	f.admin.must(201, "POST", "/api/grades", map[string]any{"child_id": petya.ID, "subject_id": f.math, "value": 5}).decode(t, &pg)

	f.admin.must(200, "PUT", "/api/settings/smtp", map[string]any{"host": "smtp.example.com", "port": 587})
	f.admin.must(201, "POST", "/api/invites", map[string]any{"name": "Дед", "email": "ded@example.com", "role": "observer", "child_ids": []int64{f.child}})
	link := e.lastMailLink(t)
	obs := e.client()
	obs.signedIn(obs.must(201, "POST", "/api/invite-tokens/"+link[len(link)-43:], map[string]string{"password": "ded-password"}))
	obs.must(200, "GET", "/api/grades/"+itoa(g.ID), nil)
	obs.must(404, "GET", "/api/grades/"+itoa(pg.ID), nil)
	obs.must(404, "GET", "/api/children/"+itoa(petya.ID)+"/grades", nil)
	obs.must(404, "GET", "/api/children/"+itoa(petya.ID)+"/balance", nil)
	obs.must(403, "POST", "/api/payouts", map[string]any{"child_id": f.child, "amount": 1})
}

// «Зачёт» / «не зачёт» use their own scale amounts and the same multipliers as marks;
// «не зачёт» has a negative base, so the penalty multiplier applies.
func TestPassFailGrades(t *testing.T) {
	e := newEnv(t)
	f := e.family(t)
	if g := f.grade(t, map[string]any{"subject_id": f.math, "value": 6}); g.Amount != 75 { // 50 × 1.5 (math)
		t.Errorf("зачёт math = %d, want 75", g.Amount)
	}
	if g := f.grade(t, map[string]any{"subject_id": f.math, "value": -1}); g.Amount != -113 { // −50 × 1.5 × 1.5 = −112.5
		t.Errorf("не зачёт math = %d, want -113", g.Amount)
	}
	if g := f.grade(t, map[string]any{"subject_id": f.pe, "work_type_id": f.test, "value": 6}); g.Amount != 50 { // 50 × 0.5 × 2
		t.Errorf("зачёт PE test = %d, want 50", g.Amount)
	}
	for _, v := range []int{0, 7, -2} {
		r := f.admin.do("POST", "/api/grades", map[string]any{"child_id": f.child, "subject_id": f.math, "value": v})
		if r.Status != 400 || r.code() != "bad_value" {
			t.Errorf("value %d: %d %s", v, r.Status, r.Body)
		}
	}
	// A new scale version may set its own pass/fail amounts; omitted ones carry over.
	f.admin.must(201, "POST", "/api/scale-versions", map[string]any{"effective_from": "2026-12-10", "amount_5": 100, "amount_4": 50, "amount_3": -50, "amount_2": -100, "amount_1": -200, "amount_pass": 80, "penalty_multiplier": 1.5})
	var cat struct {
		Scale struct {
			Pass int64 `json:"amount_pass"`
			Fail int64 `json:"amount_fail"`
		} `json:"scale"`
	}
	f.admin.must(200, "GET", "/api/catalog", nil).decode(t, &cat)
	if cat.Scale.Pass != 80 || cat.Scale.Fail != -50 {
		t.Errorf("scale today: %+v", cat.Scale)
	}
	if g := f.grade(t, map[string]any{"subject_id": f.math, "value": 6}); g.Amount != 120 {
		t.Errorf("зачёт after new scale = %d, want 120", g.Amount)
	}
	// Filter by value works for the negative code too.
	var page struct {
		Total int `json:"total"`
	}
	f.admin.must(200, "GET", "/api/children/"+itoa(f.child)+"/grades?value=-1", nil).decode(t, &page)
	if page.Total != 1 {
		t.Errorf("filter не зачёт: %d", page.Total)
	}
}
