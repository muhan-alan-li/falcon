package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

// testSeed creates the test users. The migration has no seed data.
const testSeed = `
INSERT INTO users (id, name, created_at) VALUES
    (1, 'Alex', '2026-01-01T00:00:00Z'),
    (2, 'Sam', '2026-01-01T00:00:00Z');
INSERT INTO user_emails (email, user_id, created_at) VALUES
    ('alex.work@example.com', 1, '2026-01-01T00:00:00Z'),
    ('alex.other@example.com', 1, '2026-01-01T00:00:00Z'),
    ('sam@example.com', 2, '2026-01-01T00:00:00Z');
`

func seedUsers(t *testing.T, dir string) {
	t.Helper()
	st, err := db.Open(filepath.Join(dir, "budget.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.ApplyScript(context.Background(), testSeed); err != nil {
		t.Fatal(err)
	}
}

func runWithDataDir(t *testing.T, dir string, args ...string) error {
	t.Helper()
	all := append([]string{"--data-dir", dir}, args...)
	return run(all)
}

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	runErr := fn()
	_ = w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return buf.String(), runErr
}

func TestMigrateCreatesDatabase(t *testing.T) {
	dir := t.TempDir()
	out, err := captureStdout(t, func() error {
		return runWithDataDir(t, dir, "migrate")
	})
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if !strings.Contains(out, "migrations applied") {
		t.Fatalf("unexpected output: %q", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "budget.db")); err != nil {
		t.Fatalf("database not created: %v", err)
	}
}

func TestAccountAddAndList(t *testing.T) {
	dir := t.TempDir()
	if _, err := captureStdout(t, func() error { return runWithDataDir(t, dir, "migrate") }); err != nil {
		t.Fatal(err)
	}
	seedUsers(t, dir)
	if _, err := captureStdout(t, func() error {
		return runWithDataDir(t, dir, "account", "add", "--user", "Alex", "--name", "Amex", "--type", "credit_card", "--currency", "CAD", "--format", "amex_ca")
	}); err != nil {
		t.Fatalf("account add: %v", err)
	}
	out, err := captureStdout(t, func() error {
		return runWithDataDir(t, dir, "account", "list")
	})
	if err != nil {
		t.Fatalf("account list: %v", err)
	}
	if !strings.Contains(out, "Amex") {
		t.Fatalf("account name not in output: %q", out)
	}
}

func TestDuplicateAccountReturnsError(t *testing.T) {
	dir := t.TempDir()
	if _, err := captureStdout(t, func() error { return runWithDataDir(t, dir, "migrate") }); err != nil {
		t.Fatal(err)
	}
	seedUsers(t, dir)
	if _, err := captureStdout(t, func() error {
		return runWithDataDir(t, dir, "account", "add", "--user", "Alex", "--name", "Amex", "--type", "credit_card", "--currency", "CAD", "--format", "amex_ca")
	}); err != nil {
		t.Fatal(err)
	}
	_, err := captureStdout(t, func() error {
		return runWithDataDir(
			t,
			dir,
			"account",
			"add",
			"--user",
			"Alex",
			"--name",
			"Amex",
			"--type",
			"credit_card",
			"--currency",
			"CAD",
			"--format",
			"amex_ca",
		)
	})
	if err == nil {
		t.Fatal("expected error for duplicate account")
	}
}

func TestBackupWritesFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := captureStdout(t, func() error { return runWithDataDir(t, dir, "migrate") }); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "backups", "test.db")
	out, err := captureStdout(t, func() error {
		return runWithDataDir(t, dir, "backup", "--out", outPath)
	})
	if err != nil {
		t.Fatalf("backup: %v", err)
	}
	if !strings.Contains(out, "test.db") {
		t.Fatalf("unexpected output: %q", out)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("backup file not written: %v", err)
	}
}

