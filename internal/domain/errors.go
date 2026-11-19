package domain

import "errors"

var (
	ErrNotFound           = errors.New("not found")
	ErrConflict           = errors.New("conflict")
	ErrValidation         = errors.New("validation")
	ErrPlaidAccountLinked = errors.New("plaid account linked")
	ErrPlaidInactive      = errors.New("plaid item is not active")
)

// ValidationError names the field that failed a rule.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return e.Field + ": " + e.Message
}

func (e *ValidationError) Unwrap() error { return ErrValidation }

// Invalid returns a validation error for one field.
func Invalid(field, message string) error {
	return &ValidationError{Field: field, Message: message}
}
