package bond_test

import (
	"math"
	"testing"

	"github.com/coreystevensdev/bondcalc/internal/bond"
)

// Standard 10-year, 5% annual coupon bond at par.
var parBond = bond.Bond{
	FaceValue:        1000,
	AnnualCouponRate: 0.05,
	CouponsPerYear:   2,
	PeriodsRemaining: 20,
	Price:            1000,
}

// Premium bond: 6% coupon, priced above par.
var premiumBond = bond.Bond{
	FaceValue:        1000,
	AnnualCouponRate: 0.06,
	CouponsPerYear:   2,
	PeriodsRemaining: 20,
	Price:            1100,
}

// Discount bond: 4% coupon, priced below par.
var discountBond = bond.Bond{
	FaceValue:        1000,
	AnnualCouponRate: 0.04,
	CouponsPerYear:   2,
	PeriodsRemaining: 20,
	Price:            900,
}

func approxEqual(a, b, tolerance float64) bool {
	return math.Abs(a-b) < tolerance
}

func TestCurrentYield_AtPar(t *testing.T) {
	cy, err := parBond.CurrentYield()
	if err != nil {
		t.Fatal(err)
	}
	if !approxEqual(cy, 0.05, 1e-6) {
		t.Errorf("current yield at par: want 0.05, got %f", cy)
	}
}

func TestCurrentYield_PremiumBond(t *testing.T) {
	cy, err := premiumBond.CurrentYield()
	if err != nil {
		t.Fatal(err)
	}
	// 6% coupon / 110 price = 5.4545...%
	if !approxEqual(cy, 0.054545, 1e-4) {
		t.Errorf("current yield (premium): want ~0.0545, got %f", cy)
	}
}

func TestYieldToMaturity_AtPar(t *testing.T) {
	ytm, err := parBond.YieldToMaturity()
	if err != nil {
		t.Fatal(err)
	}
	// Bond priced at par: YTM == coupon rate.
	if !approxEqual(ytm, 0.05, 1e-6) {
		t.Errorf("YTM at par: want 0.05, got %f", ytm)
	}
}

func TestYieldToMaturity_PremiumBond(t *testing.T) {
	ytm, err := premiumBond.YieldToMaturity()
	if err != nil {
		t.Fatal(err)
	}
	// Premium bond: YTM < coupon rate.
	if ytm >= 0.06 {
		t.Errorf("YTM of premium bond must be < coupon rate, got %f", ytm)
	}
}

func TestYieldToMaturity_DiscountBond(t *testing.T) {
	ytm, err := discountBond.YieldToMaturity()
	if err != nil {
		t.Fatal(err)
	}
	// Discount bond: YTM > coupon rate.
	if ytm <= 0.04 {
		t.Errorf("YTM of discount bond must be > coupon rate, got %f", ytm)
	}
}

func TestMacaulayDuration_AtPar(t *testing.T) {
	mac, err := parBond.MacaulayDuration()
	if err != nil {
		t.Fatal(err)
	}
	// 10-year semi-annual 5% at-par bond: Macaulay duration ~7.99 years.
	if !approxEqual(mac, 7.99, 0.05) {
		t.Errorf("Macaulay duration at par: want ~7.99, got %f", mac)
	}
}

func TestModifiedDuration_LessThanMacaulay(t *testing.T) {
	mac, err := parBond.MacaulayDuration()
	if err != nil {
		t.Fatal(err)
	}
	mod, err := parBond.ModifiedDuration()
	if err != nil {
		t.Fatal(err)
	}
	if mod >= mac {
		t.Errorf("modified duration (%f) must be < Macaulay duration (%f)", mod, mac)
	}
}

func TestCalculate_ReturnsAllMetrics(t *testing.T) {
	r, err := bond.Calculate(parBond)
	if err != nil {
		t.Fatal(err)
	}
	if r.CurrentYield == 0 {
		t.Error("CurrentYield should be non-zero")
	}
	if r.YieldToMaturity == 0 {
		t.Error("YieldToMaturity should be non-zero")
	}
	if r.MacaulayDuration == 0 {
		t.Error("MacaulayDuration should be non-zero")
	}
	if r.ModifiedDuration == 0 {
		t.Error("ModifiedDuration should be non-zero")
	}
	if r.CouponPayment != 25.0 {
		t.Errorf("CouponPayment: want 25.00, got %f", r.CouponPayment)
	}
}

