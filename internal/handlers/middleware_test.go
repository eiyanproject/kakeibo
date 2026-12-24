package handlers

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"kakeibo/internal/auth"
)

func captureLog(t *testing.T, h http.Handler, target string) string {
	t.Helper()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, target, nil))
	return buf.String()
}

// A signed-in request's log line carries the user's id (and only the id).
func TestLoggingIncludesUserID(t *testing.T) {
	h := withLogging(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth.NoteUser(r.Context(), 42)
	}))
	out := captureLog(t, h, "/transactions")
	if !strings.Contains(out, "GET /transactions -> 200") || !strings.Contains(out, "user=42") {
		t.Errorf("log line missing user id: %q", out)
	}
}

// Not signed in: user=0. Error and panic lines carry the user too.
func TestLoggingAnonymousErrorAndPanic(t *testing.T) {
	out := captureLog(t, withLogging(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusForbidden)
	})), "/x")
	if !strings.Contains(out, "user=0") || !strings.Contains(out, "403") {
		t.Errorf("anonymous error line: %q", out)
	}
	out = captureLog(t, withLogging(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth.NoteUser(r.Context(), 7)
		panic("boom")
	})), "/x")
	if !strings.Contains(out, "PANIC GET /x user=7") {
		t.Errorf("panic line: %q", out)
	}
}
