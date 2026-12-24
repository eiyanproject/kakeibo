package auth

import (
	"context"
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"

	"kakeibo/internal/repo"
)

const sessionCookieName = "kakeibo_session"
const sessionTTL = 30 * 24 * time.Hour

type ctxKey string

const userCtxKey ctxKey = "user"

func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

func SessionTTL() time.Duration { return sessionTTL }

func CookieName() string { return sessionCookieName }

func SetSessionCookie(w http.ResponseWriter, sess *repo.Session, secure bool) {
	// Accepted (Semgrep): Secure follows SESSION_SECURE (true when served over
	// HTTPS); on plain-HTTP LAN access an always-Secure cookie would be dropped.
	// nosemgrep: go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sess.ID,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  sess.ExpiresAt,
	})
}

func ClearSessionCookie(w http.ResponseWriter, secure bool) {
	// Accepted (Semgrep): Secure follows SESSION_SECURE (true when served over
	// HTTPS); on plain-HTTP LAN access an always-Secure cookie would be dropped.
	// nosemgrep: go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})
}

func WithUser(ctx context.Context, u *repo.User) context.Context {
	return context.WithValue(ctx, userCtxKey, u)
}

type logSlotKey struct{}

// WithLogSlot returns a context carrying a slot that RequireAuth fills with the
// signed-in user's id. The request logger sits outside RequireAuth, so it
// cannot see the user in the request's own context; it reads the slot instead.
func WithLogSlot(ctx context.Context) (context.Context, *int64) {
	slot := new(int64)
	return context.WithValue(ctx, logSlotKey{}, slot), slot
}

// NoteUser records the signed-in user's id in the request's log slot, if any.
func NoteUser(ctx context.Context, id int64) {
	if slot, ok := ctx.Value(logSlotKey{}).(*int64); ok {
		*slot = id
	}
}

func UserFromContext(ctx context.Context) *repo.User {
	u, _ := ctx.Value(userCtxKey).(*repo.User)
	return u
}

// RequireAuth wraps handlers requiring a logged-in user, redirecting to /login (or /setup on first run) otherwise.
func RequireAuth(store *repo.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(sessionCookieName)
			if err != nil {
				redirectToLoginOrSetup(w, r, store)
				return
			}
			sess, err := store.GetSession(r.Context(), cookie.Value)
			if err != nil {
				redirectToLoginOrSetup(w, r, store)
				return
			}
			user, err := store.GetUserByID(r.Context(), sess.UserID)
			if err != nil {
				redirectToLoginOrSetup(w, r, store)
				return
			}
			NoteUser(r.Context(), user.ID)
			next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), user)))
		})
	}
}

func redirectToLoginOrSetup(w http.ResponseWriter, r *http.Request, store *repo.Store) {
	n, err := store.UserCount(r.Context())
	if err == nil && n == 0 {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
