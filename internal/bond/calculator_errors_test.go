package bond

import (
	"errors"
	"math"
	"testing"
)

// Every refusal in this file was untested. The happy paths sat above 85% while
// not one of the eleven error returns had ever executed, and in a yield
// calculator answering when it should refuse is the failure that matters:
// a caller cannot tell a wrong number from a right one.

func valid() Bond {
	return Bond{FaceValue: 1000, AnnualCouponRate: 0.05, CouponsPerYear: 2, PeriodsRemaining: 20, Price: 950}
}

func TestValidateRejectsEveryOutOfDomainField(t *testing.T) {
	cases := map[string]func(*Bond){
		"zero face value":     func(b *Bond) { b.FaceValue = 0 },
		"negative face value": func(b *Bond) { b.FaceValue = -1000 },
		"negative coupon":     func(b *Bond) { b.AnnualCouponRate = -0.01 },
		"coupon above 100%":   func(b *Bond) { b.AnnualCouponRate = 1.5 },
		"zero frequency":      func(b *Bond) { b.CouponsPerYear = 0 },
		"negative frequency":  func(b *Bond) { b.CouponsPerYear = -2 },
		"zero periods":        func(b *Bond) { b.PeriodsRemaining = 0 },
		"negative periods":    func(b *Bond) { b.PeriodsRemaining = -4 },
		"zero price":          func(b *Bond) { b.Price = 0 },
		"negative price":      func(b *Bond) { b.Price = -950 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			b := valid()
			mutate(&b)
			// Every public entry point has to refuse, not just the first one a
			// caller happens to reach.
			if _, err := b.CurrentYield(); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("CurrentYield: want ErrInvalidInput, got %v", err)
			}
			if _, err := b.YieldToMaturity(); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("YieldToMaturity: want ErrInvalidInput, got %v", err)
			}
			if _, err := b.MacaulayDuration(); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("MacaulayDuration: want ErrInvalidInput, got %v", err)
			}
			if _, err := b.ModifiedDuration(); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("ModifiedDuration: want ErrInvalidInput, got %v", err)
			}
			if _, err := Calculate(b); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("Calculate: want ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestAnInvalidBondYieldsAZeroResultNotAPartialOne(t *testing.T) {
	b := valid()
	b.Price = 0

	got, err := Calculate(b)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
	// Returning a Result with CouponPayment filled in and the yields zero would
	// look like a bond that pays nothing rather than a request that was refused.
	if got != (Result{}) {
		t.Errorf("want the zero Result alongside the error, got %+v", got)
	}
}

// A price the cash flows cannot reach: the solver walks away from any root and
// exhausts its budget rather than reporting a yield nobody can earn.
var unreachablePrices = map[string]Bond{
	"price far below any discount": {FaceValue: 1000, AnnualCouponRate: 0.05, CouponsPerYear: 2, PeriodsRemaining: 20, Price: 1e-12},
	"price far above par":          {FaceValue: 1000, AnnualCouponRate: 0.05, CouponsPerYear: 2, PeriodsRemaining: 20, Price: 1e300},
	"face value dwarfing price":    {FaceValue: 1e300, AnnualCouponRate: 0.05, CouponsPerYear: 2, PeriodsRemaining: 40, Price: 1},
	"long dated high coupon":       {FaceValue: 1000, AnnualCouponRate: 0.99, CouponsPerYear: 12, PeriodsRemaining: 1200, Price: 1e-6},
}

func TestANonConvergentSolveRefusesRatherThanGuessing(t *testing.T) {
	for name, b := range unreachablePrices {
		t.Run(name, func(t *testing.T) {
			ytm, err := b.YieldToMaturity()
			if !errors.Is(err, ErrDidNotConverge) {
				t.Fatalf("want ErrDidNotConverge, got %v (ytm %v)", err, ytm)
			}
			if ytm != 0 {
				t.Errorf("want 0 alongside the error, got %v", ytm)
			}
			// The three callers each re-check, because a yield that does not
			// exist makes every figure derived from it meaningless.
			if _, err := b.MacaulayDuration(); !errors.Is(err, ErrDidNotConverge) {
				t.Errorf("MacaulayDuration: want ErrDidNotConverge, got %v", err)
			}
			if _, err := b.ModifiedDuration(); !errors.Is(err, ErrDidNotConverge) {
				t.Errorf("ModifiedDuration: want ErrDidNotConverge, got %v", err)
			}
			if _, err := Calculate(b); !errors.Is(err, ErrDidNotConverge) {
				t.Errorf("Calculate: want ErrDidNotConverge, got %v", err)
			}
		})
	}
}

func TestMacaulayRefusesAYieldThatDiscountsEveryFlowToNothing(t *testing.T) {
	b := valid()

	// An infinite yield drives every present value to zero, so the weighted
	// average has no denominator. Returning 0 would read as a bond whose cash
	// flows arrive immediately.
	got, err := b.macaulayAt(math.Inf(1))

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
	if got != 0 {
		t.Errorf("want 0 alongside the error, got %v", got)
	}
}

func TestASolveThatDivergesToNaNStopsImmediately(t *testing.T) {
	// A zero-coupon bond two thousand periods out, priced near the top of
	// float64. The Newton step overshoots, (1+r) goes negative, and raising it
	// to the 2000th power overflows, so the next step is NaN. Found by
	// searching the input space rather than reasoned at: 468 of 5,760
	// combinations reach this exit.
	b := Bond{FaceValue: 1, AnnualCouponRate: 0, CouponsPerYear: 1, PeriodsRemaining: 2000, Price: 4.4942328371557893e307}

	ytm, err := b.YieldToMaturity()

	// Bailing inside the loop rather than running out the remaining iterations
	// on arithmetic that cannot recover: every subsequent step on a NaN is
	// also NaN, so the budget would be spent to reach the same answer.
	if !errors.Is(err, ErrDidNotConverge) {
		t.Fatalf("want ErrDidNotConverge, got %v", err)
	}
	if ytm != 0 {
		t.Errorf("want 0 alongside the error, got %v", ytm)
	}
	if math.IsNaN(ytm) {
		t.Error("a NaN must not reach the caller as a yield")
	}
}

// Not covered, and deliberately: ModifiedDuration and Calculate each re-check
// the error from macaulayAt after YieldToMaturity already succeeded. A search
// over 5,760 input combinations found no bond where the solve converges and
// macaulayAt then fails, because the only way its denominator reaches zero is
// an infinite yield and the loop refuses a non-finite r before returning one.
// The passthroughs stay: they are what keeps Calculate honest if macaulayAt's
// contract ever widens, and a financial figure derived from a failed
// intermediate is worse than no figure.
