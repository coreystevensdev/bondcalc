// Package bond implements fixed-income calculations: yield to maturity,
// current yield, Macaulay duration, and modified duration.
package bond

import (
	"errors"
	"math"
)

// ErrInvalidInput is returned when caller-supplied values violate domain constraints.
var ErrInvalidInput = errors.New("invalid bond parameters")

// ErrDidNotConverge is returned when the yield solver runs out of iterations or
// a figure overflows.
var ErrDidNotConverge = errors.New("yield to maturity solver did not converge")

type Bond struct {
	// FaceValue is the par value paid at maturity (e.g. 1000.00).
	FaceValue float64
	// AnnualCouponRate is the stated coupon rate as a decimal (e.g. 0.05 = 5%).
	AnnualCouponRate float64
	// CouponsPerYear is the payment frequency (1=annual, 2=semi-annual, 4=quarterly).
	CouponsPerYear int
	// PeriodsRemaining is the total number of coupon periods left until maturity.
	PeriodsRemaining int
	// Price is the current market price.
	Price float64
}

type Result struct {
	CurrentYield     float64 `json:"current_yield"`
	YieldToMaturity  float64 `json:"yield_to_maturity"`
	MacaulayDuration float64 `json:"macaulay_duration_years"`
	ModifiedDuration float64 `json:"modified_duration_years"`
	CouponPayment    float64 `json:"coupon_payment"`
}

func (b Bond) validate() error {
	switch {
	case b.FaceValue <= 0:
		return ErrInvalidInput
	case b.AnnualCouponRate < 0 || b.AnnualCouponRate > 1:
		return ErrInvalidInput
	case b.CouponsPerYear <= 0:
		return ErrInvalidInput
	case b.PeriodsRemaining <= 0:
		return ErrInvalidInput
	case b.Price <= 0:
		return ErrInvalidInput
	}
	return nil
}

func (b Bond) couponPerPeriod() float64 {
	return b.FaceValue * b.AnnualCouponRate / float64(b.CouponsPerYear)
}

func (b Bond) CurrentYield() (float64, error) {
	if err := b.validate(); err != nil {
		return 0, err
	}
	return (b.FaceValue * b.AnnualCouponRate) / b.Price, nil
}

// solve finds the periodic yield r at which the discounted cash flows add up to
// the price. Newton-Raphson steps x = ln(1+r) against the log of the price, where
// the slope is minus the duration. Stepping r itself could land below -100%,
// where the price formula has roots that aren't yields.
//
// It returns x rather than r because near -100% a float64 can't hold r and still
// give 1+r back. The duration, in periods, is already known by then.
func (b Bond) solve() (x, periods float64, err error) {
	if err := b.validate(); err != nil {
		return 0, 0, err
	}

	// Start where the face value alone is worth the price. Coupons only add to
	// that, so the answer is never lower, and from below no step overshoots it.
	x = math.Log(b.FaceValue/b.Price) / float64(b.PeriodsRemaining)
	for range 50 {
		pv, duration := b.discounted(x)
		miss := math.Log(pv / b.Price)
		if math.Abs(miss) < 1e-12 {
			return x, duration, nil
		}
		x += miss / duration
	}
	// Only an overflow gets here, since NaN is never below the tolerance.
	return 0, 0, ErrDidNotConverge
}

func (b Bond) YieldToMaturity() (float64, error) {
	x, _, err := b.solve()
	if err != nil {
		return 0, err
	}
	return b.annualYield(x), nil
}

func (b Bond) annualYield(x float64) float64 {
	return math.Expm1(x) * float64(b.CouponsPerYear)
}

// discounted returns the present value of the cash flows at a periodic yield of
// e^x - 1, and their duration in periods.
func (b Bond) discounted(x float64) (pv, duration float64) {
	for t := 1; t <= b.PeriodsRemaining; t++ {
		cf := b.couponPerPeriod()
		if t == b.PeriodsRemaining {
			cf += b.FaceValue
		}
		v := cf * math.Exp(-x*float64(t))
		pv += v
		duration += float64(t) * v
	}
	return pv, duration / pv
}

// MacaulayDuration returns the weighted average time (in years) to receive
// the bond's cash flows, discounted at the yield to maturity.
func (b Bond) MacaulayDuration() (float64, error) {
	_, periods, err := b.solve()
	if err != nil {
		return 0, err
	}
	return periods / float64(b.CouponsPerYear), nil
}

// ModifiedDuration is Macaulay duration divided by (1 + periodic yield).
// It approximates the percentage price change for a 1% change in yield.
func (b Bond) ModifiedDuration() (float64, error) {
	x, periods, err := b.solve()
	if err != nil {
		return 0, err
	}
	return periods / float64(b.CouponsPerYear) * math.Exp(-x), nil
}

func Calculate(b Bond) (Result, error) {
	cy, err := b.CurrentYield()
	if err != nil {
		return Result{}, err
	}
	// One solve for all three figures that need the yield. Going through the
	// exported methods would solve it again for each.
	x, periods, err := b.solve()
	if err != nil {
		return Result{}, err
	}
	mac := periods / float64(b.CouponsPerYear)
	res := Result{
		CurrentYield:     round(cy, 6),
		YieldToMaturity:  round(b.annualYield(x), 6),
		MacaulayDuration: round(mac, 4),
		ModifiedDuration: round(mac*math.Exp(-x), 4),
		CouponPayment:    round(b.couponPerPeriod(), 4),
	}
	// JSON has no infinity, so one would reach the caller as an empty answer.
	for _, v := range []float64{res.CurrentYield, res.YieldToMaturity, res.ModifiedDuration, res.CouponPayment} {
		if math.IsInf(v, 0) {
			return Result{}, ErrDidNotConverge
		}
	}
	return res, nil
}

func round(v float64, places int) float64 {
	factor := math.Pow(10, float64(places))
	return math.Round(v*factor) / factor
}
