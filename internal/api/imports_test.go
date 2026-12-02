package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

const wealthsimpleHeader = "transaction_date,transaction_time,account_number,account_type,transaction_type,transaction_sub_type,status,payee,payee_email,amount,currency,notes\n"

func wealthsimpleCSV(rows ...string) []byte {
	var b strings.Builder
	b.WriteString(wealthsimpleHeader)
	for _, row := range rows {
		b.WriteString(row)
		b.WriteString("\n")
	}
	return []byte(b.String())
}

func TestListFormats(t *testing.T) {
	_, h := newHandler(t)
	rec := doJSON(t, h, "GET", "/api/v1/formats", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Formats []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"formats"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Formats) != 2 {
		t.Fatalf("want 2 formats, got %+v", out.Formats)
	}
	if out.Formats[0].ID != domain.FormatAmexCA || out.Formats[0].Label != "Amex Canada" {
		t.Fatalf("unexpected first format: %+v", out.Formats[0])
	}
	if out.Formats[1].ID != domain.FormatWealthsimpleCA ||
		out.Formats[1].Label != "Wealthsimple Canada" {
		t.Fatalf("unexpected second format: %+v", out.Formats[1])
	}
}

func TestImportUpload(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "Chequing", domain.FormatWealthsimpleCA)
	data := wealthsimpleCSV(
		"2026-10-02,13:58:29,00000000,Chequing,Prepaid Card,Purchase,Completed,FAKE SHOP,,-12.34,CAD,note",
		"2026-10-03,09:00:00,00000000,Chequing,Deposit,E Transfer Funding,Completed,,friend@example.com,100.00,CAD,",
	)
	rec := doUpload(t, h, map[string]string{
		"account_id":   itoa(acct.ID),
		"period_start": "2026-10-01",
		"period_end":   "2026-10-31",
	}, "statement.csv", data)
	if rec.Code != 201 {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Import   domain.Import `json:"import"`
		RowCount int           `json:"row_count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.RowCount != 2 || out.Import.RowCount != 2 {
		t.Fatalf("unexpected row count: %+v", out)
	}
	if out.Import.AccountID != acct.ID || out.Import.Format != domain.FormatWealthsimpleCA {
		t.Fatalf("unexpected import: %+v", out.Import)
	}
	if out.Import.FileName != "statement.csv" {
		t.Fatalf("file name = %q; want statement.csv", out.Import.FileName)
	}
	if out.Import.PeriodStart == nil || *out.Import.PeriodStart != "2026-10-01" {
		t.Fatalf("unexpected period start: %+v", out.Import.PeriodStart)
	}
	if out.Import.PeriodEnd == nil || *out.Import.PeriodEnd != "2026-10-31" {
		t.Fatalf("unexpected period end: %+v", out.Import.PeriodEnd)
	}

	rec = doJSON(t, h, "GET", "/api/v1/transactions", nil)
	page := decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 2 {
		t.Fatalf("want 2 transactions, got %+v", page)
	}
}

func TestImportDuplicateHash(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "Chequing", domain.FormatWealthsimpleCA)
	data := wealthsimpleCSV(
		"2026-10-02,13:58:29,00000000,Chequing,Prepaid Card,Purchase,Completed,FAKE SHOP,,-12.34,CAD,",
	)
	fields := map[string]string{
		"account_id":   itoa(acct.ID),
		"period_start": "2026-10-01",
		"period_end":   "2026-10-31",
	}
	rec := doUpload(t, h, fields, "statement.csv", data)
	if rec.Code != 201 {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doUpload(t, h, fields, "statement.csv", data)
	if rec.Code != 409 {
		t.Fatalf("want 409 got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "duplicate_hash" {
		t.Fatalf("code = %q; want duplicate_hash", code)
	}
	msg := errorMessage(t, rec)
	for _, want := range []string{"statement.csv", "Chequing", "sha256"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message does not contain %q: %s", want, msg)
		}
	}

	rec = doJSON(t, h, "GET", "/api/v1/transactions", nil)
	page := decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 1 {
		t.Fatalf("want 1 transaction after refusal, got %+v", page)
	}
}

func TestImportBadPeriod(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "Chequing", domain.FormatWealthsimpleCA)
	data := wealthsimpleCSV(
		"2026-10-02,13:58:29,00000000,Chequing,Prepaid Card,Purchase,Completed,FAKE SHOP,,-12.34,CAD,",
	)
	cases := []map[string]string{
		{
			"account_id":   itoa(acct.ID),
			"period_start": "2026-10-31",
			"period_end":   "2026-10-01",
		},
		{
			"account_id":   itoa(acct.ID),
			"period_start": "2026-13-01",
			"period_end":   "2026-10-31",
		},
	}
	for _, fields := range cases {
		rec := doUpload(t, h, fields, "statement.csv", data)
		if rec.Code != 400 {
			t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
		}
		if code := errorCode(t, rec); code != "validation_error" {
			t.Fatalf("code = %q; want validation_error", code)
		}
	}
}

func TestImportUnknownAccount(t *testing.T) {
	_, h := newHandler(t)
	data := wealthsimpleCSV(
		"2026-10-02,13:58:29,00000000,Chequing,Prepaid Card,Purchase,Completed,FAKE SHOP,,-12.34,CAD,",
	)
	rec := doUpload(t, h, map[string]string{
		"account_id":   "9999",
		"period_start": "2026-10-01",
		"period_end":   "2026-10-31",
	}, "statement.csv", data)
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "validation_error" {
		t.Fatalf("code = %q; want validation_error", code)
	}
}

func TestImportParseFailure(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "Chequing", domain.FormatWealthsimpleCA)
	data := wealthsimpleCSV(
		"2026-10-02,13:58:29,00000000,Chequing,Prepaid Card,Purchase,Completed,FAKE SHOP,,bad,CAD,",
	)
	rec := doUpload(t, h, map[string]string{
		"account_id":   itoa(acct.ID),
		"period_start": "2026-10-01",
		"period_end":   "2026-10-31",
	}, "statement.csv", data)
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "import_failed" {
		t.Fatalf("code = %q; want import_failed", code)
	}
	msg := errorMessage(t, rec)
	for _, want := range []string{"statement.csv", "line 2", "amount"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message does not contain %q: %s", want, msg)
		}
	}
	rec = doJSON(t, h, "GET", "/api/v1/transactions", nil)
	page := decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 0 {
		t.Fatalf("parse failure wrote rows: %+v", page)
	}
}

func TestImportRejectsUnsupportedFile(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "Chequing", domain.FormatWealthsimpleCA)
	rec := doUpload(t, h, map[string]string{
		"account_id":   itoa(acct.ID),
		"period_start": "2026-10-01",
		"period_end":   "2026-10-31",
	}, "statement.txt", []byte("x"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "validation_error" {
		t.Fatalf("code = %q; want validation_error", code)
	}
	if msg := errorMessage(t, rec); !strings.Contains(msg, ".csv or .pdf") {
		t.Fatalf("message does not name the file types: %s", msg)
	}
}

func TestImportPDFCallsScript(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-python")
	argsFile := filepath.Join(dir, "args")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argsFile + "\nexit 0\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BUDGET_PDF_IMPORT_PYTHON", script)

	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "RBC Visa", domain.FormatAmexCA)
	rec := doUpload(t, h, map[string]string{
		"account_id":   itoa(acct.ID),
		"period_start": "2026-10-01",
		"period_end":   "2026-10-31",
	}, "Visa Statement.pdf", []byte("%PDF-1.4 fake"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}

	raw, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	args := string(raw)
	for _, want := range []string{
		"--account-id", itoa(acct.ID),
		"--from", "2026-10-01",
		"--to", "2026-10-31",
		"--db", st.Path,
		"--user", "Alex",
		"--apply",
		".pdf",
	} {
		if !strings.Contains(args, want) {
			t.Fatalf("script arguments do not contain %q:\n%s", want, args)
		}
	}

	rec = doJSON(t, h, "GET", "/api/v1/transactions", nil)
	page := decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 0 {
		t.Fatalf("the stub script wrote rows: %+v", page)
	}
}

func TestImportOversize(t *testing.T) {
	_, h := newHandler(t)
	req := httptest.NewRequest("POST", "/api/v1/imports", strings.NewReader("x"))
	req.ContentLength = (64 << 20) + 1
	req.Header.Set("Content-Type", "multipart/form-data; boundary=test")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("want 413 got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "file_too_large" {
		t.Fatalf("code = %q; want file_too_large", code)
	}
}

// stubPDFPython writes a shell script that records its arguments and
// environment, then returns the output file paths.
func stubPDFPython(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-python")
	argsFile := filepath.Join(dir, "args")
	envFile := filepath.Join(dir, "env")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argsFile +
		"\nenv > " + envFile + "\nexit 0\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BUDGET_PDF_IMPORT_PYTHON", script)
	return argsFile, envFile
}

func visaPDFFields(t *testing.T, accountID int64) map[string]string {
	t.Helper()
	return map[string]string{
		"account_id":   itoa(accountID),
		"period_start": "2026-09-16",
		"period_end":   "2026-10-15",
	}
}

func samplePDFPath() string {
	if path := os.Getenv("BUDGET_VISA_PDF"); path != "" {
		return path
	}
	return "../../samples/visa.pdf"
}

func TestImportAcceptsRBCVisaPDF(t *testing.T) {
	data, err := os.ReadFile(samplePDFPath())
	if err != nil {
		t.Skipf("sample PDF is not available: %v", err)
	}
	stubPDFPython(t)
	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "RBC Visa", domain.FormatAmexCA)
	rec := doUpload(t, h, visaPDFFields(t, acct.ID), "Visa Statement.pdf", data)
	if rec.Code != http.StatusCreated {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestImportRejectsNonPDF(t *testing.T) {
	stubPDFPython(t)
	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "RBC Visa", domain.FormatAmexCA)
	rec := doUpload(t, h, visaPDFFields(t, acct.ID), "Visa.pdf", []byte("not a pdf"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "validation_error" {
		t.Fatalf("code = %q; want validation_error", code)
	}
	if msg := errorMessage(t, rec); !strings.Contains(msg, "not a PDF") {
		t.Fatalf("message does not name the file type: %s", msg)
	}
}

func TestImportRejectsPDFActiveContent(t *testing.T) {
	data := []byte("%PDF-1.4\n1 0 obj\n<< /S /JavaScript /JS (app.alert(1)) >>\n%%EOF\n")
	stubPDFPython(t)
	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "RBC Visa", domain.FormatAmexCA)
	rec := doUpload(t, h, visaPDFFields(t, acct.ID), "Visa.pdf", data)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "validation_error" {
		t.Fatalf("code = %q; want validation_error", code)
	}
	if msg := errorMessage(t, rec); !strings.Contains(msg, "active content") {
		t.Fatalf("message does not name the cause: %s", msg)
	}
}

func TestImportRejectsBinaryCSV(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "Chequing", domain.FormatWealthsimpleCA)
	rec := doUpload(t, h, map[string]string{
		"account_id":   itoa(acct.ID),
		"period_start": "2026-10-01",
		"period_end":   "2026-10-31",
	}, "statement.csv", []byte("a,b\x00c\n"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
	if msg := errorMessage(t, rec); !strings.Contains(msg, "NUL") {
		t.Fatalf("message does not name the cause: %s", msg)
	}
}

func TestImportPDFHidesServerSecrets(t *testing.T) {
	argsFile, envFile := stubPDFPython(t)
	t.Setenv("BUDGET_PLAID_SECRET", "top-secret-value")
	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "RBC Visa", domain.FormatAmexCA)
	rec := doUpload(t, h, visaPDFFields(t, acct.ID), "Visa.pdf", []byte("%PDF-1.4 fake"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(argsFile); err != nil {
		t.Fatalf("the script did not run: %v", err)
	}
	env, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(env), "top-secret-value") {
		t.Fatal("the PDF script inherited the Plaid secret")
	}
	if !strings.Contains(string(env), "BUDGET_DATA_DIR=") {
		t.Fatal("the PDF script has no data dir")
	}
}
