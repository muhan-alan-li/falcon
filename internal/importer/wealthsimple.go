package importer

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

// WealthsimpleCA parses the Wealthsimple Canada activity export.
//
// Column rules:
//   - transaction_date -> PostedOn. The value uses layout 2006-01-02.
//   - payee -> Payee. If payee is empty, use payee_email.
//     If both are empty, use transaction_sub_type.
//     If that is empty, use transaction_type. The Interest row needs this step.
//   - amount -> AmountMinor. The file sign is correct. Do not negate.
//   - currency must match the account currency.
//   - notes -> Memo.
type WealthsimpleCA struct{}

// wealthsimpleCA keeps the local parser name consistent with amexCA.
type wealthsimpleCA = WealthsimpleCA

var wealthsimpleColumns = []string{
	"transaction_date",
	"payee",
	"payee_email",
	"transaction_sub_type",
	"amount",
	"currency",
	"notes",
}

func (WealthsimpleCA) Name() string { return domain.FormatWealthsimpleCA }

func (WealthsimpleCA) Label() string { return "Wealthsimple Canada" }

func (WealthsimpleCA) Parse(data []byte, accountCurrencies ...string) ([]Row, error) {
	accountCurrency := ""
	if len(accountCurrencies) > 0 {
		accountCurrency = strings.ToUpper(strings.TrimSpace(accountCurrencies[0]))
	}

	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1

	header, err := r.Read()
	if err != nil {
		if err == io.EOF {
			return nil, fmt.Errorf("wealthsimple_ca: file is empty")
		}
		return nil, fmt.Errorf("wealthsimple_ca: read header: %w", err)
	}
	index := make(map[string]int, len(header))
	for i, name := range header {
		index[name] = i
	}
	for _, name := range wealthsimpleColumns {
		if _, ok := index[name]; !ok {
			return nil, fmt.Errorf("wealthsimple_ca: missing required column %q", name)
		}
	}

	var rows []Row
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, wealthsimpleLineError(r, err)
		}
		if len(record) == 0 {
			continue
		}
		line, _ := r.FieldPos(0)
		row, err := parseWealthsimpleRecord(record, index, accountCurrency)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func parseWealthsimpleRecord(
	record []string,
	index map[string]int,
	accountCurrency string,
) (Row, error) {
	field := func(name string) (string, error) {
		i := index[name]
		if i >= len(record) {
			return "", fmt.Errorf("column %q is missing", name)
		}
		return record[i], nil
	}

	postedRaw, err := field("transaction_date")
	if err != nil {
		return Row{}, err
	}
	postedOn := strings.TrimSpace(postedRaw)
	if err := domain.ValidateDate(postedOn, "transaction_date"); err != nil {
		return Row{}, err
	}

	amountRaw, err := field("amount")
	if err != nil {
		return Row{}, err
	}
	amount, err := domain.ParseMinor(amountRaw)
	if err != nil {
		return Row{}, fmt.Errorf("amount: %w", err)
	}

	currencyRaw, err := field("currency")
	if err != nil {
		return Row{}, err
	}
	currency := strings.ToUpper(strings.TrimSpace(currencyRaw))
	if accountCurrency != "" && currency != accountCurrency {
		return Row{}, fmt.Errorf("currency %q does not match account currency %q",
			currency, accountCurrency)
	}

	payeeRaw, err := field("payee")
	if err != nil {
		return Row{}, err
	}
	emailRaw, err := field("payee_email")
	if err != nil {
		return Row{}, err
	}
	subTypeRaw, err := field("transaction_sub_type")
	if err != nil {
		return Row{}, err
	}
	notesRaw, err := field("notes")
	if err != nil {
		return Row{}, err
	}
	// The Interest row keeps its label in transaction_type.
	typeRaw := ""
	if i, ok := index["transaction_type"]; ok && i < len(record) {
		typeRaw = record[i]
	}

	payee := normalizeWealthsimplePayee(payeeRaw)
	if payee == "" {
		payee = normalizeWealthsimplePayee(emailRaw)
	}
	if payee == "" {
		payee = normalizeWealthsimplePayee(subTypeRaw)
	}
	if payee == "" {
		payee = normalizeWealthsimplePayee(typeRaw)
	}

	return Row{
		PostedOn:    postedOn,
		AmountMinor: amount,
		Payee:       payee,
		Memo:        strings.TrimSpace(notesRaw),
	}, nil
}

func normalizeWealthsimplePayee(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func wealthsimpleLineError(r *csv.Reader, err error) error {
	if pe, ok := err.(*csv.ParseError); ok {
		return fmt.Errorf("line %d: %w", pe.Line, pe.Err)
	}
	return fmt.Errorf("wealthsimple_ca: %w", err)
}
