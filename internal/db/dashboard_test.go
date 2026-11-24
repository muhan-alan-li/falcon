package db_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

func TestBudgetSetListReplaceAndDelete(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	_ = acct
	userID := testUserID(t, st)
	food, err := st.CreateLabel(ctx, userID, "Food")
	if err != nil {
		t.Fatal(err)
	}
	moved, err := st.CreateLabel(ctx, userID, "Transport")
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.SetBudget(ctx, food.ID, 20000)
	if err != nil {
		t.Fatal(err)
	}
	if b.AmountMinor != 20000 || b.LabelName != "Food" {
		t.Fatalf("unexpected budget: %+v", b)
	}
	list, err := st.ListBudgets(ctx, userID)
	if err != nil || len(list) != 1 {
		t.Fatalf("want one budget, got %+v %v", list, err)
	}
	if _, err := st.SetBudget(ctx, food.ID, -1); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("want validation error, got %v", err)
	}
	amounts := map[int64]*int64{food.ID: nil, moved.ID: ptrInt64(5000)}
	if err := st.ReplaceBudgets(ctx, amounts); err != nil {
		t.Fatal(err)
	}
	list, err = st.ListBudgets(ctx, userID)
	if err != nil || len(list) != 1 || list[0].LabelID != moved.ID ||
		list[0].AmountMinor != 5000 {
		t.Fatalf("unexpected budgets: %+v %v", list, err)
	}
	if err := st.DeleteBudget(ctx, moved.ID); err != nil {
		t.Fatal(err)
	}
	list, err = st.ListBudgets(ctx, userID)
	if err != nil || len(list) != 0 {
		t.Fatalf("want no budgets, got %+v %v", list, err)
	}
}

func ptrInt64(v int64) *int64 { return &v }

