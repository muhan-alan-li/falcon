package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/access"
	"github.com/muhan-alan-li/falcon/internal/api"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

const testSeed = `
INSERT INTO users (id, name, created_at) VALUES
    (1, 'Alex', '2026-01-01T00:00:00Z'),
    (2, 'Sam', '2026-01-01T00:00:00Z');
INSERT INTO user_emails (email, user_id, created_at) VALUES
    ('alex.work@example.com', 1, '2026-01-01T00:00:00Z'),
    ('alex.other@example.com', 1, '2026-01-01T00:00:00Z'),
    ('sam@example.com', 2, '2026-01-01T00:00:00Z');
`

const testEmail = "alex.work@example.com"

var testAllowedEmails = []string{testEmail, "alex.other@example.com", "sam@example.com"}

func newHandler(t *testing.T) (*db.Store, http.Handler) {
	t.Helper()
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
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
	return st, api.New(
		st,
		api.Options{DevUserEmail: testEmail, AllowedEmails: testAllowedEmails},
	)
}

// testUserID returns the test user.
func testUserID(t *testing.T, st *db.Store) int64 {
	t.Helper()
	user, err := st.UserByEmail(context.Background(), testEmail)
	if err != nil {
		t.Fatal(err)
	}
	return user.ID
}

func doJSON(
	t *testing.T,
	h http.Handler,
	method, path string,
	body any,
) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	return v
}

func doUpload(
	t *testing.T,
	h http.Handler,
	fields map[string]string,
	fileName string,
	data []byte,
) *httptest.ResponseRecorder {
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
	req := httptest.NewRequest("POST", "/api/v1/imports", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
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
		t.Fatalf("decode error: %v body=%s", err, rec.Body.String())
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
		t.Fatalf("decode error: %v body=%s", err, rec.Body.String())
	}
	return body.Error.Message
}

func mustAccount(t *testing.T, st *db.Store, name string) domain.Account {
	t.Helper()
	return mustAccountFormat(t, st, name, domain.FormatAmexCA)
}