func TestValidation_NegativeFaceValue(t *testing.T) {
	b := bond.Bond{FaceValue: -100, AnnualCouponRate: 0.05, CouponsPerYear: 2, PeriodsRemaining: 10, Price: 100}
	if _, err := b.YieldToMaturity(); err == nil {
		t.Error("expected error for negative face value")
	}
}

func TestValidation_ZeroPrice(t *testing.T) {
	b := bond.Bond{FaceValue: 1000, AnnualCouponRate: 0.05, CouponsPerYear: 2, PeriodsRemaining: 10, Price: 0}
	if _, err := b.YieldToMaturity(); err == nil {
		t.Error("expected error for zero price")
	}
}

func TestValidation_ZeroCouponsPerYear(t *testing.T) {
	b := bond.Bond{FaceValue: 1000, AnnualCouponRate: 0.05, CouponsPerYear: 0, PeriodsRemaining: 10, Price: 1000}
	if _, err := b.YieldToMaturity(); err == nil {
		t.Error("expected error for zero coupons per year")
	}
}

func TestValidation_NegativeCouponRate(t *testing.T) {
	b := bond.Bond{FaceValue: 1000, AnnualCouponRate: -0.05, CouponsPerYear: 2, PeriodsRemaining: 10, Price: 1000}
	if _, err := b.YieldToMaturity(); err == nil {
		t.Error("expected error for negative coupon rate")
	}
}

func TestYieldToMaturity_FiftyThousandPeriodDiscountBondStillConverges(t *testing.T) {
	// 50000 periods at a price of 1 against face 1000. Named for what it checks:
	// YieldToMaturity returns (float64, error) and reports no iteration count, so
	// nothing here can assert a margin under the iteration cap. It asserts
	// convergence without error, and a positive yield.
	b := bond.Bond{
		FaceValue:        1000,
		AnnualCouponRate: 0.05,
		CouponsPerYear:   2,
		PeriodsRemaining: 50000,
		Price:            1,
	}
	ytm, err := b.YieldToMaturity()
	if err != nil {
		t.Fatalf("expected convergence, got error: %v", err)
	}
	if ytm <= 0 {
		t.Errorf("expected a positive yield for a steep discount bond, got %f", ytm)
	}
}

func TestYieldToMaturity_ExtremeInputsStillSolve(t *testing.T) {
	cases := []struct {
		name string
		b    bond.Bond
		want float64
	}{
		{"price a hundred times what the bond pays out",
			bond.Bond{FaceValue: 1000, AnnualCouponRate: 0.001, CouponsPerYear: 1, PeriodsRemaining: 5, Price: 100000}, -0.601761927},
		{"one period, a billion in and a thousand back",
			bond.Bond{FaceValue: 1000, AnnualCouponRate: 0, CouponsPerYear: 1, PeriodsRemaining: 1, Price: 1e9}, 1000/1e9 - 1},
		{"1,200 coupons of 100% at 13 times face value",
			bond.Bond{FaceValue: 1000, AnnualCouponRate: 1, CouponsPerYear: 1, PeriodsRemaining: 1200, Price: 13000}, 1.0 / 13},
		{"a century of monthly 100% coupons at a million times face value",
			bond.Bond{FaceValue: 1000, AnnualCouponRate: 1, CouponsPerYear: 12, PeriodsRemaining: 1200, Price: 1e9}, -0.114875304719},
		{"price near the top of float64",
			bond.Bond{FaceValue: 1000, AnnualCouponRate: 0.05, CouponsPerYear: 2, PeriodsRemaining: 20, Price: 1e300}, -2},
		// At yields this high the first coupon is all that counts, so the yield is
		// a year of coupons over the price.
		{"price near zero",
			bond.Bond{FaceValue: 1000, AnnualCouponRate: 0.05, CouponsPerYear: 2, PeriodsRemaining: 20, Price: 1e-12}, 50 / 1e-12},
		{"long dated high coupon near zero",
			bond.Bond{FaceValue: 1000, AnnualCouponRate: 0.99, CouponsPerYear: 12, PeriodsRemaining: 1200, Price: 1e-6}, 990 / 1e-6},
		{"zero coupon priced near the top of float64",
			bond.Bond{FaceValue: 1, AnnualCouponRate: 0, CouponsPerYear: 1, PeriodsRemaining: 2000, Price: 4.4942328371557893e307}, math.Exp(-math.Log(4.4942328371557893e307)/2000) - 1},
	}

	for _, tc := range cases {
		ytm, err := tc.b.YieldToMaturity()
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
		} else if !approxEqual(ytm/tc.want, 1, 1e-6) {
			t.Errorf("%s: want %v, got %v", tc.name, tc.want, ytm)
		}
	}
}

