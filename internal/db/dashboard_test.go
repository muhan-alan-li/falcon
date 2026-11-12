package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

func addImport(t *testing.T, st *db.Store, accountID int64, sha, start, end string) {
	t.Helper()
	ctx := context.Background()
	_, err := st.CreateImport(ctx, domain.Import{
		AccountID:   accountID,
		FileName:    sha + ".csv",
		StoredPath:  "imports/" + sha + ".csv",
		SHA256:      sha,
		PeriodStart: &start,
		PeriodEnd:   &end,
		ImportedAt:  time.Now().UTC(),
	}, []domain.Transaction{{
		AccountID: accountID, PostedOn: start, AmountMinor: -1,
		Currency: "CAD", Payee: "Imported",
	}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBudgetSetListReplaceAndDelete(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	_ = acct
	food, err := st.CreateLabel(ctx, "Food")
	if err != nil {
		t.Fatal(err)
	}
	moved, err := st.CreateLabel(ctx, "Transport")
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
	list, err := st.ListBudgets(ctx)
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
	list, err = st.ListBudgets(ctx)
	if err != nil || len(list) != 1 || list[0].LabelID != moved.ID || list[0].AmountMinor != 5000 {
		t.Fatalf("unexpected budgets: %+v %v", list, err)
	}
	if err := st.DeleteBudget(ctx, moved.ID); err != nil {
		t.Fatal(err)
	}
	list, err = st.ListBudgets(ctx)
	if err != nil || len(list) != 0 {
		t.Fatalf("want no budgets, got %+v %v", list, err)
	}
}

func ptrInt64(v int64) *int64 { return &v }

func TestCompletedPeriods(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	addImport(t, st, acct.ID, "a", "2026-08-01", "2026-08-31")
	addImport(t, st, acct.ID, "b", "2026-09-01", "2026-09-30")
	addImport(t, st, acct.ID, "c", "2026-10-01", "2026-10-31")
	addImport(t, st, acct.ID, "d", "2026-11-01", "2026-11-30")
	periods, err := st.ListCompletedPeriods(ctx, "2026-11-12")
	if err != nil {
		t.Fatal(err)
	}
	if len(periods) != 3 {
		t.Fatalf("want 3 completed periods, got %d: %+v", len(periods), periods)
	}
	if periods[0].Start != "2026-10-01" || periods[0].End != "2026-10-31" {
		t.Fatalf("latest period is wrong: %+v", periods[0])
	}
	latest, err := st.LatestCompletedPeriod(ctx, "2026-11-12")
	if err != nil || latest == nil || latest.End != "2026-10-31" {
		t.Fatalf("unexpected latest: %+v %v", latest, err)
	}
	none, err := st.LatestCompletedPeriod(ctx, "2026-01-01")
	if err != nil || none != nil {
		t.Fatalf("want no period, got %+v %v", none, err)
	}
}

func TestDashboardBuildsSummaryCategoriesAndBudgets(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	food, err := st.CreateLabel(ctx, "Food")
	if err != nil {
		t.Fatal(err)
	}
	transport, err := st.CreateLabel(ctx, "Transport")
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
	d, err := st.Dashboard(ctx, "2026-10-01", "2026-10-31")
	if err != nil {
		t.Fatal(err)
	}
	if d.Period == nil || d.Days != 31 || d.Months != 1 {
		t.Fatalf("unexpected period data: %+v", d)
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
	if foodRow.LabelName != "Food" || foodRow.SpendMinor != 15000 || !foodRow.OverBudget {
		t.Fatalf("unexpected food row: %+v", foodRow)
	}
	if foodRow.PeriodBudgetMinor == nil || *foodRow.PeriodBudgetMinor != 10000 {
		t.Fatalf("unexpected food budget: %+v", foodRow)
	}
	if d.TotalBudgetMinor != 10000 || d.BudgetedSpendMinor != 15000 || d.UnbudgetedSpendMinor != 2500 {
		t.Fatalf("unexpected budget totals: %+v", d)
	}
	if d.OverBudgetCount != 1 || d.OverBudgetMinor != 5000 || d.BudgetPct != 100 {
		t.Fatalf("unexpected over budget data: %+v", d)
	}
	if len(d.Merchants) != 3 || d.Merchants[0].Payee != "Store A" {
		t.Fatalf("unexpected merchants: %+v", d.Merchants)
	}
	if len(d.Recent) != 4 {
		t.Fatalf("want 4 recent rows, got %d", len(d.Recent))
	}
}

func TestDashboardPeriodBudgetCoversCalendarMonths(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	food, err := st.CreateLabel(ctx, "Food")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetBudget(ctx, food.ID, 10000); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateTransaction(ctx, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-09-15", AmountMinor: -15000,
		Payee: "Store", LabelID: &food.ID,
	}); err != nil {
		t.Fatal(err)
	}
	d, err := st.Dashboard(ctx, "2026-09-01", "2026-10-31")
	if err != nil {
		t.Fatal(err)
	}
	if d.Months != 2 {
		t.Fatalf("want 2 months, got %d", d.Months)
	}
	if d.Categories[0].PeriodBudgetMinor == nil || *d.Categories[0].PeriodBudgetMinor != 20000 {
		t.Fatalf("want 20000 period budget, got %+v", d.Categories[0])
	}
	if d.Categories[0].OverBudget {
		t.Fatal("15000 spend must not be over a 20000 budget")
	}
}

func TestDashboardZeroBudgetStillCountsAsBudget(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	food, err := st.CreateLabel(ctx, "Food")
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
	d, err := st.Dashboard(ctx, "2026-10-01", "2026-10-31")
	if err != nil {
		t.Fatal(err)
	}
	if d.BudgetCount != 1 || d.TotalBudgetMinor != 0 || d.OverBudgetCount != 1 || d.OverBudgetMinor != 100 {
		t.Fatalf("unexpected zero budget data: %+v", d)
	}
}
