package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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
	root := http.NewServeMux()
	root.Handle("/api/v1/", api.New(st))
	root.Handle("/", web.New(st))
	return fixture{handler: httpx.SameOriginGuard(root), store: st, cfg: cfg}
}

func (f fixture) seedAccount(t *testing.T) domain.Account {
	t.Helper()
	a, err := f.store.CreateAccount(context.Background(), domain.Account{
		Name:     "Amex",
		Type:     domain.AccountCreditCard,
		Currency: "CAD",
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
		ProfileName: "amex_ca",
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
		ProfileName: "amex_ca",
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
		if !strings.Contains(rec.Body.String(), "<html") {
			t.Fatalf("%s: full page is missing html", target)
		}
	}

	for _, target := range []string{"/static/htmx.min.js", "/static/app.css"} {
		rec := f.do(t, http.MethodGet, target, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", target, rec.Code)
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