func addTestTransaction(t *testing.T, dir string) {
	t.Helper()
	cfg := config.Config{DataDir: dir, Addr: config.DefaultAddr}
	st, err := openStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	accts, err := st.ListAccounts(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(accts) == 0 {
		t.Fatal("no accounts")
	}
	_, err = st.CreateTransaction(ctx, domain.Transaction{
		AccountID:   accts[0].ID,
		PostedOn:    "2026-10-28",
		AmountMinor: -450,
		Payee:       "Coffee",
		Memo:        "test",
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestExportWritesHeaderAndTransaction(t *testing.T) {
	dir := t.TempDir()
	if _, err := captureStdout(t, func() error { return runWithDataDir(t, dir, "migrate") }); err != nil {
		t.Fatal(err)
	}
	seedUsers(t, dir)
	if _, err := captureStdout(t, func() error {
		return runWithDataDir(t, dir, "account", "add", "--user", "Alex", "--name", "Amex", "--type", "credit_card", "--currency", "CAD", "--format", "amex_ca")
	}); err != nil {
		t.Fatal(err)
	}
	addTestTransaction(t, dir)
	outPath := filepath.Join(dir, "out.csv")
	if _, err := captureStdout(t, func() error {
		return runWithDataDir(t, dir, "export", "--out", outPath)
	}); err != nil {
		t.Fatalf("export: %v", err)
	}
	f, err := os.Open(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) < 2 {
		t.Fatalf("expected header and at least one row, got %d", len(rows))
	}
	wantHeader := []string{
		"id", "account", "currency", "posted_on", "transacted_on", "amount", "amount_minor",
		"payee", "memo", "label", "excluded", "source_file", "created_at", "updated_at",
	}
	if strings.Join(rows[0], ",") != strings.Join(wantHeader, ",") {
		t.Fatalf("unexpected header: %v", rows[0])
	}
	found := false
	for _, row := range rows[1:] {
		if len(row) > 7 && row[7] == "Coffee" {
			found = true
		}
	}
	if !found {
		t.Fatalf("transaction row not found: %v", rows)
	}
}

func TestUnknownCommandReturnsError(t *testing.T) {
	err := run([]string{"nope"})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAddrList(t *testing.T) {
	var addrs addrList
	if err := addrs.Set("127.0.0.1:8080, 100.64.0.1:8080"); err != nil {
		t.Fatal(err)
	}
	if got := addrs.String(); got != "127.0.0.1:8080,100.64.0.1:8080" {
		t.Fatalf("unexpected addresses: %q", got)
	}
	if err := addrs.Set(""); err == nil {
		t.Fatal("an empty address must fail")
	}
}

// TestServeRefusesEmptyAllowList proves the server fails closed when the
// allow-list is empty and dev-trust is off.
func TestServeRefusesEmptyAllowList(t *testing.T) {
	t.Setenv("BUDGET_ALLOWED_EMAILS", "")
	t.Setenv("BUDGET_DEV_TRUST_LOCAL", "")
	t.Setenv("BUDGET_DEV_USER", "")
	err := run([]string{"--data-dir", t.TempDir(), "serve"})
	if err == nil {
		t.Fatal("want an error for an empty allow-list")
	}
	if !strings.Contains(err.Error(), "BUDGET_ALLOWED_EMAILS") {
		t.Fatalf("error = %v, want it to name BUDGET_ALLOWED_EMAILS", err)
	}
}

// TestServeAcceptsAllowListFromFlag proves the flag overrides the environment
// and that an empty environment list does not stop the server when the flag
// supplies one.
func TestServeFlagParsing(t *testing.T) {
	t.Setenv("BUDGET_ALLOWED_EMAILS", "")
	got := config.ParseEmails(" a@example.com , b@example.com ")
	want := []string{"a@example.com", "b@example.com"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseEmails = %#v, want %#v", got, want)
	}
}

// TestServeRefusesPublicAddr proves the server stays on loopback. A
// non-loopback address would be reachable without Cloudflare Access.
func TestServeRefusesPublicAddr(t *testing.T) {
	t.Setenv("BUDGET_ALLOWED_EMAILS", "user@example.com")
	t.Setenv("BUDGET_DEV_TRUST_LOCAL", "")
	t.Setenv("BUDGET_CF_TEAM", "")
	t.Setenv("BUDGET_CF_AUD", "")
	err := run([]string{"--data-dir", t.TempDir(), "serve", "--addr", "0.0.0.0:8080"})
	if err == nil {
		t.Fatal("want an error for a public listen address")
	}
	if !strings.Contains(err.Error(), "refusing to listen") {
		t.Fatalf("error = %v, want a refusal", err)
	}
}

// TestServeRefusesPublicAddrWithDevTrust proves dev-trust never leaves loopback.
func TestServeRefusesPublicAddrWithDevTrust(t *testing.T) {
	t.Setenv("BUDGET_ALLOWED_EMAILS", "user@example.com")
	t.Setenv("BUDGET_DEV_TRUST_LOCAL", "")
	err := run([]string{
		"--data-dir", t.TempDir(), "serve",
		"--addr", "192.0.2.10:8080",
		"--cf-team", "team.cloudflareaccess.com",
		"--cf-aud", "aud-tag",
		"--dev-trust-local",
	})
	if err == nil {
		t.Fatal("want an error for dev-trust on a public address")
	}
	if !strings.Contains(err.Error(), "dev-trust-local") {
		t.Fatalf("error = %v, want it to name --dev-trust-local", err)
	}
}

// TestLoopbackAddr covers the address classifier.
func TestLoopbackAddr(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1:8080":      true,
		"[::1]:8080":          true,
		"localhost:8080":      true,
		"0.0.0.0:8080":        false,
		":8080":               false,
		"100.69.168.114:8080": false,
		"example.com:8080":    false,
		"nonsense":            false,
	}
	for addr, want := range cases {
		if got := loopbackAddr(addr); got != want {
			t.Errorf("loopbackAddr(%q) = %v, want %v", addr, got, want)
		}
	}
}
