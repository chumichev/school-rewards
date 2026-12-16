package money

import "testing"

func TestSpecExamples(t *testing.T) {
	cases := []struct {
		name string
		in   Inputs
		want int64
	}{
		// ТЗ §3.3
		{"5 test math", Inputs{Base: 100, SchoolCoef: 1, SubjectWeight: 1.5, WorkTypeCoef: 2, PenaltyMultiplier: 1.5}, 300},
		{"2 current math", Inputs{Base: -100, SchoolCoef: 1, SubjectWeight: 1.5, WorkTypeCoef: 1, PenaltyMultiplier: 1.5}, -225},
		{"5 current PE coef 2", Inputs{Base: 100, SchoolCoef: 2, SubjectWeight: 0.5, WorkTypeCoef: 1, PenaltyMultiplier: 1.5}, 100},
		// ТЗ §12 q1: half away from zero
		{"3 PE", Inputs{Base: -50, SchoolCoef: 1, SubjectWeight: 0.5, WorkTypeCoef: 1, PenaltyMultiplier: 1.5}, -38},
		{"+37.5", Inputs{Base: 75, SchoolCoef: 1, SubjectWeight: 0.5, WorkTypeCoef: 1, PenaltyMultiplier: 1.5}, 38},
		// float traps: 0.1 × 3 etc. must stay exact
		{"exact decimals", Inputs{Base: 50, SchoolCoef: 0.3, SubjectWeight: 0.1, WorkTypeCoef: 1, PenaltyMultiplier: 1.5}, 2}, // 1.5 → 2
	}
	for _, c := range cases {
		got := Compute(c.in)
		if got.Amount != c.want {
			t.Errorf("%s: got %d (exact %s), want %d", c.name, got.Amount, got.Exact, c.want)
		}
	}
}

func TestPenaltyFlag(t *testing.T) {
	if b := Compute(Inputs{Base: 100, SchoolCoef: 1, SubjectWeight: 1, WorkTypeCoef: 1, PenaltyMultiplier: 1.5}); b.PenaltyApplied {
		t.Fatal("penalty must not apply to rewards")
	}
	if b := Compute(Inputs{Base: -50, SchoolCoef: 1, SubjectWeight: 1, WorkTypeCoef: 1, PenaltyMultiplier: 1.5}); !b.PenaltyApplied || b.Exact != "-75" {
		t.Fatalf("got %+v", b)
	}
}

func TestValidCoef(t *testing.T) {
	for _, f := range []float64{1, 0.5, 1.25, 0.001, 2} {
		if !ValidCoef(f) {
			t.Errorf("%v should be valid", f)
		}
	}
	for _, f := range []float64{0, -1, 0.0001, 1.2345} {
		if ValidCoef(f) {
			t.Errorf("%v should be invalid", f)
		}
	}
}
