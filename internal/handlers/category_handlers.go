package handlers

import (
	"net/http"
	"strconv"

	"kakeibo/internal/repo"
	"kakeibo/internal/web"
)

func (h *Handlers) CategoriesList(w http.ResponseWriter, r *http.Request) {
	cats, err := h.Store.ListCategories(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	uncategorized, err := h.Store.UncategorizedID(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	web.Render(w, "categories.html", map[string]any{
		"Categories":      cats,
		"UncategorizedID": uncategorized,
	})
}

func (h *Handlers) CategoryDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	cat, err := h.Store.GetCategory(ctx, id)
	if err == repo.ErrNotFound {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	txns, err := h.Store.ListTransactions(ctx, repo.TransactionFilter{CategoryID: &id, Limit: 200})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// Spending net of refunds: purchases are stored negative, refunds positive.
	var totalMinor int64
	for _, t := range txns {
		totalMinor -= t.AmountMinor
	}
	web.Render(w, "category_detail.html", map[string]any{
		"Category":     cat,
		"TotalMinor":   totalMinor,
		"Transactions": txns,
	})
}

func (h *Handlers) CategoryCreate(w http.ResponseWriter, r *http.Request) {
	name := r.FormValue("name")
	kind := r.FormValue("kind")
	if kind == "" {
		kind = "expense"
	}
	if _, err := h.Store.CreateCategory(r.Context(), name, kind, nil); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/categories", http.StatusSeeOther)
}

// refuseUncategorized answers 400 and returns true when id is the built-in
// Uncategorized category. Imports file unmatched rows under it and the dashboard
// looks it up by name, so renaming or deleting it breaks both.
func (h *Handlers) refuseUncategorized(w http.ResponseWriter, r *http.Request, id int64) bool {
	uncategorized, err := h.Store.UncategorizedID(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return true
	}
	if id == uncategorized {
		http.Error(w, "Uncategorized is built in and cannot be renamed or deleted", http.StatusBadRequest)
		return true
	}
	return false
}

func (h *Handlers) CategoryUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if h.refuseUncategorized(w, r, id) {
		return
	}
	kind := r.FormValue("kind")
	if kind == "" {
		kind = "expense"
	}
	if err := h.Store.UpdateCategory(r.Context(), id, r.FormValue("name"), kind); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/categories", http.StatusSeeOther)
}

func (h *Handlers) CategoryDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if h.refuseUncategorized(w, r, id) {
		return
	}
	if err := h.Store.DeleteCategory(r.Context(), id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/categories", http.StatusSeeOther)
}

func (h *Handlers) AdminRules(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cats, err := h.Store.ListCategories(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rules, err := h.Store.ListRules(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	names := map[int64]string{}
	for _, c := range cats {
		names[c.ID] = c.Name
	}
	web.Render(w, "admin_rules.html", map[string]any{
		"Categories": cats,
		"Rules":      rules,
		"CatNames":   names,
	})
}

func (h *Handlers) RuleCreate(w http.ResponseWriter, r *http.Request) {
	catID, err := strconv.ParseInt(r.FormValue("category_id"), 10, 64)
	if err != nil {
		http.Error(w, "bad category", http.StatusBadRequest)
		return
	}
	priority, _ := strconv.Atoi(r.FormValue("priority"))
	if _, err := h.Store.CreateRule(r.Context(), catID, r.FormValue("match_text"), priority); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/rules", http.StatusSeeOther)
}

func (h *Handlers) RuleDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := h.Store.DeleteRule(r.Context(), id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/rules", http.StatusSeeOther)
}
