package api

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/coreystevensdev/bondcalc/internal/bond"
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

// CalculateRequest is the JSON body for the calculate endpoint.
type CalculateRequest struct {
	FaceValue        float64 `json:"face_value"         binding:"gt=0"`
	AnnualCouponRate float64 `json:"annual_coupon_rate" binding:"min=0,max=1"`
	CouponsPerYear   int     `json:"coupons_per_year"   binding:"min=1,max=12"`
	PeriodsRemaining int     `json:"periods_remaining"  binding:"min=1,max=1200"`
	Price            float64 `json:"price"              binding:"gt=0"`
}

// go-playground hands back its struct path and tag name, so a bad price reads
// "Key: 'CalculateRequest.Price' Error:Field validation for 'Price' failed on
// the 'gt' tag". That is the library talking to the developer. Say the bound.
var fieldBounds = map[string]string{
	"FaceValue":        "Face value has to be greater than 0.",
	"AnnualCouponRate": "Annual coupon rate has to be between 0 and 100 percent.",
	"CouponsPerYear":   "Coupons per year has to be between 1 and 12.",
	"PeriodsRemaining": "Periods remaining has to be between 1 and 1200.",
	"Price":            "Price has to be greater than 0.",
}

func bindMessage(err error) string {
	var invalid []validator.FieldError
	if errors.As(err, new(validator.ValidationErrors)) {
		var ve validator.ValidationErrors
		errors.As(err, &ve)
		invalid = ve
	}
	if len(invalid) > 0 {
		if msg, ok := fieldBounds[invalid[0].Field()]; ok {
			return msg
		}
		return fmt.Sprintf("%s is out of range.", invalid[0].Field())
	}
	// Anything else is a malformed body: wrong JSON type, truncated payload.
	return "Every field needs to be a number."
}

func Calculate(c *gin.Context) {
	var req CalculateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "That request is too large."})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": bindMessage(err)})
		return
	}

	b := bond.Bond{
		FaceValue:        req.FaceValue,
		AnnualCouponRate: req.AnnualCouponRate,
		CouponsPerYear:   req.CouponsPerYear,
		PeriodsRemaining: req.PeriodsRemaining,
		Price:            req.Price,
	}

	result, err := bond.Calculate(b)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, result)
}

// Health is a liveness probe with no external dependencies.
func Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
