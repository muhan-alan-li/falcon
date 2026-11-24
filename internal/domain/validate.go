package domain

import (
	"fmt"
	"strings"
	"time"
)

const (
	MaxAccountName = 60
	MaxLabelName   = 60
	MaxPayee       = 200
	MaxMemo        = 500
	DateLayout     = "2006-01-02"
	MonthLayout    = "2006-01"

	FormatAmexCA         = "amex_ca"
	FormatWealthsimpleCA = "wealthsimple_ca"
)

// ValidateAccountFormat checks the format. An empty format marks an account
// that accepts manual transactions only. The importer reports that case.
func ValidateAccountFormat(format string) error {
	switch format {
	case "", FormatAmexCA, FormatWealthsimpleCA:
		return nil
	default:
		return Invalid("format", fmt.Sprintf("unknown format %q", format))
	}
}

// ValidateAccountName normalizes and checks an account name.
func ValidateAccountName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", Invalid("name", "name is required")
	}
	if len(name) > MaxAccountName {
		return "", Invalid(
			"name",
			fmt.Sprintf("name must be at most %d characters", MaxAccountName),
		)
	}
	return name, nil
}

// ValidateAccount normalizes and checks an account.
func ValidateAccount(a *Account) error {
	name, err := ValidateAccountName(a.Name)
	if err != nil {
		return err
	}
	a.Name = name
	if !a.Type.Valid() {
		return Invalid("type", "type must be chequing, savings, or credit_card")
	}
	a.Currency = strings.ToUpper(strings.TrimSpace(a.Currency))
	if !ValidCurrency(a.Currency) {
		return Invalid("currency", "currency must be three letters")
	}
	a.Format = strings.TrimSpace(a.Format)
	if err := ValidateAccountFormat(a.Format); err != nil {
		return err
	}
	return nil
}

// ValidCurrency reports whether c is an upper-case ISO 4217 code.
func ValidCurrency(c string) bool {
	if len(c) != 3 {
		return false
	}
	for _, r := range c {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

// ValidateLabelName normalizes and checks a label name.
func ValidateLabelName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", Invalid("name", "name is required")
	}
	if len(name) > MaxLabelName {
		return "", Invalid(
			"name",
			fmt.Sprintf("name must be at most %d characters", MaxLabelName),
		)
	}
	return name, nil
}

// ValidateTransaction normalizes and checks a transaction.
func ValidateTransaction(t *Transaction) error {
	t.PostedOn = strings.TrimSpace(t.PostedOn)
	if err := ValidateDate(t.PostedOn, "posted_on"); err != nil {
		return err
	}
	if t.TransactedOn != nil {
		d := strings.TrimSpace(*t.TransactedOn)
		if err := ValidateDate(d, "transacted_on"); err != nil {
			return err
		}
		t.TransactedOn = &d
	}
	t.Payee = strings.TrimSpace(t.Payee)
	if t.Payee == "" {
		return Invalid("payee", "payee is required")
	}
	if len(t.Payee) > MaxPayee {
		return Invalid(
			"payee",
			fmt.Sprintf("payee must be at most %d characters", MaxPayee),
		)
	}
	if len(t.Memo) > MaxMemo {
		return Invalid("memo", fmt.Sprintf("memo must be at most %d characters", MaxMemo))
	}
	t.Currency = strings.ToUpper(strings.TrimSpace(t.Currency))
	if t.Currency != "" && !ValidCurrency(t.Currency) {
		return Invalid("currency", "currency must be three letters")
	}
	return nil
}

// ValidateDate checks a YYYY-MM-DD value.
func ValidateDate(value, field string) error {
	if _, err := time.Parse(DateLayout, value); err != nil {
		return Invalid(field, "date must use YYYY-MM-DD")
	}
	return nil
}

// ValidateMonth checks a YYYY-MM value.
func ValidateMonth(value string) error {
	_, err := time.Parse(MonthLayout, value)
	if err != nil {
		return Invalid("month", "month must use YYYY-MM")
	}
	return nil
}
