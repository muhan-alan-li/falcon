// Package importer reads bank CSV files and writes statements.
package importer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

const maxFileBytes = 64 << 20

// Row is one parsed bank row. The importer fills account fields.
type Row struct {
	PostedOn     string
	TransactedOn *string
	AmountMinor  int64
	Payee        string
	Memo         string
	ExternalID   string
}

// Profile parses one bank format.
type Profile interface {
	Name() string
	Label() string
	Parse(data []byte, accountCurrency ...string) ([]Row, error)
}

// Format is one selectable statement format.
type Format struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Options describes one import request. Data holds the file bytes.
type Options struct {
	FilePath    string
	FileName    string
	Data        []byte
	AccountID   int64
	AccountName string
	UserID      int64
	PeriodStart *string
	PeriodEnd   *string
}

// Result reports one stored import. TransactionIDs lists the new rows so the
// caller can queue them for classification.
type Result struct {
	ImportID       int64
	TransactionIDs []int64
	RowCount       int
	SHA256         string
	StoredPath     string
}

// DuplicateError reports a file that the app imported before.
type DuplicateError struct {
	FileName        string
	AccountName     string
	SHA256          string
	FirstImportedAt time.Time
}

func (e *DuplicateError) Error() string {
	return fmt.Sprintf(
		"import refused: %s for account %s was imported on %s (sha256 %s)",
		e.FileName,
		e.AccountName,
		e.FirstImportedAt.UTC().Format(domain.DateLayout),
		shortHash(e.SHA256),
	)
}

