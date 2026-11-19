package domain

import "strings"

// csvRiskPrefixes lists the first characters that a spreadsheet can read as a
// formula. A cell that starts with one of these can run a command when a user
// opens the file.
const csvRiskPrefixes = "=+-@\t\r"

// CSVCell makes one exported text cell safe for a spreadsheet. A cell that
// starts with a formula character gets a leading apostrophe, which the
// spreadsheet shows as text. Other cells do not change.
//
// Pass text fields only. A numeric field such as an amount needs its minus sign
// and must not go through this function.
func CSVCell(value string) string {
	if value == "" {
		return value
	}
	if strings.ContainsRune(csvRiskPrefixes, rune(value[0])) {
		return "'" + value
	}
	return value
}
