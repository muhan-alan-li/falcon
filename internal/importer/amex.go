package importer

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

// amexCA parses the Amex Canada activity export.
//
// Column rules:
//   - Date Processed -> PostedOn, layout 02 Jan 2006.
//   - Date -> TransactedOn.
//   - Merchant -> Payee, with repeated spaces removed.
//   - Amount -> AmountMinor. The file uses positive charges. Negate.
//   - Reference -> ExternalID. Remove the outer single quotes.
//   - Additional Information -> Memo.
type amexCA struct{}

const amexDateLayout = "02 Jan 2006"

var amexColumns = []string{
	"Date",
	"Date Processed",
	"Amount",
	"Merchant",
	"Additional Information",
	"Reference",
}

func (amexCA) Name() string { return domain.FormatAmexCA }

func (amexCA) Label() string { return "Amex Canada" }

func (amexCA) Parse(data []byte, _ ...string) ([]Row, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1

	header, err := r.Read()
	if err != nil {
		if err == io.EOF {
			return nil, fmt.Errorf("amex_ca: file is empty")
		}
		return nil, fmt.Errorf("amex_ca: read header: %w", err)
	}
	index := make(map[string]int, len(header))
	for i, name := range header {
		index[name] = i
	}
	for _, name := range amexColumns {
		if _, ok := index[name]; !ok {
			return nil, fmt.Errorf("amex_ca: missing required column %q", name)
		}
	}

	var rows []Row
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, amexLineError(r, err)
		}
		if len(record) == 0 {
			continue
		}
		line, _ := r.FieldPos(0)
		row, err := parseAmexRecord(record, index)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func parseAmexRecord(record []string, index map[string]int) (Row, error) {
	field := func(name string) (string, error) {
		i := index[name]
		if i >= len(record) {
			return "", fmt.Errorf("column %q is missing", name)
		}
		return record[i], nil
	}

	postedRaw, err := field("Date Processed")
	if err != nil {
		return Row{}, err
	}
	postedOn, err := parseAmexDate(postedRaw)
	if err != nil {
		return Row{}, fmt.Errorf("Date Processed: %w", err)
	}

	transactedRaw, err := field("Date")
	if err != nil {
		return Row{}, err
	}
	var transactedOn *string
	if strings.TrimSpace(transactedRaw) != "" {
		d, err := parseAmexDate(transactedRaw)
		if err != nil {
			return Row{}, fmt.Errorf("Date: %w", err)
		}
		transactedOn = &d
	}

	amountRaw, err := field("Amount")
	if err != nil {
		return Row{}, err
	}
	amount, err := domain.ParseMinor(amountRaw)
	if err != nil {
		return Row{}, fmt.Errorf("Amount: %w", err)
	}

	payeeRaw, err := field("Merchant")
	if err != nil {
		return Row{}, err
	}
	memoRaw, err := field("Additional Information")
	if err != nil {
		return Row{}, err
	}
	referenceRaw, err := field("Reference")
	if err != nil {
		return Row{}, err
	}

	return Row{
		PostedOn:     postedOn,
		TransactedOn: transactedOn,
		AmountMinor:  -amount,
		Payee:        strings.Join(strings.Fields(payeeRaw), " "),
		Memo:         strings.TrimSpace(memoRaw),
		ExternalID:   strings.TrimSuffix(strings.TrimPrefix(referenceRaw, "'"), "'"),
	}, nil
}

func parseAmexDate(value string) (string, error) {
	t, err := time.Parse(amexDateLayout, strings.TrimSpace(value))
	if err != nil {
		return "", fmt.Errorf("date %q must use layout %q", value, amexDateLayout)
	}
	return t.Format(domain.DateLayout), nil
}

func amexLineError(r *csv.Reader, err error) error {
	if pe, ok := err.(*csv.ParseError); ok {
		return fmt.Errorf("line %d: %w", pe.Line, pe.Err)
	}
	return fmt.Errorf("amex_ca: %w", err)
}
