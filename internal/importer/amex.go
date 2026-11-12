package importer

import (
	"encoding/csv"
	"fmt"
	"strings"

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

func (amexCA) Name() string { return "amex_ca" }

func (amexCA) Parse(data []byte) ([]Row, error) {
	return nil, fmt.Errorf("amex_ca parser is not implemented")
}

var _ = csv.ErrFieldCount
var _ = strings.TrimSpace
var _ = domain.ParseMinor