func TestDashboardBuildsSummaryCategoriesAndBudgets(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	userID := testUserID(t, st)
	food, err := st.CreateLabel(ctx, userID, "Food")
	if err != nil {
		t.Fatal(err)
	}
	transport, err := st.CreateLabel(ctx, userID, "Transport")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetBudget(ctx, food.ID, 10000); err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		date     string
		amount   int64
		payee    string
		label    *int64
		excluded bool
	}{
		{"2026-10-01", -10000, "Store A", &food.ID, false},
		{"2026-10-02", -5000, "Store B", &food.ID, false},
		{"2026-10-03", -2500, "Bus", &transport.ID, false},
		{"2026-10-04", 2000, "Refund", &food.ID, false},
		{"2026-10-05", -999, "Ignored", &food.ID, true},
		{"2026-10-06", -700, "Deleted", &food.ID, false},
	}
	for _, r := range rows {
		tx, err := st.CreateTransaction(ctx, domain.Transaction{
			AccountID: acct.ID, PostedOn: r.date, AmountMinor: r.amount,
			Payee: r.payee, LabelID: r.label, Excluded: r.excluded,
		})
		if err != nil {
			t.Fatal(err)
		}
		if r.payee == "Deleted" {
			if err := st.SoftDeleteTransaction(ctx, tx.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	d, err := st.Dashboard(ctx, userID, "2026-10", nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.Month != "2026-10" || d.Days != 31 {
		t.Fatalf("unexpected month data: %+v", d)
	}
	if d.MoneyOut != 17500 || d.MoneyIn != 2000 || d.Net != -15500 {
		t.Fatalf("unexpected cash flow: in=%d out=%d net=%d", d.MoneyIn, d.MoneyOut, d.Net)
	}
	if d.TransactionCount != 4 || d.ExpenseCount != 3 || d.LargestExpense != 10000 {
		t.Fatalf("unexpected counts: %+v", d)
	}
	if d.AverageDaily != 564 {
		t.Fatalf("want average 564, got %d", d.AverageDaily)
	}
	if len(d.Categories) != 2 {
		t.Fatalf("want 2 categories, got %+v", d.Categories)
	}
	foodRow := d.Categories[0]
	if foodRow.LabelName != "Food" || foodRow.SpendMinor != 13000 || !foodRow.OverBudget {
		t.Fatalf("unexpected food row: %+v", foodRow)
	}
	if foodRow.TransactionCount != 3 {
		t.Fatalf("want food transaction count 3, got %d", foodRow.TransactionCount)
	}
	if foodRow.MonthlyBudgetMinor == nil || *foodRow.MonthlyBudgetMinor != 10000 {
		t.Fatalf("unexpected food budget: %+v", foodRow)
	}
	if foodRow.RemainingMinor == nil || *foodRow.RemainingMinor != -3000 ||
		foodRow.OverBudgetByMinor != 3000 {
		t.Fatalf("unexpected food budget status: %+v", foodRow)
	}
	if d.TotalBudgetMinor != 10000 || d.BudgetedSpendMinor != 13000 ||
		d.UnbudgetedSpendMinor != 2500 {
		t.Fatalf("unexpected budget totals: %+v", d)
	}
	if d.OverBudgetCount != 1 || d.OverBudgetMinor != 3000 || d.BudgetPct != 100 {
		t.Fatalf("unexpected over budget data: %+v", d)
	}
	if len(d.Merchants) != 3 || d.Merchants[0].Payee != "Store A" {
		t.Fatalf("unexpected merchants: %+v", d.Merchants)
	}
	if len(d.Recent) != 4 {
		t.Fatalf("want 4 recent rows, got %d", len(d.Recent))
	}

	returns, err := st.CreateLabel(ctx, userID, "Returns")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetBudget(ctx, returns.ID, 1000); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateTransaction(ctx, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-11-01", AmountMinor: 500,
		Payee: "Refund Only", LabelID: &returns.ID,
	}); err != nil {
		t.Fatal(err)
	}
	d2, err := st.Dashboard(ctx, userID, "2026-11", nil)
	if err != nil {
		t.Fatal(err)
	}
	var returnsRow *domain.CategorySpend
	for i := range d2.Categories {
		if d2.Categories[i].LabelName == "Returns" {
			returnsRow = &d2.Categories[i]
			break
		}
	}
	if returnsRow == nil || returnsRow.SpendMinor != -500 || returnsRow.SharePct != 0 {
		t.Fatalf("unexpected refund-only category: %+v", d2.Categories)
	}
	if d2.BudgetPct != 0 || d2.BudgetedSpendMinor != -500 {
		t.Fatalf("unexpected refund-only budget data: %+v", d2)
	}
}

func TestDashboardSeparatesIncomeAndSpendLabels(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Chequing")
	userID := testUserID(t, st)
	food, err := st.CreateLabel(ctx, userID, "Food")
	if err != nil {
		t.Fatal(err)
	}
	salary, err := st.CreateLabelWithKind(ctx, userID, "Salary", domain.LabelKindIn)
	if err != nil {
		t.Fatal(err)
	}
	if food.Kind != domain.LabelKindOut || salary.Kind != domain.LabelKindIn {
		t.Fatalf("unexpected label kinds: %+v %+v", food, salary)
	}
	rows := []struct {
		amount int64
		label  *int64
	}{
		{-1000, &food.ID},
		{5000, &salary.ID},
		{2000, nil},
	}
	for i, row := range rows {
		if _, err := st.CreateTransaction(ctx, domain.Transaction{
			AccountID:   acct.ID,
			PostedOn:    fmt.Sprintf("2026-10-%02d", i+1),
			AmountMinor: row.amount,
			Payee:       "Row",
			LabelID:     row.label,
		}); err != nil {
			t.Fatal(err)
		}
	}
	d, err := st.Dashboard(ctx, userID, "2026-10", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Categories) != 1 || d.Categories[0].LabelName != "Food" ||
		d.Categories[0].SpendMinor != 1000 {
		t.Fatalf("unexpected spend categories: %+v", d.Categories)
	}
	if len(d.IncomeCategories) != 2 {
		t.Fatalf("want 2 income categories, got %+v", d.IncomeCategories)
	}
	if d.IncomeCategories[0].LabelName != "Salary" ||
		d.IncomeCategories[0].IncomeMinor != 5000 ||
		d.IncomeCategories[0].SharePct != 71 {
		t.Fatalf("unexpected salary income: %+v", d.IncomeCategories[0])
	}
	if d.IncomeCategories[1].LabelName != "Unlabeled" ||
		d.IncomeCategories[1].IncomeMinor != 2000 ||
		d.IncomeCategories[1].LabelID != nil {
		t.Fatalf("unexpected unlabeled income: %+v", d.IncomeCategories[1])
	}
	if _, err := st.SetBudget(ctx, salary.ID, 1000); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("want validation error for income budget, got %v", err)
	}
}

func TestDirectionFilterSelectsMoneyInAndOut(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Chequing")
	userID := testUserID(t, st)
	for i, amount := range []int64{500, -300, 200} {
		if _, err := st.CreateTransaction(ctx, domain.Transaction{
			AccountID:   acct.ID,
			PostedOn:    fmt.Sprintf("2026-10-%02d", i+1),
			AmountMinor: amount,
			Payee:       "Row",
		}); err != nil {
			t.Fatal(err)
		}
	}
	in, err := st.ListTransactions(ctx, domain.TransactionFilter{
		UserID: userID, Direction: domain.LabelKindIn,
	})
	if err != nil {
		t.Fatal(err)
	}
	if in.TotalCount != 2 || in.TotalMinor != 700 {
		t.Fatalf("unexpected money in page: %+v", in)
	}
	out, err := st.ListTransactions(ctx, domain.TransactionFilter{
		UserID: userID, Direction: domain.LabelKindOut,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.TotalCount != 1 || out.TotalMinor != -300 {
		t.Fatalf("unexpected money out page: %+v", out)
	}
}

func TestDashboardSplitsStatementPeriodByMonth(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	userID := acct.UserID
	if _, err := st.CreateTransaction(ctx, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-09-15", AmountMinor: -15000,
		Payee: "Store Sep",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateTransaction(ctx, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-10-02", AmountMinor: -2000,
		Payee: "Store Oct",
	}); err != nil {
		t.Fatal(err)
	}
	sep, err := st.Dashboard(ctx, userID, "2026-09", nil)
	if err != nil {
		t.Fatal(err)
	}
	if sep.MoneyOut != 15000 || sep.TransactionCount != 1 || len(sep.Recent) != 1 ||
		sep.Recent[0].Payee != "Store Sep" {
		t.Fatalf("unexpected september dashboard: %+v", sep)
	}
	oct, err := st.Dashboard(ctx, userID, "2026-10", nil)
	if err != nil {
		t.Fatal(err)
	}
	if oct.MoneyOut != 2000 || oct.TransactionCount != 1 || len(oct.Recent) != 1 ||
		oct.Recent[0].Payee != "Store Oct" {
		t.Fatalf("unexpected october dashboard: %+v", oct)
	}
}

func TestDashboardAccountFilter(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	a1 := mustAccount(t, st, "Amex")
	a2, err := st.CreateAccount(
		ctx,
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
	if _, err := st.CreateTransaction(ctx, domain.Transaction{
		AccountID: a1.ID, PostedOn: "2026-10-01", AmountMinor: -1000, Payee: "A1",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateTransaction(ctx, domain.Transaction{
		AccountID: a2.ID, PostedOn: "2026-10-02", AmountMinor: -2000, Payee: "A2",
	}); err != nil {
		t.Fatal(err)
	}
	d, err := st.Dashboard(ctx, a1.UserID, "2026-10", &a1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.MoneyOut != 1000 || d.TransactionCount != 1 || len(d.Recent) != 1 ||
		d.Recent[0].Payee != "A1" {
		t.Fatalf("unexpected filtered dashboard: %+v", d)
	}
}

func TestDashboardZeroBudgetStillCountsAsBudget(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	food, err := st.CreateLabel(ctx, acct.UserID, "Food")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetBudget(ctx, food.ID, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateTransaction(ctx, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-10-01", AmountMinor: -100,
		Payee: "Store", LabelID: &food.ID,
	}); err != nil {
		t.Fatal(err)
	}
	d, err := st.Dashboard(ctx, acct.UserID, "2026-10", nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.BudgetCount != 1 || d.TotalBudgetMinor != 0 || d.OverBudgetCount != 1 ||
		d.OverBudgetMinor != 100 {
		t.Fatalf("unexpected zero budget data: %+v", d)
	}
	if len(d.Categories) != 1 || d.Categories[0].MonthlyBudgetMinor == nil ||
		*d.Categories[0].MonthlyBudgetMinor != 0 {
		t.Fatalf("unexpected zero budget category: %+v", d.Categories)
	}
}

func TestLatestDashboardMonth(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	a1 := mustAccount(t, st, "Amex")
	a2, err := st.CreateAccount(
		ctx,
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
	if _, err := st.CreateTransaction(ctx, domain.Transaction{
		AccountID: a1.ID, PostedOn: "2026-08-15", AmountMinor: -100, Payee: "Old",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateTransaction(ctx, domain.Transaction{
		AccountID: a2.ID, PostedOn: "2026-10-02", AmountMinor: -100, Payee: "New",
	}); err != nil {
		t.Fatal(err)
	}
	month, err := st.LatestDashboardMonth(ctx, a1.UserID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if month != "2026-10" {
		t.Fatalf("want 2026-10, got %q", month)
	}
	month, err = st.LatestDashboardMonth(ctx, a1.UserID, &a1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if month != "2026-08" {
		t.Fatalf("want 2026-08, got %q", month)
	}
	months, err := st.DashboardMonths(ctx, a1.UserID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(months) != 2 || months[0] != "2026-10" || months[1] != "2026-08" {
		t.Fatalf("unexpected months: %v", months)
	}
	months, err = st.DashboardMonths(ctx, a1.UserID, &a1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(months) != 1 || months[0] != "2026-08" {
		t.Fatalf("unexpected account months: %v", months)
	}
	emptyStore := newStore(t)
	month, err = emptyStore.LatestDashboardMonth(ctx, testUserID(t, emptyStore), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(month) != 7 || month[4] != '-' {
		t.Fatalf("want current YYYY-MM, got %q", month)
	}
}
