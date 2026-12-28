package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coreystevensdev/bondcalc/internal/api"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "test-secret-key-at-least-32-chars!!"

func setupRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	os.Setenv("JWT_SECRET", testSecret)
	r := gin.New()
	api.Register(r)
	return r
}

func makeToken(t *testing.T) string {
	t.Helper()
	claims := jwt.MapClaims{"sub": "test-user", "exp": time.Now().Add(time.Hour).Unix()}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return tok
}

func TestHealthReturns200(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/health", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestCalculateNoAuthHeader401(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/calculate", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestCalculateInvalidToken401(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/calculate", nil)
	req.Header.Set("Authorization", "Bearer not-a-valid-jwt")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestCalculateMissingBody400(t *testing.T) {
	r := setupRouter()
	tok := makeToken(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/calculate", bytes.NewBufferString(`{}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestCalculateNonConvergentInput422(t *testing.T) {
	r := setupRouter()
	tok := makeToken(t)

	// Inside every bound, but at a price this close to zero the yield is too
	// large for a float64.
	body := map[string]any{
		"face_value":         1000.0,
		"annual_coupon_rate": 0.05,
		"coupons_per_year":   2,
		"periods_remaining":  20,
		"price":              1e-320,
	}
	b, _ := json.Marshal(body)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/calculate", bytes.NewBuffer(b))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d body=%s", w.Code, w.Body.String())
	}
}

// Gin sends the 200 before it encodes the body, so a NaN or an infinity in the
// result reaches the caller as a success with nothing in it.
func TestExtremePricesNeverGetAnEmptyAnswer(t *testing.T) {
	r := setupRouter()
	tok := makeToken(t)

	for _, periods := range []int{1, 20, 1200} {
		for exp := -320; exp <= 308; exp += 4 {
			body := fmt.Sprintf(`{"face_value":1000,"annual_coupon_rate":0.05,"coupons_per_year":12,"periods_remaining":%d,"price":1e%d}`, periods, exp)
			w := httptest.NewRecorder()
			req, _ := http.NewRequest(http.MethodPost, "/api/v1/calculate", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+tok)
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(w, req)

			if w.Code != http.StatusOK && w.Code != http.StatusUnprocessableEntity {
				t.Errorf("price 1e%d over %d periods: unexpected status %d", exp, periods, w.Code)
			}
			if !json.Valid(w.Body.Bytes()) {
				t.Errorf("price 1e%d over %d periods: status %d with body %q", exp, periods, w.Code, w.Body.String())
			}
		}
	}
}

func TestCalculateValidRequest200(t *testing.T) {
	r := setupRouter()
	tok := makeToken(t)

	body := map[string]any{
		"face_value":         1000.0,
		"annual_coupon_rate": 0.05,
		"coupons_per_year":   2,
		"periods_remaining":  10,
		"price":              980.0,
	}
	b, _ := json.Marshal(body)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/calculate", bytes.NewBuffer(b))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	if w.Body.Len() == 0 {
		t.Fatal("expected non-empty response body")
	}
}

// The 400 body used to be go-playground's struct path, which names the Go type
// and the tag: "Key: 'CalculateRequest.Price' Error:Field validation for
// 'Price' failed on the 'required' tag". Two things were wrong with that. It is
// the library talking to the developer, and 'required' was a lie: 0 is
// float64's zero value, so a user who did type a number was told the field was
// missing.
func TestBadInputSaysWhichBoundAndWhy(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"zero price", `{"face_value":1000,"annual_coupon_rate":0.05,"coupons_per_year":2,"periods_remaining":20,"price":0}`,
			"Price has to be greater than 0."},
		{"rate above 100 percent", `{"face_value":1000,"annual_coupon_rate":5,"coupons_per_year":2,"periods_remaining":20,"price":950}`,
			"Annual coupon rate has to be between 0 and 100 percent."},
		{"too many coupons", `{"face_value":1000,"annual_coupon_rate":0.05,"coupons_per_year":99,"periods_remaining":20,"price":950}`,
			"Coupons per year has to be between 1 and 12."},
		{"zero face value", `{"face_value":0,"annual_coupon_rate":0.05,"coupons_per_year":2,"periods_remaining":20,"price":950}`,
			"Face value has to be greater than 0."},
		{"no periods left", `{"face_value":1000,"annual_coupon_rate":0.05,"coupons_per_year":2,"periods_remaining":0,"price":950}`,
			"Periods remaining has to be between 1 and 1200."},
		{"more than a century of monthly coupons", `{"face_value":1000,"annual_coupon_rate":0.05,"coupons_per_year":12,"periods_remaining":1201,"price":950}`,
			"Periods remaining has to be between 1 and 1200."},
		{"price is not a number", `{"face_value":1000,"annual_coupon_rate":0.05,"coupons_per_year":2,"periods_remaining":20,"price":"abc"}`,
			"Every field needs to be a number."},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := setupRouter()
			tok := makeToken(t)

			w := httptest.NewRecorder()
			req, _ := http.NewRequest(http.MethodPost, "/api/v1/calculate", bytes.NewBufferString(tc.body))
			req.Header.Set("Authorization", "Bearer "+tok)
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(w, req)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
			}
			var got struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if got.Error != tc.want {
				t.Errorf("message\n got: %q\nwant: %q", got.Error, tc.want)
			}
			if strings.Contains(got.Error, "CalculateRequest") || strings.Contains(got.Error, "tag") {
				t.Errorf("validator internals leaked to the caller: %q", got.Error)
			}
		})
	}
}

func TestCalculate_SaysWhenTheRequestIsTooLarge(t *testing.T) {
	body := `{"face_value": 1000` + strings.Repeat(" ", 2000) + `}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/demo/calculate", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	http.MaxBytesHandler(setupRouter(), 1000).ServeHTTP(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413", w.Code)
	}
	if !strings.Contains(w.Body.String(), "That request is too large.") {
		t.Errorf("body = %s", w.Body.String())
	}
}
