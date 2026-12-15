package importer

import (
	"testing"
	"time"
)

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

// Two real, identical purchases in one statement (same day, shop and amount)
// must get different hashes, or the second is dropped as a duplicate.
func TestDedupHashesKeepsIdenticalPurchasesApart(t *testing.T) {
	coffee := ParsedRow{Date: day("2026-06-04"), Merchant: "Cafe", AmountMinor: -15000}
	lunch := ParsedRow{Date: day("2026-06-04"), Merchant: "Diner", AmountMinor: -90000}
	got := DedupHashes([]ParsedRow{coffee, lunch, coffee, coffee})

	seen := map[string]bool{}
	for _, h := range got {
		if seen[h] {
			t.Fatalf("hash %q repeated in %q", h, got)
		}
		seen[h] = true
	}
	// The first occurrence keeps the original hash, so rows already stored
	// before this change still match on re-import.
	if want := DedupHash(coffee.Date, coffee.Merchant, coffee.AmountMinor); got[0] != want {
		t.Errorf("first coffee: got %q, want %q", got[0], want)
	}
	if want := DedupHash(lunch.Date, lunch.Merchant, lunch.AmountMinor); got[1] != want {
		t.Errorf("lunch: got %q, want %q", got[1], want)
	}
}

// The same file always gives the same hashes, so re-importing it adds nothing.
func TestDedupHashesStableAcrossReimport(t *testing.T) {
	rows := []ParsedRow{
		{Date: day("2026-06-04"), Merchant: "Cafe", AmountMinor: -15000},
		{Date: day("2026-06-04"), Merchant: "Cafe", AmountMinor: -15000},
	}
	a, b := DedupHashes(rows), DedupHashes(rows)
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("row %d: %q then %q", i, a[i], b[i])
		}
	}
}

// Merchant case and surrounding spaces do not make two rows different, as before.
func TestDedupHashesIgnoresMerchantCase(t *testing.T) {
	got := DedupHashes([]ParsedRow{
		{Date: day("2026-06-04"), Merchant: "Cafe", AmountMinor: -15000},
		{Date: day("2026-06-04"), Merchant: " CAFE ", AmountMinor: -15000},
	})
	if got[0] == got[1] {
		t.Fatalf("second occurrence not numbered: %q", got)
	}
	if got[1] != got[0]+"|2" {
		t.Errorf("second occurrence: got %q, want %q", got[1], got[0]+"|2")
	}
}

func TestParseRowsFlipsSignSoRefundsArePositive(t *testing.T) {
	headers := []string{"Date", "Merchant", "Amount"}
	rows := [][]string{headers,
		{"2026/06/04", "Shop", "1,650.00"},
		{"2026/06/05", "Shop", "-1,650.00"},
	}
	got, err := ParseRows(headers, rows, Mapping{DateCol: "Date", DescCol: "Merchant", AmountCol: "Amount", Invert: true, HasHeader: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].AmountMinor != -165000 || got[1].AmountMinor != 165000 {
		t.Fatalf("got %+v", got)
	}
}
