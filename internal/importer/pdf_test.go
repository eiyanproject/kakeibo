package importer

import (
	"strings"
	"testing"
)

const meisaiSample = `ゆうちょ銀行 ご利用明細書
ご利用日  ご利用先                         金額
26/05/04 ビックカメラ         有楽町店                     JPY     15,920.00
26/05/06 Cafe   Name                                    JPY      -1,650.00
26/02/30 Impossible date                                JPY         100.00
合計                                                    JPY     14,270.00
`

func TestParseMeisaiTextExtractsTransactionLines(t *testing.T) {
	headers, rows, err := parseMeisaiText(meisaiSample)
	if err != nil {
		t.Fatal(err)
	}
	if len(headers) != 3 || len(rows) != 3 {
		t.Fatalf("headers %v, %d rows: %v", headers, len(rows), rows)
	}
	want := [][]string{
		{"2026/05/04", "ビックカメラ 有楽町店", "15,920.00"},
		{"2026/05/06", "Cafe Name", "-1,650.00"},
	}
	for i, w := range want {
		for j := range w {
			if rows[i+1][j] != w[j] {
				t.Errorf("row %d col %d: got %q, want %q", i+1, j, rows[i+1][j], w[j])
			}
		}
	}
}

// The output feeds ParseRows: a refund line (negative) ends up positive after the flip.
func TestParseMeisaiTextFeedsParseRows(t *testing.T) {
	headers, rows, err := parseMeisaiText(meisaiSample)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseRows(headers, rows, Mapping{DateCol: "Date", DescCol: "Merchant", AmountCol: "Amount", Invert: true, HasHeader: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].AmountMinor != -1592000 || got[1].AmountMinor != 165000 {
		t.Fatalf("got %+v", got)
	}
}

func TestParseMeisaiTextNoTransactions(t *testing.T) {
	if _, _, err := parseMeisaiText("just a heading\n合計 JPY 0\n"); err == nil {
		t.Fatal("want an error when no line matches")
	}
}

func TestReadPDFRejectsNonPDF(t *testing.T) {
	_, _, err := ReadPDF(strings.NewReader("Date,Merchant,Amount\n"))
	if err == nil || !strings.Contains(err.Error(), "not a PDF") {
		t.Fatalf("got %v", err)
	}
}