func mustAccountFormat(t *testing.T, st *db.Store, name, format string) domain.Account {
	t.Helper()
	a, err := st.CreateAccount(context.Background(), domain.Account{
		UserID: testUserID(t, st),
		Name:   name, Type: domain.AccountCreditCard, Currency: "CAD",
		Format: format,
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func mustLabel(t *testing.T, st *db.Store, name string) domain.Label {
	t.Helper()
	l, err := st.CreateLabel(context.Background(), testUserID(t, st), name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func mustTx(t *testing.T, st *db.Store, tx domain.Transaction) domain.Transaction {
	t.Helper()
	got, err := st.CreateTransaction(context.Background(), tx)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func itoa(id int64) string {
	b, _ := json.Marshal(id)
	return string(b)
}

func TestHealth(t *testing.T) {
	_, h := newHandler(t)
	rec := doJSON(t, h, "GET", "/api/v1/health", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["status"] != "ok" {
		t.Fatalf("want ok got %q", out["status"])
	}
}

func TestAuthMeReturnsUserAndUsers(t *testing.T) {
	_, h := newHandler(t)
	rec := doJSON(t, h, "GET", "/api/v1/auth/me", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var session domain.Session
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if session.User.Name != "Alex" || session.User.Email != testEmail {
		t.Fatalf("unexpected user: %+v", session.User)
	}
	if len(session.Users) != 2 {
		t.Fatalf("want 2 users, got %+v", session.Users)
	}
	if session.Users[0].Name != "Alex" || session.Users[1].Name != "Sam" {
		t.Fatalf("unexpected users: %+v", session.Users)
	}
}

func TestAllowListAdmitsListedEmail(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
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
	h := api.New(st, api.Options{DevUserEmail: testEmail, AllowedEmails: []string{testEmail}})
	rec := doJSON(t, h, "GET", "/api/v1/auth/me", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestAllowListRejectsUnknownEmail proves the second gate blocks an email that
// is not on the list, even when the identity is valid.
func TestAllowListRejectsUnknownEmail(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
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
	const stranger = "stranger@example.com"
	h := api.New(st, api.Options{DevUserEmail: stranger, AllowedEmails: []string{testEmail}})
	rec := doJSON(t, h, "GET", "/api/v1/auth/me", nil)
	if rec.Code != 403 {
		t.Fatalf("want 403, got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "not_allowed" {
		t.Fatalf("want not_allowed, got %s", code)
	}
	// The refused email must not get a user record.
	if _, err := st.UserByEmail(context.Background(), stranger); !errors.Is(
		err,
		domain.ErrNotFound,
	) {
		t.Fatalf("refused email created a user: %v", err)
	}
}

// TestAllowListEmptyAdmitsNobody proves an empty list fails closed.
func TestAllowListEmptyAdmitsNobody(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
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
	h := api.New(st, api.Options{DevUserEmail: testEmail})
	rec := doJSON(t, h, "GET", "/api/v1/auth/me", nil)
	if rec.Code != 403 {
		t.Fatalf("want 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestAllowListCaseAndSpaceInsensitive proves the list normalizes entries.
func TestAllowListCaseAndSpaceInsensitive(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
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
	h := api.New(st, api.Options{
		DevUserEmail:  testEmail,
		AllowedEmails: []string{"  ALEX.WORK@Example.com  "},
	})
	rec := doJSON(t, h, "GET", "/api/v1/auth/me", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestVerifiedIdentityWithoutEmailIsNotDevUser proves a token that passes the
// signature check but carries no email does not become the development user.
func TestVerifiedIdentityWithoutEmailIsNotDevUser(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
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
	// The dev user is set and allow-listed on purpose: the test proves the
	// identity path wins over the dev fallback.
	h := api.New(st, api.Options{DevUserEmail: testEmail, AllowedEmails: []string{testEmail}})
	req := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	req = req.WithContext(access.WithIdentity(req.Context(), access.Identity{Email: ""}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("want 401, got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "unauthorized" {
		t.Fatalf("want unauthorized, got %s", code)
	}
}

// TestListedButUnprovisionedEmailIsRefused proves the app never creates a user
// on the request path. The allow-list admits the email, but no user record
// maps it, so the request fails and the database stays unchanged.
func TestListedButUnprovisionedEmailIsRefused(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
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
	before, err := st.ListUsers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	const unprovisioned = "new.person@example.com"
	h := api.New(st, api.Options{
		DevUserEmail:  unprovisioned,
		AllowedEmails: []string{unprovisioned},
	})
	rec := doJSON(t, h, "GET", "/api/v1/auth/me", nil)
	if rec.Code != 403 {
		t.Fatalf("want 403, got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "not_provisioned" {
		t.Fatalf("want not_provisioned, got %s", code)
	}
	// No user and no email row may appear.
	if _, err := st.UserByEmail(context.Background(), unprovisioned); !errors.Is(
		err,
		domain.ErrNotFound,
	) {
		t.Fatalf("the refused email got a user record: %v", err)
	}
	after, err := st.ListUsers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("user count changed from %d to %d", len(before), len(after))
	}
}

// TestSharedReadScopeIsLogged proves that a read for another user works and
// leaves one log line. A read for the caller stays silent.
func TestSharedReadScopeIsLogged(t *testing.T) {
	st, h := newHandler(t)
	sam, err := st.FindUserByName(context.Background(), "Sam")
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(
		slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})),
	)
	t.Cleanup(func() { slog.SetDefault(prev) })

	if rec := doJSON(t, h, "GET", "/api/v1/accounts", nil); rec.Code != 200 {
		t.Fatalf("own read: want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	if buf.Len() != 0 {
		t.Fatalf("own read must not log, got %q", buf.String())
	}

	rec := doJSON(t, h, "GET", "/api/v1/accounts?user_id="+itoa(sam.ID), nil)
	if rec.Code != 200 {
		t.Fatalf("foreign read: want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	out := buf.String()
	if !strings.Contains(out, "shared read scope") {
		t.Fatalf("foreign read must log, got %q", out)
	}
	if !strings.Contains(out, "viewer_user_id=1") || !strings.Contains(out, "scope_user_id=2") {
		t.Fatalf("log line must name both users, got %q", out)
	}
}

// TestExportCSVDefusesFormulas proves that a payee or memo that starts with a
// formula character cannot run code when the file opens in a spreadsheet.
func TestForeignUserReadAndWrite(t *testing.T) {
	st, h := newHandler(t)
	sam, err := st.FindUserByName(context.Background(), "Sam")
	if err != nil {
		t.Fatal(err)
	}
	rec := doJSON(t, h, "GET", "/api/v1/accounts?user_id="+itoa(sam.ID), nil)
	if rec.Code != 200 {
		t.Fatalf("read: want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, "POST", "/api/v1/accounts", map[string]any{
		"user_id": sam.ID, "name": "Amex", "type": "credit_card",
		"currency": "CAD", "format": "amex_ca",
	})
	if rec.Code != 403 {
		t.Fatalf("create: want 403 got %d: %s", rec.Code, rec.Body.String())
	}
	samAccount, err := st.CreateAccount(context.Background(), domain.Account{
		UserID: sam.ID, Name: "Sam Amex", Type: domain.AccountCreditCard,
		Currency: "CAD", Format: domain.FormatAmexCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	rec = doJSON(
		t,
		h,
		"GET",
		"/api/v1/dashboard?month=2026-10&account_id="+itoa(samAccount.ID),
		nil,
	)
	if rec.Code != 404 {
		t.Fatalf("dashboard: want 404 got %d: %s", rec.Code, rec.Body.String())
	}
	path := "/api/v1/dashboard?user_id=" + itoa(sam.ID) +
		"&month=2026-10&account_id=" + itoa(samAccount.ID)
	rec = doJSON(t, h, "GET", path, nil)
	if rec.Code != 200 {
		t.Fatalf("dashboard for Sam: want 200 got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCrossUserLabelIsRejected(t *testing.T) {
	st, h := newHandler(t)
	rec := doJSON(t, h, "POST", "/api/v1/labels", map[string]any{"name": "Food"})
	if rec.Code != 201 {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
	label := decode[domain.Label](t, rec)

	sam, err := st.FindUserByName(context.Background(), "Sam")
	if err != nil {
		t.Fatal(err)
	}
	account, err := st.CreateAccount(context.Background(), domain.Account{
		UserID: sam.ID, Name: "House Amex", Type: domain.AccountCreditCard,
		Currency: "CAD", Format: domain.FormatAmexCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateTransaction(context.Background(), domain.Transaction{
		AccountID: account.ID, PostedOn: "2026-10-28", AmountMinor: -1000,
		Payee: "Store", LabelID: &label.ID,
	})
	if err == nil {
		t.Fatal("a label of another user must fail")
	}
}

func TestUsersKeepDataApart(t *testing.T) {
	st, h := newHandler(t)
	sam, err := st.FindUserByName(context.Background(), "Sam")
	if err != nil {
		t.Fatal(err)
	}
	account, err := st.CreateAccount(context.Background(), domain.Account{
		UserID: sam.ID, Name: "House Amex", Type: domain.AccountCreditCard,
		Currency: "CAD", Format: domain.FormatAmexCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := st.CreateTransaction(context.Background(), domain.Transaction{
		AccountID: account.ID, PostedOn: "2026-10-28", AmountMinor: -1000,
		Payee: "Store",
	})
	if err != nil {
		t.Fatal(err)
	}

	rec := doJSON(t, h, "GET", "/api/v1/accounts?user_id="+itoa(sam.ID), nil)
	if got := decode[struct {
		Accounts []domain.Account `json:"accounts"`
	}](t, rec); len(got.Accounts) != 1 {
		t.Fatalf("Sam accounts: want 1, got %+v", got.Accounts)
	}
	rec = doJSON(t, h, "GET", "/api/v1/accounts", nil)
	if got := decode[struct {
		Accounts []domain.Account `json:"accounts"`
	}](t, rec); len(got.Accounts) != 0 {
		t.Fatalf("Alex accounts must stay empty: %+v", got.Accounts)
	}
	rec = doJSON(t, h, "GET", "/api/v1/transactions?user_id="+itoa(sam.ID), nil)
	if got := decode[domain.TransactionPage](t, rec); got.TotalCount != 1 {
		t.Fatalf("Sam transactions: want 1, got %+v", got)
	}
	rec = doJSON(t, h, "GET", "/api/v1/transactions", nil)
	if got := decode[domain.TransactionPage](t, rec); got.TotalCount != 0 {
		t.Fatalf("Alex transactions must stay empty: %+v", got)
	}
	rec = doJSON(
		t,
		h,
		"PATCH",
		"/api/v1/transactions/"+itoa(tx.ID),
		map[string]any{"payee": "Changed"},
	)
	if rec.Code != 403 {
		t.Fatalf("patch: want 403 got %d: %s", rec.Code, rec.Body.String())
	}
}
