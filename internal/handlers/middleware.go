package handlers

import (
	"bytes"
	"log"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"kakeibo/internal/auth"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status >= 400 {
		r.body.Write(b)
	}
	return r.ResponseWriter.Write(b)
}

// withLogging logs every request's method, path, status, duration and the
// signed-in user's id (never the name), recovers from
// panics (returning a 500 instead of dropping the connection), and logs the response
// body for 5xx responses so errors show up in `journalctl -u kakeibo` instead of only
// ever being visible in the browser.
func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		ctx, userSlot := auth.WithLogSlot(r.Context())
		r = r.WithContext(ctx)
		defer func() {
			if err := recover(); err != nil {
				log.Printf("PANIC %s %s user=%d: %v\n%s", r.Method, r.URL.Path, *userSlot, err, debug.Stack())
				http.Error(rec, "internal server error", http.StatusInternalServerError)
			}
			dur := time.Since(start)
			// user=0 means not signed in. Only the id is logged, never the name.
			user := *userSlot
			if rec.status >= 400 {
				log.Printf("%s %s -> %d (%s) user=%d error=%q", r.Method, r.URL.Path, rec.status, dur, user, strings.TrimSpace(rec.body.String()))
			} else {
				log.Printf("%s %s -> %d (%s) user=%d", r.Method, r.URL.Path, rec.status, dur, user)
			}
		}()
		next.ServeHTTP(rec, r)
	})
}
