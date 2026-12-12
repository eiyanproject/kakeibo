package handlers

import (
	"net/http"
	"net/http/httptest"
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
