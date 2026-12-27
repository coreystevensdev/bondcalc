package bond

import (
	"errors"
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

// Every positive price has a yield, but these are too large for a float64. The
// solver refuses rather than report wherever it had got to.
var overflowingYields = map[string]Bond{
	"price next to zero":      {FaceValue: 1000, AnnualCouponRate: 0.05, CouponsPerYear: 2, PeriodsRemaining: 20, Price: 1e-320},
	"face value dwarfs price": {FaceValue: 1e300, AnnualCouponRate: 0.05, CouponsPerYear: 2, PeriodsRemaining: 40, Price: 1e-300},
	"one payment, no coupon":  {FaceValue: 1e200, AnnualCouponRate: 0, CouponsPerYear: 1, PeriodsRemaining: 1, Price: 1e-200},
}

func TestANonConvergentSolveRefusesRatherThanGuessing(t *testing.T) {
	for name, b := range overflowingYields {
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

func TestAFigureTooLargeToReportIsRefused(t *testing.T) {
	b := valid()
	// The yield itself fits in a float64. Rounding it to six places doesn't.
	b.Price = 1e-302

	got, err := Calculate(b)

	if !errors.Is(err, ErrDidNotConverge) {
		t.Errorf("want ErrDidNotConverge, got %v", err)
	}
	if got != (Result{}) {
		t.Errorf("want the zero Result alongside the error, got %+v", got)
	}
}
