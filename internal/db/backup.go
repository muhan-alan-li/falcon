package db

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Backup writes one consistent copy of the database.
// The command can run while the server runs.
func (s *Store) Backup(ctx context.Context, outPath string) error {
	if outPath == "" {
		return fmt.Errorf("output path is required")
	}
	abs, err := filepath.Abs(outPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return err
	}
	if _, err := os.Stat(abs); err == nil {
		return fmt.Errorf("backup file exists: %s", abs)
	}
	quoted := strings.ReplaceAll(abs, "'", "''")
	if _, err := s.DB.ExecContext(ctx, `VACUUM INTO '`+quoted+`'`); err != nil {
		return err
	}
	if _, err := os.Stat(abs); err != nil {
		return fmt.Errorf("backup file was not written: %w", err)
	}
	if err := os.Chmod(abs, 0o600); err != nil {
		return err
	}
	return nil
}
