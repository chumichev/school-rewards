// Package money computes the accrual for a grade.
//
//	amount = base(grade) × school coef × subject weight × work-type coef × (penalty multiplier if base < 0)
//
// Multipliers are decimals entered by people (1.5, 0.5, 2), so the math is exact
// (big.Rat on their shortest decimal form) and the result is rounded to an integer,
// half away from zero (spec §12 q1): −37.5 → −38, +37.5 → +38.
package money

import (
	"fmt"
	"math/big"
	"strconv"
)

// Inputs are the values in force on the grade date.
type Inputs struct {
	Base              int64   `json:"base"`
	SchoolCoef        float64 `json:"school_coef"`
	SubjectWeight     float64 `json:"subject_weight"`
	WorkTypeCoef      float64 `json:"work_type_coef"`
	PenaltyMultiplier float64 `json:"penalty_multiplier"`
}

// Breakdown is stored next to the amount so the grade card can explain the sum.
type Breakdown struct {
	Inputs
	PenaltyApplied bool   `json:"penalty_applied"`
	Exact          string `json:"exact"` // unrounded value, e.g. "-37.5"
	Amount         int64  `json:"amount"`
	ScaleVersionID int64  `json:"scale_version_id"`
	WeightVersion  int64  `json:"subject_weight_version_id"`
	WorkTypeVer    int64  `json:"work_type_coef_version_id"`
}

func rat(f float64) *big.Rat {
	r, ok := new(big.Rat).SetString(strconv.FormatFloat(f, 'f', -1, 64))
	if !ok {
		panic(fmt.Sprintf("money: bad decimal %v", f))
	}
	return r
}

// Compute returns the rounded amount and its breakdown.
func Compute(in Inputs) Breakdown {
	r := new(big.Rat).SetInt64(in.Base)
	r.Mul(r, rat(in.SchoolCoef))
	r.Mul(r, rat(in.SubjectWeight))
	r.Mul(r, rat(in.WorkTypeCoef))
	penalty := in.Base < 0
	if penalty {
		r.Mul(r, rat(in.PenaltyMultiplier))
	}
	return Breakdown{
		Inputs:         in,
		PenaltyApplied: penalty,
		Exact:          trimRat(r),
		Amount:         RoundHalfAwayFromZero(r),
	}
}

// RoundHalfAwayFromZero rounds a rational to the nearest integer, ties away from zero.
func RoundHalfAwayFromZero(r *big.Rat) int64 {
	neg := r.Sign() < 0
	a := new(big.Rat).Abs(r)
	// floor(a + 1/2)
	a.Add(a, big.NewRat(1, 2))
	q := new(big.Int).Quo(a.Num(), a.Denom())
	v := q.Int64()
	if neg {
		return -v
	}
	return v
}

func trimRat(r *big.Rat) string {
	s := r.FloatString(6)
	for len(s) > 0 && s[len(s)-1] == '0' {
		s = s[:len(s)-1]
	}
	if len(s) > 0 && s[len(s)-1] == '.' {
		s = s[:len(s)-1]
	}
	return s
}

// ValidCoef reports whether a coefficient is positive with at most 3 decimal places.
func ValidCoef(f float64) bool {
	if !(f > 0) || f > 1000 {
		return false
	}
	r := rat(f)
	r.Mul(r, big.NewRat(1000, 1))
	return r.IsInt()
}
