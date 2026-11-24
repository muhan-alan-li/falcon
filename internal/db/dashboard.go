package db

import (
	"context"
	"database/sql"
	"sort"
	"time"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

// LatestDashboardMonth returns the latest month with included transactions in
// one user. If accountID is not nil, it limits the search to that account.
// If no row exists, it returns the current month in YYYY-MM.
func (s *Store) LatestDashboardMonth(
	ctx context.Context,
	userID int64,
	accountID *int64,
) (string, error) {
	query := `
		SELECT MAX(posted_on)
		FROM transactions
		WHERE deleted_at IS NULL AND excluded = 0 AND needs_review = 0`
	args := []any{userID}
	query += ` AND account_id IN (SELECT id FROM accounts WHERE user_id = ?)`
	if accountID != nil {
		query += ` AND account_id = ?`
		args = append(args, *accountID)
	}
	var posted sql.NullString
	if err := s.DB.QueryRowContext(ctx, query, args...).Scan(&posted); err != nil {
		return "", mapErr(err)
	}
	if posted.Valid && len(posted.String) >= 7 {
		return posted.String[:7], nil
	}
	return parseNow().Format(domain.MonthLayout), nil
}

// DashboardMonths returns the months with included rows in one user. The
// order is newest first. If accountID is not nil, it limits the list to that
// account.
func (s *Store) DashboardMonths(
	ctx context.Context,
	userID int64,
	accountID *int64,
) ([]string, error) {
	query := `
		SELECT DISTINCT substr(posted_on, 1, 7) AS month
		FROM transactions
		WHERE deleted_at IS NULL AND excluded = 0 AND needs_review = 0
			AND account_id IN (SELECT id FROM accounts WHERE user_id = ?)`
	args := []any{userID}
	if accountID != nil {
		query += ` AND account_id = ?`
		args = append(args, *accountID)
	}
	query += ` ORDER BY month DESC`
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	months := []string{}
	for rows.Next() {
		var month string
		if err := rows.Scan(&month); err != nil {
			return nil, mapErr(err)
		}
		months = append(months, month)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr(err)
	}
	return months, nil
}

// Dashboard builds the data for one calendar month for one user.
func (s *Store) Dashboard(
	ctx context.Context,
	userID int64,
	month string,
	accountID *int64,
) (domain.Dashboard, error) {
	if err := domain.ValidateMonth(month); err != nil {
		return domain.Dashboard{}, err
	}
	start, _ := time.Parse(domain.MonthLayout, month)
	end := start.AddDate(0, 1, 0)
	firstDay := start.Format(domain.DateLayout)
	nextMonth := end.Format(domain.DateLayout)
	days := end.AddDate(0, 0, -1).Day()

	d := domain.Dashboard{
		Month:            month,
		Days:             days,
		Categories:       []domain.CategorySpend{},
		IncomeCategories: []domain.CategoryIncome{},
		Merchants:        []domain.MerchantSpend{},
		Recent:           []domain.Transaction{},
	}

	accountFilter := " AND account_id IN (SELECT id FROM accounts WHERE user_id = ?)"
	args := []any{firstDay, nextMonth, userID}
	if accountID != nil {
		accountFilter += " AND account_id = ?"
		args = append(args, *accountID)
	}

	var includesPending int
	err := s.DB.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN excluded = 0 AND needs_review = 0 AND amount_minor > 0 THEN amount_minor ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN excluded = 0 AND needs_review = 0 AND amount_minor < 0 THEN -amount_minor ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN excluded = 0 AND needs_review = 0 THEN amount_minor ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN excluded = 0 AND needs_review = 0 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN excluded = 0 AND needs_review = 0 AND amount_minor < 0 THEN 1 ELSE 0 END), 0),
			COALESCE(-MIN(CASE WHEN excluded = 0 AND needs_review = 0 THEN amount_minor END), 0),
			COALESCE(SUM(CASE WHEN needs_review = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(MAX(CASE WHEN pending = 1 THEN 1 ELSE 0 END), 0)
		FROM transactions
		WHERE deleted_at IS NULL
			AND posted_on >= ? AND posted_on < ?`+accountFilter, args...).
		Scan(&d.MoneyIn, &d.MoneyOut, &d.Net, &d.TransactionCount,
			&d.ExpenseCount, &d.LargestExpense, &d.NeedsReviewCount, &includesPending)
	if err != nil {
		return domain.Dashboard{}, mapErr(err)
	}
	d.IncludesPending = includesPending != 0
	if d.Days > 0 {
		d.AverageDaily = d.MoneyOut / int64(d.Days)
	}

	type spendRow struct {
		labelID *int64
		name    string
		spend   int64
		count   int
	}
	spendRows := []spendRow{}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT t.label_id, COALESCE(l.name, 'Unlabeled'),
			COALESCE(SUM(-t.amount_minor), 0), COUNT(*)
		FROM transactions t
		LEFT JOIN labels l ON l.id = t.label_id
		WHERE t.deleted_at IS NULL AND t.excluded = 0 AND t.needs_review = 0
			AND (l.kind = 'out' OR (t.label_id IS NULL AND t.amount_minor < 0))
			AND t.posted_on >= ? AND t.posted_on < ?`+accountFilter+`
		GROUP BY t.label_id
		ORDER BY SUM(-t.amount_minor) DESC, 2 ASC`, args...)
	if err != nil {
		return domain.Dashboard{}, mapErr(err)
	}
	for rows.Next() {
		var (
			labelID sql.NullInt64
			row     spendRow
		)
		if err := rows.Scan(&labelID, &row.name, &row.spend, &row.count); err != nil {
			rows.Close()
			return domain.Dashboard{}, mapErr(err)
		}
		if labelID.Valid {
			id := labelID.Int64
			row.labelID = &id
		}
		spendRows = append(spendRows, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return domain.Dashboard{}, mapErr(err)
	}
	rows.Close()

	type incomeRow struct {
		labelID *int64
		name    string
		income  int64
		count   int
	}
	incomeRows := []incomeRow{}
	rows, err = s.DB.QueryContext(ctx, `
		SELECT t.label_id, COALESCE(l.name, 'Unlabeled'),
			COALESCE(SUM(t.amount_minor), 0), COUNT(*)
		FROM transactions t
		LEFT JOIN labels l ON l.id = t.label_id
		WHERE t.deleted_at IS NULL AND t.excluded = 0 AND t.needs_review = 0
			AND (l.kind = 'in' OR (t.label_id IS NULL AND t.amount_minor > 0))
			AND t.posted_on >= ? AND t.posted_on < ?`+accountFilter+`
		GROUP BY t.label_id
		ORDER BY SUM(t.amount_minor) DESC, 2 ASC`, args...)
	if err != nil {
		return domain.Dashboard{}, mapErr(err)
	}
	for rows.Next() {
		var (
			labelID sql.NullInt64
			row     incomeRow
		)
		if err := rows.Scan(&labelID, &row.name, &row.income, &row.count); err != nil {
			rows.Close()
			return domain.Dashboard{}, mapErr(err)
		}
		if labelID.Valid {
			id := labelID.Int64
			row.labelID = &id
		}
		incomeRows = append(incomeRows, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return domain.Dashboard{}, mapErr(err)
	}
	rows.Close()

	var totalIncome int64
	for _, row := range incomeRows {
		totalIncome += row.income
	}
	for _, row := range incomeRows {
		c := domain.CategoryIncome{
			LabelID:          row.labelID,
			LabelName:        row.name,
			IncomeMinor:      row.income,
			TransactionCount: row.count,
		}
		if totalIncome > 0 {
			c.SharePct = int((row.income*100 + totalIncome/2) / totalIncome)
		}
		d.IncomeCategories = append(d.IncomeCategories, c)
	}

	budgets := map[int64]domain.Budget{}
	rows, err = s.DB.QueryContext(ctx, `
		SELECT b.label_id, l.name, b.amount_minor
		FROM budgets b
		JOIN labels l ON l.id = b.label_id
		WHERE l.user_id = ? AND l.kind = 'out'`, userID)
	if err != nil {
		return domain.Dashboard{}, mapErr(err)
	}
	for rows.Next() {
		var b domain.Budget
		if err := rows.Scan(&b.LabelID, &b.LabelName, &b.AmountMinor); err != nil {
			rows.Close()
			return domain.Dashboard{}, mapErr(err)
		}
		budgets[b.LabelID] = b
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return domain.Dashboard{}, mapErr(err)
	}
	rows.Close()

	var totalSpend int64
	seen := map[int64]bool{}
	for _, row := range spendRows {
		totalSpend += row.spend
		c := domain.CategorySpend{
			LabelID:          row.labelID,
			LabelName:        row.name,
			SpendMinor:       row.spend,
			TransactionCount: row.count,
		}
		if row.labelID != nil {
			seen[*row.labelID] = true
			if b, ok := budgets[*row.labelID]; ok {
				monthly := b.AmountMinor
				remaining := monthly - row.spend
				c.MonthlyBudgetMinor = &monthly
				c.RemainingMinor = &remaining
				c.OverBudget = row.spend > monthly
				if c.OverBudget {
					c.OverBudgetByMinor = row.spend - monthly
				}
			}
		}
		d.Categories = append(d.Categories, c)
	}
	for id, b := range budgets {
		if seen[id] {
			continue
		}
		monthly := b.AmountMinor
		remaining := monthly
		d.Categories = append(d.Categories, domain.CategorySpend{
			LabelID:            &id,
			LabelName:          b.LabelName,
			MonthlyBudgetMinor: &monthly,
			RemainingMinor:     &remaining,
		})
	}
	sort.SliceStable(d.Categories, func(i, j int) bool {
		if d.Categories[i].SpendMinor == d.Categories[j].SpendMinor {
			return d.Categories[i].LabelName < d.Categories[j].LabelName
		}
		return d.Categories[i].SpendMinor > d.Categories[j].SpendMinor
	})
	for i := range d.Categories {
		c := &d.Categories[i]
		if totalSpend > 0 && c.SpendMinor > 0 {
			c.SharePct = int((c.SpendMinor*100 + totalSpend/2) / totalSpend)
		}
		if c.MonthlyBudgetMinor != nil {
			d.BudgetCount++
			d.TotalBudgetMinor += *c.MonthlyBudgetMinor
			d.BudgetedSpendMinor += c.SpendMinor
			if c.OverBudget {
				d.OverBudgetCount++
				d.OverBudgetMinor += c.OverBudgetByMinor
			}
		} else {
			d.UnbudgetedSpendMinor += c.SpendMinor
		}
	}
	if d.TotalBudgetMinor > 0 {
		rounded := d.BudgetedSpendMinor*100 + d.TotalBudgetMinor/2
		d.BudgetPct = int(rounded / d.TotalBudgetMinor)
		if d.BudgetPct < 0 {
			d.BudgetPct = 0
		}
		if d.BudgetPct > 100 {
			d.BudgetPct = 100
		}
	}

	rows, err = s.DB.QueryContext(ctx, `
		SELECT payee, COALESCE(SUM(-amount_minor), 0), COUNT(*)
		FROM transactions
		WHERE deleted_at IS NULL AND excluded = 0 AND needs_review = 0
			AND posted_on >= ? AND posted_on < ?
			AND amount_minor < 0`+accountFilter+`
		GROUP BY payee
		ORDER BY SUM(-amount_minor) DESC, payee ASC
		LIMIT 3`, args...)
	if err != nil {
		return domain.Dashboard{}, mapErr(err)
	}
	for rows.Next() {
		var m domain.MerchantSpend
		if err := rows.Scan(&m.Payee, &m.SpendMinor, &m.TransactionCount); err != nil {
			rows.Close()
			return domain.Dashboard{}, mapErr(err)
		}
		d.Merchants = append(d.Merchants, m)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return domain.Dashboard{}, mapErr(err)
	}
	rows.Close()

	included := false
	recent, err := s.ListTransactions(ctx, domain.TransactionFilter{
		UserID:    userID,
		AccountID: accountID,
		From:      firstDay,
		To:        end.AddDate(0, 0, -1).Format(domain.DateLayout),
		Excluded:  &included,
		Limit:     5,
	})
	if err != nil {
		return domain.Dashboard{}, err
	}
	d.Recent = recent.Transactions

	return d, nil
}
