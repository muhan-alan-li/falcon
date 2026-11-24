package domain_test

import (
	"errors"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

func TestParseMinor(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"10.00", 1000, true},
		{"-985.01", -98501, true},
		{"+1.50", 150, true},
		{"0.01", 1, true},
		{"1", 0, false},
		{"1.5", 0, false},
		{"abc", 0, false},
		{"", 0, false},
	}
	for _, c := range cases {
		got, err := domain.ParseMinor(c.in)
		if c.ok && (err != nil || got != c.want) {
			t.Errorf("ParseMinor(%q) = %d, %v; want %d", c.in, got, err, c.want)
		}
		if !c.ok && err == nil {
			t.Errorf("ParseMinor(%q) should fail", c.in)
		}
	}
}

func TestFormatMinor(t *testing.T) {
	cases := map[int64]string{1000: "10.00", -98501: "-985.01", 0: "0.00", 5: "0.05"}
	for in, want := range cases {
		if got := domain.FormatMinor(in); got != want {
			t.Errorf("FormatMinor(%d) = %q; want %q", in, got, want)
		}
	}
}

func TestValidateAccount(t *testing.T) {
	a := domain.Account{
		Name: "  Amex ", Type: domain.AccountCreditCard, Currency: "cad",
		Format: domain.FormatAmexCA,
	}
	if err := domain.ValidateAccount(&a); err != nil {
		t.Fatal(err)
	}
	if a.Name != "Amex" || a.Currency != "CAD" {
		t.Fatalf("not normalized: %+v", a)
	}
	bad := domain.Account{Name: "", Type: "other", Currency: "CAD"}
	err := domain.ValidateAccount(&bad)
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("want validation error, got %v", err)
	}
	manual := domain.Account{
		Name: "Wallet", Type: domain.AccountChequing, Currency: "CAD",
	}
	if err := domain.ValidateAccount(&manual); err != nil {
		t.Fatalf("manual account: %v", err)
	}
	unknown := domain.Account{
		Name: "Amex", Type: domain.AccountCreditCard, Currency: "CAD",
		Format: "unknown",
	}
	if err := domain.ValidateAccount(&unknown); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("want format validation error, got %v", err)
	}
}

func TestParseMoneyInput(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"200", 20000, true},
		{"200.5", 20050, true},
		{"200.50", 20050, true},
		{"0", 0, true},
		{"-10", -1000, true},
		{"", 0, false},
		{"1.234", 0, false},
	}
	for _, c := range cases {
		got, err := domain.ParseMoneyInput(c.in)
		if c.ok && (err != nil || got != c.want) {
			t.Errorf("ParseMoneyInput(%q) = %d, %v; want %d", c.in, got, err, c.want)
		}
		if !c.ok && err == nil {
			t.Errorf("ParseMoneyInput(%q) should fail", c.in)
		}
	}
}

func TestCSVCell(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"Store", "Store"},
		{"=1+1", "'=1+1"},
		{"+1", "'+1"},
		{"@SUM(A1)", "'@SUM(A1)"},
		{"-1+1", "'-1+1"},
		{"=cmd|' /C calc'!A0", "'=cmd|' /C calc'!A0"},
		{"\tDDE", "'\tDDE"},
		{"\rCMD", "'\rCMD"},
		{"Cafe 100", "Cafe 100"},
		{"12.34", "12.34"},
	}
	for _, c := range cases {
		if got := domain.CSVCell(c.in); got != c.want {
			t.Errorf("CSVCell(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
