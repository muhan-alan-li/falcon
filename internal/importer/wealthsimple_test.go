package importer

import (
	"os"
	"strings"
	"testing"
)

func loadWealthsimpleFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/wealthsimple_sample.csv")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestWealthsimpleParseFixture(t *testing.T) {
	rows, err := (WealthsimpleCA{}).Parse(loadWealthsimpleFixture(t), "CAD")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 8 {
		t.Fatalf("want 8 rows, got %d", len(rows))
	}
	row := rows[0]
	if row.PostedOn != "2026-10-02" {
		t.Errorf("PostedOn = %q; want %q", row.PostedOn, "2026-10-02")
	}
	if row.AmountMinor != -1234 {
		t.Errorf("AmountMinor = %d; want %d", row.AmountMinor, -1234)
	}
	if row.Payee != "FAKE COFFEE SHOP" {
		t.Errorf("Payee = %q; want %q", row.Payee, "FAKE COFFEE SHOP")
	}
	if row.Memo != "Morning coffee" {
		t.Errorf("Memo = %q; want %q", row.Memo, "Morning coffee")
	}
	if row.TransactedOn != nil {
		t.Errorf("TransactedOn = %v; want nil", row.TransactedOn)
	}
	if row.ExternalID != "" {
		t.Errorf("ExternalID = %q; want empty", row.ExternalID)
	}
}

func TestWealthsimpleParseHeader(t *testing.T) {
	p := WealthsimpleCA{}
	if p.Name() != "wealthsimple_ca" {
		t.Fatalf("Name = %q; want %q", p.Name(), "wealthsimple_ca")
	}
	if p.Label() != "Wealthsimple Canada" {
		t.Fatalf("Label = %q; want %q", p.Label(), "Wealthsimple Canada")
	}
	if _, err := p.Parse(loadWealthsimpleFixture(t), "CAD"); err != nil {
		t.Fatalf("valid header failed: %v", err)
	}
}

func TestWealthsimpleParseMissingColumn(t *testing.T) {
	data := "transaction_date,payee,payee_email,transaction_sub_type,currency,notes\n" +
		"2026-10-02,STORE,,Purchase,CAD,\n"
	_, err := (WealthsimpleCA{}).Parse([]byte(data), "CAD")
	if err == nil {
		t.Fatal("want an error")
	}
	if !strings.Contains(err.Error(), "amount") {
		t.Fatalf("error does not name the missing column: %v", err)
	}
}

func TestWealthsimpleParseSignRule(t *testing.T) {
	rows, err := (WealthsimpleCA{}).Parse(loadWealthsimpleFixture(t), "CAD")
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].AmountMinor != -1234 {
		t.Errorf("purchase AmountMinor = %d; want %d", rows[0].AmountMinor, -1234)
	}
	if rows[2].AmountMinor != 10000 {
		t.Errorf("deposit AmountMinor = %d; want %d", rows[2].AmountMinor, 10000)
	}
	if rows[3].AmountMinor != 82 {
		t.Errorf("interest AmountMinor = %d; want %d", rows[3].AmountMinor, 82)
	}
}

func TestWealthsimpleParsePayeeFallback(t *testing.T) {
	rows, err := (WealthsimpleCA{}).Parse(loadWealthsimpleFixture(t), "CAD")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		index int
		want  string
	}{
		{0, "FAKE COFFEE SHOP"},
		{1, "FAKE GROCERY STORE"},
		{2, "friend@example.com"},
		{3, "Interest"},
		{7, "FAKE PENDING SHOP"},
	}
	for _, c := range cases {
		if got := rows[c.index].Payee; got != c.want {
			t.Errorf("row %d Payee = %q; want %q", c.index, got, c.want)
		}
	}
}

func TestWealthsimpleParseCurrencyMismatch(t *testing.T) {
	data := "transaction_date,transaction_time,account_number,account_type,transaction_type,transaction_sub_type,status,payee,payee_email,amount,currency,notes\n" +
		"2026-10-02,13:58:29,00000000,Chequing,Prepaid Card,Purchase,Completed,STORE,,-5.00,USD,\n"
	_, err := (WealthsimpleCA{}).Parse([]byte(data), "CAD")
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{"line 2", "USD", "CAD"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error does not contain %q: %v", want, err)
		}
	}
}

func TestWealthsimpleParseBadAmountNamesLine(t *testing.T) {
	data := "transaction_date,payee,payee_email,transaction_sub_type,amount,currency,notes\n" +
		"2026-10-02,STORE,,Purchase,bad,CAD,\n"
	_, err := (WealthsimpleCA{}).Parse([]byte(data), "CAD")
	if err == nil {
		t.Fatal("want an error")
	}
	if !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("error does not name the line: %v", err)
	}
	if !strings.Contains(err.Error(), "amount") {
		t.Fatalf("error does not name the field: %v", err)
	}
}
