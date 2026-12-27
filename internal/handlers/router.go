package handlers

import (
	"io/fs"
	"net/http"

	"kakeibo/internal/auth"
	"kakeibo/internal/config"
	"kakeibo/internal/repo"
	"kakeibo/internal/web"
)

func NewRouter(store *repo.Store, cfg config.Config) http.Handler {
	mux := http.NewServeMux()
	h := &Handlers{Store: store, Cfg: cfg}

	mux.HandleFunc("GET /setup", h.SetupForm)
	mux.HandleFunc("POST /setup", h.SetupSubmit)
	mux.HandleFunc("GET /login", h.LoginForm)
	mux.HandleFunc("POST /login", h.LoginSubmit)
	mux.HandleFunc("POST /logout", h.Logout)

	// Service contract: unauthenticated, no user data.
	mux.HandleFunc("GET /healthz", h.Healthz)
	mux.HandleFunc("GET /readyz", h.Readyz)
	mux.HandleFunc("GET /metrics", h.Metrics)

	staticSub, _ := fs.Sub(web.StaticFS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticSub))))

	protected := http.NewServeMux()
	protected.HandleFunc("GET /{$}", h.Dashboard)

	protected.HandleFunc("POST /accounts", h.AccountCreate)
	protected.HandleFunc("GET /accounts/{id}", h.AccountDetail)
	protected.HandleFunc("POST /accounts/{id}/archive", h.AccountArchive)

	protected.HandleFunc("GET /transactions", h.TransactionsList)
	protected.HandleFunc("POST /transactions/{id}/category", h.TransactionUpdateCategory)
	protected.HandleFunc("POST /transactions/{id}/note", h.TransactionUpdateNote)

	protected.HandleFunc("GET /import", h.ImportForm)
	protected.HandleFunc("POST /import/preview", h.ImportPreview)
	protected.HandleFunc("POST /import/commit", h.ImportCommit)

	protected.HandleFunc("GET /categories", h.CategoriesList)
	protected.HandleFunc("GET /categories/{id}", h.CategoryDetail)
	protected.HandleFunc("POST /categories", h.CategoryCreate)
	protected.HandleFunc("POST /categories/{id}", h.CategoryUpdate)
	protected.HandleFunc("POST /categories/{id}/delete", h.CategoryDelete)

	protected.HandleFunc("GET /admin", h.Admin)
	protected.HandleFunc("POST /admin/credentials", h.AdminUpdateCredentials)
	protected.HandleFunc("POST /admin/users", h.AdminCreateUser)
	protected.HandleFunc("POST /admin/users/{id}/delete", h.AdminDeleteUser)
	protected.HandleFunc("GET /admin/rules", h.AdminRules)
	protected.HandleFunc("POST /admin/rules", h.RuleCreate)
	protected.HandleFunc("POST /admin/rules/{id}/delete", h.RuleDelete)

	mux.Handle("/", auth.RequireAuth(store)(protected))

	// CSRF: a POST (or any unsafe method) sent by another site is refused
	// with 403, judged by the browser's Sec-Fetch-Site / Origin headers.
	return withLogging(http.NewCrossOriginProtection().Handler(mux))
}
