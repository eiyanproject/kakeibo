package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kakeibo/internal/config"
)

// A form POST from another site is refused before any handler runs (CSRF).
func TestRouterRefusesCrossSitePost(t *testing.T) {
	r := NewRouter(nil, config.Config{})
	for _, path := range []string{"/login", "/logout", "/accounts", "/admin/users"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("POST %s from another site: got %d, want 403", path, rec.Code)
		}
	}
}

// Loading from another site (a link, an embedded file) still works.
func TestRouterAllowsCrossSiteGet(t *testing.T) {
	r := NewRouter(nil, config.Config{})
	req := httptest.NewRequest(http.MethodGet, "/static/css/app.css", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("GET /static/css/app.css from another site: got %d, want 200", rec.Code)
	}
}

// The app's own forms (same site) still go through: logout redirects.
func TestRouterAllowsSameSitePost(t *testing.T) {
	r := NewRouter(nil, config.Config{})
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Errorf("POST /logout from the same site: got %d, want 303", rec.Code)
	}
}

// /healthz answers 200 without the database or a login.
func TestHealthzIsOpenAndUp(t *testing.T) {
	r := NewRouter(nil, config.Config{})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("GET /healthz: got %d, want 200", rec.Code)
	}
}

// /readyz is 503 when the database cannot be reached (here: no store).
func TestReadyzFailsWithoutDatabase(t *testing.T) {
	r := NewRouter(nil, config.Config{})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("GET /readyz without a database: got %d, want 503", rec.Code)
	}
}

// /metrics needs no login and carries build info and the request series,
// labelled by route pattern, not by raw path.
func TestMetricsExposesBuildInfoAndRED(t *testing.T) {
	r := NewRouter(nil, config.Config{})
	for _, p := range []string{"/healthz", "/healthz"} {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, p, nil))
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics: got %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"kakeibo_build_info{",
		`kakeibo_http_requests_total{route="/healthz",method="GET",code="200"}`,
		"kakeibo_http_request_duration_seconds_count{route=\"/healthz\"}",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics is missing %q", want)
		}
	}
}
