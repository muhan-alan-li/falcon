package domain

import (
	"fmt"
	"strconv"
	"strings"
)

// FormatMinor writes minor units as a decimal string with two places.
// The result is not localized.
func FormatMinor(amount int64) string {
	sign := ""
	if amount < 0 {
		sign = "-"
		amount = -amount
	}
	return fmt.Sprintf("%s%d.%02d", sign, amount/100, amount%100)
}

// ParseMinor reads a decimal string with exactly two places.
// The value is signed. The function rejects other formats.
func ParseMinor(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, fmt.Errorf("amount is empty")
	}
	neg := false
	if value[0] == '-' {
		neg = true
		value = value[1:]
	} else if value[0] == '+' {
		value = value[1:]
	}
	parts := strings.Split(value, ".")
	if len(parts) != 2 || len(parts[1]) != 2 || parts[0] == "" {
		return 0, fmt.Errorf("amount %q must have two decimals", value)
	}
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount %q is not a number", value)
	}
	frac, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount %q is not a number", value)
	}
	total := whole*100 + frac
	if neg {
		total = -total
	}
	return total, nil
}

// ParseMoneyInput reads a user money value. It accepts zero, one, or two
// decimal places. The import parser stays strict and uses ParseMinor.
func ParseMoneyInput(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, fmt.Errorf("amount is empty")
	}
	neg := false
	if value[0] == '-' {
		neg = true
		value = value[1:]
	} else if value[0] == '+' {
		value = value[1:]
	}
	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" {
		return 0, fmt.Errorf("amount %q is not valid", value)
	}
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount %q is not a number", value)
	}
	var frac int64
	if len(parts) == 2 {
		if len(parts[1]) > 2 {
			return 0, fmt.Errorf("amount %q has more than two decimals", value)
		}
		if parts[1] != "" {
			frac, err = strconv.ParseInt(parts[1], 10, 64)
			if err != nil {
				return 0, fmt.Errorf("amount %q is not a number", value)
			}
			if len(parts[1]) == 1 {
				frac *= 10
			}
		}
	}
	total := whole*100 + frac
	if neg {
		total = -total
	}
	return total, nil
}
