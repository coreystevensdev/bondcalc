package api_test

import (
	"image/png"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/coreystevensdev/bondcalc/internal/api"
)

// The deployed root used to 404, so the only link a README could offer a browser
// was /health, which renders as a line of JSON.
func TestIndexServesHTML(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	body := w.Body.String()
	for _, want := range []string{"<!doctype html", "bondcalc", "/api/v1/demo/calculate"} {
		if !strings.Contains(strings.ToLower(body), strings.ToLower(want)) {
			t.Errorf("body missing %q", want)
		}
	}

	image := regexp.MustCompile(`<meta property="og:image" content="https://bondcalc\.coreystevens\.dev(/[^"]+)">`).FindStringSubmatch(body)
	if image == nil {
		t.Fatal("a shared link has no picture without an absolute og:image")
	}
	w = httptest.NewRecorder()
	req, _ = http.NewRequest(http.MethodGet, image[1], nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", image[1], w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	size, err := png.DecodeConfig(w.Body)
	if err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if size.Width != 1200 || size.Height != 630 {
		t.Errorf("preview is %dx%d, want 1200x630", size.Width, size.Height)
	}
}

// The page posts to the demo route, so it has to name the same fields the
// handler binds. A rename on either side breaks the form silently otherwise.
func TestIndexNamesEveryRequestField(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/", nil)
	r.ServeHTTP(w, req)

	body := w.Body.String()
	for _, field := range []string{
		"face_value", "annual_coupon_rate", "coupons_per_year",
		"periods_remaining", "price",
	} {
		if !strings.Contains(body, field) {
			t.Errorf("page never mentions request field %q", field)
		}
	}
	for _, field := range []string{
		"current_yield", "yield_to_maturity",
		"macaulay_duration_years", "modified_duration_years", "coupon_payment",
	} {
		if !strings.Contains(body, field) {
			t.Errorf("page never reads response field %q", field)
		}
	}
}

// Serving the page must not put it behind the demo limiter, or a browser
// refresh spends the same 30/min budget the API calls need.
func TestIndexIsNotRateLimited(t *testing.T) {
	r := setupRouter()
	for i := 0; i < api.DemoRateLimit+5; i++ {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "203.0.113.9:1234"
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("GET / #%d = %d, want 200", i+1, w.Code)
		}
	}
}