// With one payment left the modified duration is price over face value. At a
// yield this close to -100% it only comes out if the solver's ln(1+r) is used
// directly, since 1+r can't be recovered from r.
func TestCalculate_DurationsAtAYieldNextToMinus100Percent(t *testing.T) {
	r, err := bond.Calculate(bond.Bond{FaceValue: 1000, AnnualCouponRate: 0, CouponsPerYear: 1, PeriodsRemaining: 1, Price: 1e30})
	if err != nil {
		t.Fatal(err)
	}
	if r.MacaulayDuration != 1 {
		t.Errorf("Macaulay duration: want 1, got %v", r.MacaulayDuration)
	}
	if !approxEqual(r.ModifiedDuration/1e27, 1, 1e-9) {
		t.Errorf("modified duration: want 1e27, got %v", r.ModifiedDuration)
	}
}

func TestYieldToMaturity_PriceFarAbovePar(t *testing.T) {
	// Newton's first step from the coupon rate used to land below -100% a period
	// here, where the price formula has roots that aren't yields. 20,000 came back
	// as -372% and 100,000 as an error. These values come from bisection.
	for price, want := range map[float64]float64{
		1500:   0, // exactly what the bond pays out
		20000:  -0.264040375,
		100000: -0.402105883,
	} {
		b := parBond
		b.Price = price
		ytm, err := b.YieldToMaturity()
		if err != nil {
			t.Errorf("price %v: %v", price, err)
		} else if !approxEqual(ytm, want, 1e-9) {
			t.Errorf("price %v: want %v, got %v", price, want, ytm)
		}
	}
}

func TestYieldToMaturity_DiscountsBackToThePrice(t *testing.T) {
	for _, rate := range []float64{0, 0.01, 0.05, 0.12, 1} {
		for _, perYear := range []int{1, 2, 12} {
			for _, years := range []int{1, 5, 30, 100} {
				for _, ratio := range []float64{0.01, 0.5, 1, 1.5, 2, 20, 1000} {
					b := bond.Bond{FaceValue: 1000, AnnualCouponRate: rate, CouponsPerYear: perYear, PeriodsRemaining: perYear * years, Price: 1000 * ratio}
					ytm, err := b.YieldToMaturity()
					if err != nil {
						t.Errorf("%+v: %v", b, err)
						continue
					}
					growth := 1 + ytm/float64(perYear)
					if growth <= 0 {
						t.Errorf("%+v: yield %v loses more than everything", b, ytm)
						continue
					}
					coupon := b.FaceValue * rate / float64(perYear)
					pv := b.FaceValue * math.Pow(growth, -float64(b.PeriodsRemaining))
					for period := 1; period <= b.PeriodsRemaining; period++ {
						pv += coupon * math.Pow(growth, -float64(period))
					}
					if !approxEqual(pv/b.Price, 1, 1e-9) {
						t.Errorf("%+v: yield %v discounts back to %v", b, ytm, pv)
					}
				}
			}
		}
	}
}

func TestZeroCoupon_YTM(t *testing.T) {
	// Zero-coupon bond: no periodic payments, all value at maturity.
	zc := bond.Bond{
		FaceValue:        1000,
		AnnualCouponRate: 0.0,
		CouponsPerYear:   1,
		PeriodsRemaining: 10,
		Price:            613.91, // PV of $1000 in 10 years at 5%
	}
	ytm, err := zc.YieldToMaturity()
	if err != nil {
		t.Fatal(err)
	}
	if !approxEqual(ytm, 0.05, 0.001) {
		t.Errorf("zero-coupon YTM: want ~0.05, got %f", ytm)
	}
}
