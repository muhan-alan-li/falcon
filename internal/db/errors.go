package db

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
	sqlite "modernc.org/sqlite"
)

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	var se *sqlite.Error
	if errors.As(err, &se) {
		switch se.Code() {
		case 1555, 2067: // primary key or unique constraint
			return fmt.Errorf("%w: %v", domain.ErrConflict, err)
		case 787: // foreign key constraint
			return fmt.Errorf("%w: %v", domain.ErrValidation, err)
		}
	}
	msg := err.Error()
	if strings.Contains(msg, "UNIQUE constraint failed") {
		return fmt.Errorf("%w: %v", domain.ErrConflict, err)
	}
	if strings.Contains(msg, "FOREIGN KEY constraint failed") {
		return fmt.Errorf("%w: %v", domain.ErrValidation, err)
	}
	return err
}
