package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"testing"

	"kakeibo/internal/config"
	"kakeibo/internal/repo"
	"kakeibo/internal/testdb"
)

// commitCSV writes csv as an upload and commits it to the account, as the
// import page does after the preview.
func commitCSV(t *testing.T, h *Handlers, accountID int64, csv string) *httptest.ResponseRecorder {
	t.Helper()
	token := randomToken()
	if err := os.WriteFile(tempUploadPath(token), []byte(csv), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(tempUploadPath(token)) })
	req := postForm("/import/commit", url.Values{
		"account_id": {strconv.FormatInt(accountID, 10)},
		"token":      {token},
		"filename":   {"statement.csv"},
		"date_col":   {"Date"},
		"desc_col":   {"Merchant"},
		"amount_col": {"Amount"},
		"has_header": {"on"},
	})
	rec := httptest.NewRecorder()
	h.ImportCommit(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("commit: got %d: %s", rec.Code, rec.Body.String())
	}
	return rec
}

func countTxns(t *testing.T, store *repo.Store, accountID int64) int {
	t.Helper()
	txns, err := store.ListTransactions(context.Background(), repo.TransactionFilter{AccountID: &accountID})
	if err != nil {
		t.Fatal(err)
	}
	return len(txns)
}

// Two ¥150 coffees at the same shop on the same day are two purchases: both
// are stored, and importing the same file again adds nothing.
func TestImportKeepsIdenticalPurchases(t *testing.T) {
	store := repo.New(testdb.Open(t))
	h := &Handlers{Store: store, Cfg: config.Config{}}
	accountID, err := store.CreateAccount(context.Background(), repo.Account{Name: "Card", AccountType: "credit", Currency: "JPY"})
	if err != nil {
		t.Fatal(err)
	}
	csv := "Date,Merchant,Amount\n2026/06/04,Cafe,150\n2026/06/04,Cafe,150\n2026/06/05,Shop,500\n"

	commitCSV(t, h, accountID, csv)
	if n := countTxns(t, store, accountID); n != 3 {
		t.Fatalf("after first import: %d transactions, want 3", n)
	}
	commitCSV(t, h, accountID, csv)
	if n := countTxns(t, store, accountID); n != 3 {
		t.Fatalf("after re-import: %d transactions, want 3", n)
	}
}
