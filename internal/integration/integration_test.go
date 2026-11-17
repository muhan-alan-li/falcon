package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/api"
	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
	"github.com/muhan-alan-li/falcon/internal/httpx"
	"github.com/muhan-alan-li/falcon/internal/importer"
	"github.com/muhan-alan-li/falcon/internal/web"
)

const fixturePath = "../importer/testdata/amex_sample.csv"

type fixture struct {
	handler http.Handler
	store   *db.Store
	cfg     config.Config
}

const testSeed = `
INSERT INTO users (id, name, created_at) VALUES
    (1, 'Alex', '2026-01-01T00:00:00Z'),
    (2, 'Sam', '2026-01-01T00:00:00Z');
INSERT INTO user_emails (email, user_id, created_at) VALUES
    ('alex.work@example.com', 1, '2026-01-01T00:00:00Z'),
    ('alex.other@example.com', 1, '2026-01-01T00:00:00Z'),
    ('sam@example.com', 2, '2026-01-01T00:00:00Z');
INSERT INTO spaces (id, kind, name, created_at) VALUES
    (1, 'personal', 'Alex', '2026-01-01T00:00:00Z'),
    (2, 'personal', 'Sam', '2026-01-01T00:00:00Z'),
    (3, 'shared', 'Shared', '2026-01-01T00:00:00Z');
INSERT INTO space_members (space_id, user_id) VALUES
    (1, 1), (3, 1), (2, 2), (3, 2);
`

const testEmail = "alex.work@example.com"

