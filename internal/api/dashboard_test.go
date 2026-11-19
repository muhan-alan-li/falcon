package api_test

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

func TestDashboardAndBudgets(t *testing.T) {
	st, h := newHandler(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	food := mustLabel(t, st, "Food")
	if _, err := st.SetBudget(ctx, food.ID, 10000); err != nil {
		t.Fatal(err)
	}
	mustTx(t, st, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-10-15", AmountMinor: -15000,
		Payee: "Grocer", LabelID: &food.ID,
	})

	rec := doJSON(t, h, "GET", "/api/v1/dashboard?month=2026-10", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var d domain.Dashboard
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.Month != "2026-10" || d.MoneyOut != 15000 || len(d.Categories) != 1 {
		t.Fatalf("unexpected dashboard: %+v", d)
	}
	if d.Categories[0].OverBudgetByMinor != 5000 || d.OverBudgetCount != 1 {
		t.Fatalf("unexpected budget status: %+v", d.Categories[0])
	}

	rec = doJSON(t, h, "GET", "/api/v1/budgets", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d", rec.Code)
	}
	var budgets struct {
		Budgets []domain.Budget `json:"budgets"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &budgets); err != nil {
		t.Fatal(err)
	}
	if len(budgets.Budgets) != 1 || budgets.Budgets[0].AmountMinor != 10000 {
		t.Fatalf("unexpected budgets: %+v", budgets)
	}

	path := "/api/v1/budgets/" + strconv.FormatInt(food.ID, 10)
	rec = doJSON(t, h, "PUT", path, map[string]int64{"amount_minor": 20000})
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, "PUT", path, map[string]any{"amount_minor": nil})
	if rec.Code != 204 {
		t.Fatalf("want 204 got %d", rec.Code)
	}
	rec = doJSON(t, h, "PUT", path, map[string]int64{"amount_minor": -1})
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d", rec.Code)
	}
	rec = doJSON(t, h, "DELETE", path, nil)
	if rec.Code != 204 {
		t.Fatalf("want 204 got %d", rec.Code)
	}
}

func TestDashboardDefaultsToLatestMonth(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")
	mustTx(t, st, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-08-15", AmountMinor: -1000, Payee: "Old",
	})
	mustTx(t, st, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-10-15", AmountMinor: -2000, Payee: "New",
	})
	rec := doJSON(t, h, "GET", "/api/v1/dashboard", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var d domain.Dashboard
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.Month != "2026-10" || d.MoneyOut != 2000 {
		t.Fatalf("unexpected dashboard: %+v", d)
	}
	rec = doJSON(t, h, "GET", "/api/v1/dashboard/months", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var months struct {
		Months []string `json:"months"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &months); err != nil {
		t.Fatal(err)
	}
	if len(months.Months) != 2 || months.Months[0] != "2026-10" ||
		months.Months[1] != "2026-08" {
		t.Fatalf("unexpected months: %v", months.Months)
	}
}

func TestDashboardInvalidMonthAndAccount(t *testing.T) {
	_, h := newHandler(t)
	rec := doJSON(t, h, "GET", "/api/v1/dashboard?month=2026-13", nil)
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, "GET", "/api/v1/dashboard?account_id=0", nil)
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, "GET", "/api/v1/dashboard?account_id=abc", nil)
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDashboardAccountFilter(t *testing.T) {
	st, h := newHandler(t)
	a1 := mustAccount(t, st, "Amex")
	a2, err := st.CreateAccount(
		context.Background(),
		domain.Account{
			UserID:   a1.UserID,
			Name:     "Visa",
			Type:     domain.AccountCreditCard,
			Currency: "CAD",
			Format:   domain.FormatAmexCA,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	mustTx(
		t,
		st,
		domain.Transaction{
			AccountID:   a1.ID,
			PostedOn:    "2026-10-01",
			AmountMinor: -1000,
			Payee:       "A1",
		},
	)
	mustTx(
		t,
		st,
		domain.Transaction{
			AccountID:   a2.ID,
			PostedOn:    "2026-10-02",
			AmountMinor: -2000,
			Payee:       "A2",
		},
	)
	rec := doJSON(
		t,
		h,
		"GET",
		"/api/v1/dashboard?month=2026-10&account_id="+strconv.FormatInt(a1.ID, 10),
		nil,
	)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var d domain.Dashboard
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.MoneyOut != 1000 || d.TransactionCount != 1 {
		t.Fatalf("unexpected dashboard: %+v", d)
	}
}
