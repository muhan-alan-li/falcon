package importer

import (
	"os"
	"strings"
	"testing"
)

func loadAmexFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/amex_sample.csv")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestAmexParseFixture(t *testing.T) {
	rows, err := (amexCA{}).Parse(loadAmexFixture(t), "CAD")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("want 4 rows, got %d", len(rows))
	}
}

func TestAmexParseFirstRow(t *testing.T) {
	rows, err := (amexCA{}).Parse(loadAmexFixture(t), "CAD")
	if err != nil {
		t.Fatal(err)
	}
	row := rows[0]
	if row.PostedOn != "2026-10-28" {
		t.Errorf("PostedOn = %q; want %q", row.PostedOn, "2026-10-28")
	}
	if row.AmountMinor != -1000 {
		t.Errorf("AmountMinor = %d; want %d", row.AmountMinor, -1000)
	}
	if row.ExternalID != "AT000000000000000000001" {
		t.Errorf("ExternalID = %q; want no outer quotes", row.ExternalID)
	}
	if strings.Contains(row.ExternalID, "'") {
		t.Errorf("ExternalID still has quotes: %q", row.ExternalID)
	}
}

func TestAmexParsePaymentRow(t *testing.T) {
	rows, err := (amexCA{}).Parse(loadAmexFixture(t), "CAD")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ExternalID == "10000000000000000000003" {
			if row.AmountMinor != 98501 {
				t.Fatalf(
					"payment AmountMinor = %d; want %d",
					row.AmountMinor,
					98501,
				)
			}
			return
		}
	}
	t.Fatal("payment row not found")
}

func TestAmexParsePayeeSpaces(t *testing.T) {
	rows, err := (amexCA{}).Parse(loadAmexFixture(t), "CAD")
	if err != nil {
		t.Fatal(err)
	}
	want := "EXAMPLE COFFEE SHOP VANCOUVER"
	if rows[0].Payee != want {
		t.Fatalf("Payee = %q; want %q", rows[0].Payee, want)
	}
}

func TestAmexParseDates(t *testing.T) {
	rows, err := (amexCA{}).Parse(loadAmexFixture(t), "CAD")
	if err != nil {
		t.Fatal(err)
	}
	row := rows[1]
	if row.PostedOn != "2026-09-29" {
		t.Errorf("PostedOn = %q; want %q", row.PostedOn, "2026-09-29")
	}
	if row.TransactedOn == nil || *row.TransactedOn != "2026-09-27" {
		t.Errorf("TransactedOn = %v; want %q", row.TransactedOn, "2026-09-27")
	}
}

func TestAmexParseBadAmountNamesLine(t *testing.T) {
	data := "Date,Date Processed,Description,Amount,Foreign Spend Amount,Commission,Exchange Rate,Additional Information,Merchant,Address,City / Province,Postal Code,Country,Reference\n" +
		"28 Oct 2026,28 Oct 2026,STORE,bad,,,,,STORE,,,,,,'AT000000000000000000001'\n"
	_, err := (amexCA{}).Parse([]byte(data), "CAD")
	if err == nil {
		t.Fatal("want an error")
	}
	if !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("error does not name the line: %v", err)
	}
}

func TestAmexParseMissingHeader(t *testing.T) {
	data := "Date,Date Processed,Description,Foreign Spend Amount,Commission,Exchange Rate,Additional Information,Merchant,Address,City / Province,Postal Code,Country,Reference\n" +
		"28 Oct 2026,28 Oct 2026,STORE,,,,,STORE,,,,,,'AT000000000000000000001'\n"
	_, err := (amexCA{}).Parse([]byte(data), "CAD")
	if err == nil {
		t.Fatal("want an error")
	}
	if !strings.Contains(err.Error(), "Amount") {
		t.Fatalf("error does not name the missing column: %v", err)
	}
}