func newFixture(t *testing.T) fixture {
	t.Helper()
	cfg := config.Config{DataDir: t.TempDir(), Addr: "127.0.0.1:0"}
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	st, err := db.Open(cfg.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := st.ApplyScript(context.Background(), testSeed); err != nil {
		t.Fatal(err)
	}
	root := http.NewServeMux()
	root.Handle("/api/v1/", api.New(st, api.Options{DevUserEmail: testEmail}))
	root.Handle("/", web.New())
	return fixture{handler: httpx.SameOriginGuard(root), store: st, cfg: cfg}
}

func (f fixture) seedAccount(t *testing.T) domain.Account {
	t.Helper()
	user, err := f.store.UserByEmail(context.Background(), testEmail)
	if err != nil {
		t.Fatal(err)
	}
	space, err := f.store.PersonalSpace(context.Background(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	a, err := f.store.CreateAccount(context.Background(), domain.Account{
		SpaceID:  space.ID,
		Name:     "Amex",
		Type:     domain.AccountCreditCard,
		Currency: "CAD",
		Format:   domain.FormatAmexCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (f fixture) importFixture(t *testing.T) importer.Result {
	t.Helper()
	f.seedAccount(t)
	res, err := importer.Run(context.Background(), f.store, f.cfg, importer.Options{
		FilePath:    fixturePath,
		AccountName: "Amex",
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (f fixture) do(t *testing.T, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func (f fixture) doUpload(t *testing.T, fields map[string]string, fileName string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for key, value := range fields {
		if err := mw.WriteField(key, value); err != nil {
			t.Fatal(err)
		}
	}
	fw, err := mw.CreateFormFile("file", fileName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/imports", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

type listResponse struct {
	Transactions  []domain.Transaction `json:"transactions"`
	TotalCount    int                  `json:"total_count"`
	IncludedCount int                  `json:"included_count"`
	TotalMinor    int64                `json:"total_minor"`
	Limit         int                  `json:"limit"`
	Offset        int                  `json:"offset"`
}

func decodeList(t *testing.T, rec *httptest.ResponseRecorder) listResponse {
	t.Helper()
	var got listResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode list: %v: %s", err, rec.Body.String())
	}
	return got
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error: %v: %s", err, rec.Body.String())
	}
	return body.Error.Code
}

func errorMessage(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error: %v: %s", err, rec.Body.String())
	}
	return body.Error.Message
}

func TestImportAndDuplicateRefusal(t *testing.T) {
	f := newFixture(t)
	res := f.importFixture(t)
	if res.ImportID == 0 {
		t.Fatal("import ID is zero")
	}
	if res.RowCount != 4 {
		t.Fatalf("want 4 rows, got %d", res.RowCount)
	}
	if len(res.SHA256) != 64 {
		t.Fatalf("want 64 hash characters, got %d", len(res.SHA256))
	}

	_, err := importer.Run(context.Background(), f.store, f.cfg, importer.Options{
		FilePath:    fixturePath,
		AccountName: "Amex",
	})
	var dup *importer.DuplicateError
	if !errors.As(err, &dup) {
		t.Fatalf("want DuplicateError, got %v", err)
	}
	if dup.SHA256 != res.SHA256 {
		t.Fatalf("want hash %s, got %s", res.SHA256, dup.SHA256)
	}
	if !strings.Contains(err.Error(), res.SHA256[:12]) {
		t.Fatalf("error does not name the short hash: %v", err)
	}
	if dup.FirstImportedAt.IsZero() {
		t.Fatal("first import date is zero")
	}

	rec := f.do(t, http.MethodGet, "/api/v1/transactions?limit=100", "", nil)
	got := decodeList(t, rec)
	if got.TotalCount != 4 {
		t.Fatalf("want 4 rows after refusal, got %d", got.TotalCount)
	}
}

func TestAPIList(t *testing.T) {
	f := newFixture(t)
	f.importFixture(t)

	rec := f.do(t, http.MethodGet, "/api/v1/transactions?limit=100", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("want application/json, got %q", ct)
	}
	got := decodeList(t, rec)
	if got.TotalCount != 4 {
		t.Fatalf("want total 4, got %d", got.TotalCount)
	}
	if len(got.Transactions) != 4 {
		t.Fatalf("want 4 rows, got %d", len(got.Transactions))
	}
	if got.TotalMinor != 92147 {
		t.Fatalf("want total_minor 92147, got %d", got.TotalMinor)
	}
	if got.Limit != 100 {
		t.Fatalf("want limit 100, got %d", got.Limit)
	}
	found := false
	for _, tx := range got.Transactions {
		if tx.Payee == "EXAMPLE COFFEE SHOP BURNABY" {
			found = true
		}
	}
	if !found {
		t.Fatal("imported payee not found in list")
	}
}

func TestLabelSetAndClear(t *testing.T) {
	f := newFixture(t)
	f.importFixture(t)

	rec := f.do(t, http.MethodGet, "/api/v1/transactions?limit=1", "", nil)
	list := decodeList(t, rec)
	if len(list.Transactions) != 1 {
		t.Fatalf("want 1 row, got %d", len(list.Transactions))
	}
	txID := list.Transactions[0].ID

	rec = f.do(t, http.MethodPost, "/api/v1/labels", `{"name":"Food"}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("want 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var label domain.Label
	if err := json.Unmarshal(rec.Body.Bytes(), &label); err != nil {
		t.Fatal(err)
	}

	txPath := "/api/v1/transactions/" + strconv.FormatInt(txID, 10)
	rec = f.do(t, http.MethodPatch, txPath, `{"label_id":`+strconv.FormatInt(label.ID, 10)+`}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var tx domain.Transaction
	if err := json.Unmarshal(rec.Body.Bytes(), &tx); err != nil {
		t.Fatal(err)
	}
	if tx.LabelID == nil || *tx.LabelID != label.ID {
		t.Fatalf("want label %d, got %v", label.ID, tx.LabelID)
	}
	if tx.LabelName == nil || *tx.LabelName != "Food" {
		t.Fatalf("want label name Food, got %v", tx.LabelName)
	}

	rec = f.do(t, http.MethodGet, "/api/v1/transactions?label_id="+strconv.FormatInt(label.ID, 10), "", nil)
	if got := decodeList(t, rec); got.TotalCount != 1 {
		t.Fatalf("want 1 labelled row, got %d", got.TotalCount)
	}

	rec = f.do(t, http.MethodPatch, txPath, `{"label_id":null}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	tx = domain.Transaction{}
	if err := json.Unmarshal(rec.Body.Bytes(), &tx); err != nil {
		t.Fatal(err)
	}
	if tx.LabelID != nil || tx.LabelName != nil {
		t.Fatalf("want cleared label, got %v %v", tx.LabelID, tx.LabelName)
	}

	rec = f.do(t, http.MethodGet, "/api/v1/transactions?unlabeled=1", "", nil)
	if got := decodeList(t, rec); got.TotalCount != 4 {
		t.Fatalf("want 4 unlabelled rows, got %d", got.TotalCount)
	}
}

func TestFormatsEndpoint(t *testing.T) {
	f := newFixture(t)
	rec := f.do(t, http.MethodGet, "/api/v1/formats", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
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
	if out.Formats[0].ID != domain.FormatAmexCA || out.Formats[1].ID != domain.FormatWealthsimpleCA {
		t.Fatalf("unexpected formats: %+v", out.Formats)
	}
}

func TestUploadImportThroughAPI(t *testing.T) {
	f := newFixture(t)
	user, err := f.store.UserByEmail(context.Background(), testEmail)
	if err != nil {
		t.Fatal(err)
	}
	space, err := f.store.PersonalSpace(context.Background(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	acct, err := f.store.CreateAccount(context.Background(), domain.Account{
		SpaceID:  space.ID,
		Name:     "Chequing",
		Type:     domain.AccountChequing,
		Currency: "CAD",
		Format:   domain.FormatWealthsimpleCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("transaction_date,transaction_time,account_number,account_type,transaction_type,transaction_sub_type,status,payee,payee_email,amount,currency,notes\n" +
		"2026-10-02,13:58:29,00000000,Chequing,Prepaid Card,Purchase,Completed,FAKE SHOP,,-12.34,CAD,\n" +
		"2026-10-03,09:00:00,00000000,Chequing,Deposit,E Transfer Funding,Completed,,friend@example.com,100.00,CAD,\n")
	fields := map[string]string{
		"account_id":   strconv.FormatInt(acct.ID, 10),
		"period_start": "2026-10-01",
		"period_end":   "2026-10-31",
	}
	rec := f.doUpload(t, fields, "statement.csv", data)
	if rec.Code != http.StatusCreated {
		t.Fatalf("want 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Import   domain.Import `json:"import"`
		RowCount int           `json:"row_count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.RowCount != 2 || out.Import.Format != domain.FormatWealthsimpleCA {
		t.Fatalf("unexpected import: %+v", out)
	}

	rec = f.doUpload(t, fields, "statement.csv", data)
	if rec.Code != http.StatusConflict {
		t.Fatalf("want 409, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = f.do(t, http.MethodGet, "/api/v1/transactions?limit=100", "", nil)
	got := decodeList(t, rec)
	if got.TotalCount != 2 {
		t.Fatalf("want 2 rows, got %d", got.TotalCount)
	}
}

func TestUploadImportErrors(t *testing.T) {
	f := newFixture(t)
	user, err := f.store.UserByEmail(context.Background(), testEmail)
	if err != nil {
		t.Fatal(err)
	}
	space, err := f.store.PersonalSpace(context.Background(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	acct, err := f.store.CreateAccount(context.Background(), domain.Account{
		SpaceID:  space.ID,
		Name:     "Chequing",
		Type:     domain.AccountChequing,
		Currency: "CAD",
		Format:   domain.FormatWealthsimpleCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	header := "transaction_date,transaction_time,account_number,account_type,transaction_type,transaction_sub_type,status,payee,payee_email,amount,currency,notes\n"
	good := []byte(header +
		"2026-10-02,13:58:29,00000000,Chequing,Prepaid Card,Purchase,Completed,FAKE SHOP,,-12.34,CAD,\n")
	parseFailure := []byte(header +
		"2026-10-02,13:58:29,00000000,Chequing,Prepaid Card,Purchase,Completed,FAKE SHOP,,bad,CAD,\n")
	validFields := map[string]string{
		"account_id":   strconv.FormatInt(acct.ID, 10),
		"period_start": "2026-10-01",
		"period_end":   "2026-10-31",
	}

	cases := []struct {
		name         string
		fields       map[string]string
		data         []byte
		wantCode     string
		wantMessages []string
	}{
		{
			name: "bad period",
			fields: map[string]string{
				"account_id":   strconv.FormatInt(acct.ID, 10),
				"period_start": "2026-10-31",
				"period_end":   "2026-10-01",
			},
			data:     good,
			wantCode: "validation_error",
		},
		{
			name: "unknown account",
			fields: map[string]string{
				"account_id":   "9999",
				"period_start": "2026-10-01",
				"period_end":   "2026-10-31",
			},
			data:     good,
			wantCode: "validation_error",
		},
		{
			name:         "parse failure",
			fields:       validFields,
			data:         parseFailure,
			wantCode:     "import_failed",
			wantMessages: []string{"statement.csv", "line 2", "amount"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := f.doUpload(t, c.fields, "statement.csv", c.data)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("want 400, got %d: %s", rec.Code, rec.Body.String())
			}
			if code := errorCode(t, rec); code != c.wantCode {
				t.Fatalf("code = %q; want %q", code, c.wantCode)
			}
			msg := errorMessage(t, rec)
			for _, want := range c.wantMessages {
				if !strings.Contains(msg, want) {
					t.Fatalf("message does not contain %q: %s", want, msg)
				}
			}
		})
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/imports", strings.NewReader("x"))
	req.ContentLength = (64 << 20) + 1
	req.Header.Set("Content-Type", "multipart/form-data; boundary=test")
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("want 413, got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "file_too_large" {
		t.Fatalf("code = %q; want file_too_large", code)
	}
}

func TestWebPageStatus(t *testing.T) {
	f := newFixture(t)
	f.importFixture(t)

	for _, target := range []string{"/dashboard", "/transactions", "/labels", "/budgets", "/accounts", "/reports", "/imports"} {
		rec := f.do(t, http.MethodGet, target, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", target, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Fatalf("%s: want text/html, got %q", target, ct)
		}
		if !strings.Contains(rec.Body.String(), `<div id="root"></div>`) {
			t.Fatalf("%s: client root is missing", target)
		}
	}

	index := f.do(t, http.MethodGet, "/transactions", "", nil).Body.String()
	assets := regexp.MustCompile(`(?:src|href)="(/assets/[^"]+)"`).FindAllStringSubmatch(index, -1)
	if len(assets) < 2 {
		t.Fatalf("want script and style assets, got %d", len(assets))
	}
	for _, match := range assets {
		rec := f.do(t, http.MethodGet, match[1], "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", match[1], rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
			t.Fatalf("%s: want immutable cache, got %q", match[1], got)
		}
	}
}

func TestCrossOriginMutationRefused(t *testing.T) {
	f := newFixture(t)

	rec := f.do(t, http.MethodPost, "/api/v1/labels", `{"name":"Food"}`,
		map[string]string{"Origin": "http://evil.example"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d: %s", rec.Code, rec.Body.String())
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/labels", strings.NewReader(`{"name":"Food"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+req.Host)
	rec = httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("want 201 for same origin, got %d: %s", rec.Code, rec.Body.String())
	}
}
