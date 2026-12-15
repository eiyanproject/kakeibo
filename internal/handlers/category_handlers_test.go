package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"kakeibo/internal/config"
	"kakeibo/internal/repo"
	"kakeibo/internal/testdb"
)

func postForm(path string, form url.Values) *http.Request {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

// Uncategorized is where imports put unmatched rows and what the dashboard
// groups them under: renaming or deleting it used to make the dashboard 500.
func TestUncategorizedCannotBeRenamedOrDeleted(t *testing.T) {
	store := repo.New(testdb.Open(t))
	h := &Handlers{Store: store, Cfg: config.Config{}}
	ctx := context.Background()
	id, err := store.UncategorizedID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	idStr := strconv.FormatInt(id, 10)

	req := postForm("/categories/"+idStr, url.Values{"name": {"Misc"}, "kind": {"expense"}})
	req.SetPathValue("id", idStr)
	rec := httptest.NewRecorder()
	h.CategoryUpdate(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("rename Uncategorized: got %d, want 400", rec.Code)
	}

	req = postForm("/categories/"+idStr+"/delete", nil)
	req.SetPathValue("id", idStr)
	rec = httptest.NewRecorder()
	h.CategoryDelete(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("delete Uncategorized: got %d, want 400", rec.Code)
	}

	if got, err := store.UncategorizedID(ctx); err != nil || got != id {
		t.Fatalf("Uncategorized lookup after the attempts: id %d, err %v; want id %d", got, err, id)
	}

	// The categories page offers no rename or delete for it.
	rec = httptest.NewRecorder()
	h.CategoriesList(rec, httptest.NewRequest(http.MethodGet, "/categories", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("categories page: got %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); strings.Contains(body, `action="/categories/`+idStr+`"`) ||
		strings.Contains(body, `action="/categories/`+idStr+`/delete"`) {
		t.Error("categories page still shows rename/delete forms for Uncategorized")
	}

	// The dashboard still renders.
	rec = httptest.NewRecorder()
	h.Dashboard(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("dashboard: got %d, want 200", rec.Code)
	}
}

// Other categories can still be renamed and deleted.
func TestOtherCategoriesCanBeRenamedAndDeleted(t *testing.T) {
	store := repo.New(testdb.Open(t))
	h := &Handlers{Store: store, Cfg: config.Config{}}
	ctx := context.Background()
	id, err := store.CreateCategory(ctx, "Books", "expense", nil)
	if err != nil {
		t.Fatal(err)
	}
	idStr := strconv.FormatInt(id, 10)

	req := postForm("/categories/"+idStr, url.Values{"name": {"Reading"}, "kind": {"expense"}})
	req.SetPathValue("id", idStr)
	rec := httptest.NewRecorder()
	h.CategoryUpdate(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("rename: got %d, want 303", rec.Code)
	}
	if c, err := store.GetCategory(ctx, id); err != nil || c.Name != "Reading" {
		t.Fatalf("after rename: %+v, %v", c, err)
	}

	req = postForm("/categories/"+idStr+"/delete", nil)
	req.SetPathValue("id", idStr)
	rec = httptest.NewRecorder()
	h.CategoryDelete(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("delete: got %d, want 303", rec.Code)
	}
	if _, err := store.GetCategory(ctx, id); err != repo.ErrNotFound {
		t.Fatalf("after delete: err %v, want ErrNotFound", err)
	}
}