func shortHash(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

var profiles = map[string]Profile{
	domain.FormatAmexCA:         amexCA{},
	domain.FormatWealthsimpleCA: wealthsimpleCA{},
}

// ProfileNames returns the supported profile names in order.
func ProfileNames() []string {
	names := make([]string, 0, len(profiles))
	for name := range profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// GetProfile returns the parser for a format name.
func GetProfile(name string) (Profile, bool) {
	p, ok := profiles[name]
	return p, ok
}

// Formats returns the supported statement formats in id order.
func Formats() []Format {
	names := ProfileNames()
	out := make([]Format, 0, len(names))
	for _, name := range names {
		out = append(out, Format{ID: name, Label: profiles[name].Label()})
	}
	return out
}

// Run imports one CSV file. Run checks the hash before it parses rows.
// Run writes the file copy and all rows in one transaction.
func Run(ctx context.Context, st *db.Store, cfg config.Config, opts Options) (Result, error) {
	if opts.AccountID <= 0 && opts.AccountName == "" {
		return Result{}, domain.Invalid("account", "account is required")
	}
	if opts.FilePath == "" && opts.FileName == "" && opts.Data == nil {
		return Result{}, domain.Invalid("file", "file is required")
	}
	if err := validatePeriod(opts.PeriodStart, opts.PeriodEnd); err != nil {
		return Result{}, err
	}

	account, err := resolveAccount(ctx, st, opts)
	if err != nil {
		return Result{}, err
	}
	if account.Format == "" {
		return Result{}, domain.Invalid(
			"format",
			fmt.Sprintf(
				"account %q has no format; set the account format",
				account.Name,
			),
		)
	}
	profile, ok := GetProfile(account.Format)
	if !ok {
		return Result{}, domain.Invalid("format",
			fmt.Sprintf("account %q has unknown format %q; use %s",
				account.Name, account.Format, strings.Join(ProfileNames(), ", ")))
	}

	data := opts.Data
	if data == nil && opts.FilePath != "" {
		data, err = os.ReadFile(opts.FilePath)
		if err != nil {
			return Result{}, fmt.Errorf("read file: %w", err)
		}
	}
	if len(data) > maxFileBytes {
		return Result{}, fmt.Errorf("file is larger than %d bytes", maxFileBytes)
	}

	sourceName := opts.FilePath
	if sourceName == "" {
		sourceName = opts.FileName
	}
	if sourceName == "" {
		sourceName = "upload.csv"
	}

	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])

	existing, err := st.FindImportBySHAForAccount(ctx, account.ID, sha)
	if err == nil {
		return Result{}, &DuplicateError{
			FileName:        sourceName,
			AccountName:     account.Name,
			SHA256:          sha,
			FirstImportedAt: existing.ImportedAt,
		}
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return Result{}, err
	}

	rows, err := profile.Parse(data, account.Currency)
	if err != nil {
		return Result{}, fmt.Errorf("%s: %w", sourceName, err)
	}
	if len(rows) == 0 {
		return Result{}, fmt.Errorf("%s: no rows", sourceName)
	}

	txs := make([]domain.Transaction, len(rows))
	for i, r := range rows {
		txs[i] = domain.Transaction{
			AccountID:    account.ID,
			ExternalID:   stringPtr(r.ExternalID),
			PostedOn:     r.PostedOn,
			TransactedOn: r.TransactedOn,
			AmountMinor:  r.AmountMinor,
			Currency:     account.Currency,
			Payee:        r.Payee,
			Memo:         r.Memo,
		}
		if err := domain.ValidateTransaction(&txs[i]); err != nil {
			return Result{}, fmt.Errorf("%s: line %d: %w", sourceName, i+2, err)
		}
	}

	base := filepath.Base(sourceName)
	base = strings.ReplaceAll(base, " ", "_")
	// The account id keeps two accounts apart when they import the same file.
	storedRel := filepath.Join("imports", strconv.FormatInt(account.ID, 10), sha+"-"+base)
	storedAbs := filepath.Join(cfg.DataDir, storedRel)
	if err := os.MkdirAll(filepath.Dir(storedAbs), 0o700); err != nil {
		return Result{}, err
	}
	if err := os.WriteFile(storedAbs, data, 0o600); err != nil {
		return Result{}, err
	}

	imp := domain.Import{
		AccountID:   account.ID,
		FileName:    base,
		StoredPath:  storedRel,
		SHA256:      sha,
		Format:      account.Format,
		PeriodStart: opts.PeriodStart,
		PeriodEnd:   opts.PeriodEnd,
		ImportedAt:  time.Now().UTC(),
	}
	importID, transactionIDs, err := st.CreateImport(ctx, imp, txs)
	if err != nil {
		// On a conflict another import owns this file path. Keep it.
		if !errors.Is(err, domain.ErrConflict) {
			os.Remove(storedAbs)
		}
		if errors.Is(err, domain.ErrConflict) {
			return Result{}, fmt.Errorf(
				"import refused: the file hash is already recorded (sha256 %s)",
				shortHash(sha),
			)
		}
		return Result{}, err
	}
	return Result{
		ImportID:       importID,
		TransactionIDs: transactionIDs,
		RowCount:       len(txs),
		SHA256:         sha,
		StoredPath:     storedRel,
	}, nil
}

func resolveAccount(ctx context.Context, st *db.Store, opts Options) (domain.Account, error) {
	if opts.AccountID > 0 {
		account, err := st.GetAccount(ctx, opts.AccountID)
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Account{}, domain.Invalid("account", "account does not exist")
		}
		if err != nil {
			return domain.Account{}, err
		}
		if opts.UserID > 0 && account.UserID != opts.UserID {
			return domain.Account{}, domain.Invalid(
				"account",
				"account belongs to another user",
			)
		}
		return account, nil
	}
	account, err := st.GetAccountByName(ctx, opts.UserID, opts.AccountName)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Account{}, domain.Invalid("account", "account does not exist")
	}
	return account, err
}

func validatePeriod(start, end *string) error {
	for _, p := range []*string{start, end} {
		if p != nil {
			if err := domain.ValidateDate(*p, "period"); err != nil {
				return err
			}
		}
	}
	if start != nil && end != nil && *start > *end {
		return domain.Invalid("period", "period start is after period end")
	}
	return nil
}

func stringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
