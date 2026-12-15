package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"kakeibo/internal/config"
	"kakeibo/internal/repo"
	"kakeibo/internal/testdb"
)

// A refund (negative in the statement, positive once stored) lowers spending:
// the month total, the category slice, the 12-month series and the category
// page all show purchases minus refunds.
func TestRefundsReduceSpending(t *testing.T) {
	store := repo.New(testdb.Open(t))
	h := &Handlers{Store: store, Cfg: config.Config{}}
	ctx := context.Background()
	accountID, err := store.CreateAccount(ctx, repo.Account{Name: "Card", AccountType: "credit", Currency: "JPY"})
	if err != nil {
		t.Fatal(err)
	}
	commitCSV(t, h, accountID, "Date,Merchant,Amount\n2026/06/04,Shop,1000\n2026/06/10,Shop,-300\n")

	uncategorized, err := store.UncategorizedID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	from, to := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)

	cats, err := store.SpendByCategory(ctx, from, to, uncategorized, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 1 || cats[0].TotalMinor != 70000 {
		t.Errorf("SpendByCategory: got %+v, want one category at 70000 (¥700)", cats)
	}

	months, err := store.SpendByMonth(ctx, from, to, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(months) != 1 || months[0].TotalMinor != 70000 {
		t.Errorf("SpendByMonth: got %+v, want one month at 70000 (¥700)", months)
	}

	rec := httptest.NewRecorder()
	h.Dashboard(rec, httptest.NewRequest(http.MethodGet, "/?month=2026-06", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("dashboard: got %d", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "<h3>¥700</h3>") {
		t.Errorf("dashboard month total is not ¥700")
	}

	idStr := strconv.FormatInt(uncategorized, 10)
	req := httptest.NewRequest(http.MethodGet, "/categories/"+idStr, nil)
	req.SetPathValue("id", idStr)
	rec = httptest.NewRecorder()
	h.CategoryDetail(rec, req)
	if !strings.Contains(rec.Body.String(), "<h3>¥700</h3>") {
		t.Errorf("category page total is not ¥700")
	}
}

// A category whose only row in the month is a refund nets below zero. It
// still lowers the month total, but a pie chart cannot draw a negative slice,
// so it is left out of the chart.
func TestRefundOnlyCategoryLowersTotalButHasNoSlice(t *testing.T) {
	store := repo.New(testdb.Open(t))
	h := &Handlers{Store: store, Cfg: config.Config{}}
	ctx := context.Background()
	accountID, err := store.CreateAccount(ctx, repo.Account{Name: "Card", AccountType: "credit", Currency: "JPY"})
	if err != nil {
		t.Fatal(err)
	}
	health, err := store.CreateCategory(ctx, "Pharmacy", "expense", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateRule(ctx, health, "Pharmacy", 0); err != nil {
		t.Fatal(err)
	}
	commitCSV(t, h, accountID, "Date,Merchant,Amount\n2026/06/04,Shop,1000\n2026/06/10,Pharmacy,-200\n")

	rec := httptest.NewRecorder()
	h.Dashboard(rec, httptest.NewRequest(http.MethodGet, "/?month=2026-06", nil))
	body := rec.Body.String()
	if !strings.Contains(body, "<h3>¥800</h3>") {
		t.Errorf("dashboard month total is not ¥800")
	}
	if strings.Contains(body, `"Pharmacy"`) {
		t.Errorf("refund-only category drawn as a pie slice")
	}
}
