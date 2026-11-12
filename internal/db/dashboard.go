package db

import (
	"context"
	"database/sql"
	"sort"
	"time"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

// ListCompletedPeriods returns the distinct statement periods that ended
// before today, newest first.
func (s *Store) ListCompletedPeriods(ctx context.Context, today string) ([]domain.Period, error) {
	if today == "" {
		today = parseNow().Format(domain.DateLayout)
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT DISTINCT period_start, period_end
		FROM imports
		WHERE period_start IS NOT NULL AND period_end IS NOT NULL
			AND period_end < ?
		ORDER BY period_end DESC, period_start DESC`, today)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Period{}
	for rows.Next() {
		var p domain.Period
		if err := rows.Scan(&p.Start, &p.End); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, p)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) LatestCompletedPeriod(ctx context.Context, today string) (*domain.Period, error) {
	periods, err := s.ListCompletedPeriods(ctx, today)
	if err != nil {
		return nil, err
	}
	if len(periods) == 0 {
		return nil, nil
	}
	return &periods[0], nil
}

// Dashboard builds the data for one statement period.
func (s *Store) Dashboard(ctx context.Context, start, end string) (domain.Dashboard, error) {
	if err := domain.ValidateDate(start, "period_start"); err != nil {
		return domain.Dashboard{}, err
	}
	if err := domain.ValidateDate(end, "period_end"); err != nil {
		return domain.Dashboard{}, err
	}
	if start > end {
		return domain.Dashboard{}, domain.Invalid("period", "period start is after period end")
	}
	startDate, _ := time.Parse(domain.DateLayout, start)
	endDate, _ := time.Parse(domain.DateLayout, end)
	months := calendarMonths(startDate, endDate)
	days := int(endDate.Sub(startDate).Hours()/24) + 1

	d := domain.Dashboard{
		Period:     &domain.Period{Start: start, End: end},
		Months:     months,
		Days:       days,
		Categories: []domain.CategorySpend{},
		Merchants:  []domain.MerchantSpend{},
		Recent:     []domain.Transaction{},
	}

	err := s.DB.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN amount_minor > 0 THEN amount_minor ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN amount_minor < 0 THEN -amount_minor ELSE 0 END), 0),
			COALESCE(SUM(amount_minor), 0),
			COUNT(*),
			COALESCE(SUM(CASE WHEN amount_minor < 0 THEN 1 ELSE 0 END), 0),
			COALESCE(-MIN(amount_minor), 0)
		FROM transactions
		WHERE deleted_at IS NULL AND excluded = 0
			AND posted_on >= ? AND posted_on <= ?`, start, end).
		Scan(&d.MoneyIn, &d.MoneyOut, &d.Net, &d.TransactionCount,
			&d.ExpenseCount, &d.LargestExpense)
	if err != nil {
		return domain.Dashboard{}, mapErr(err)
	}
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
		WHERE t.deleted_at IS NULL AND t.excluded = 0
			AND t.posted_on >= ? AND t.posted_on <= ?
			AND t.amount_minor < 0
		GROUP BY t.label_id
		ORDER BY SUM(-t.amount_minor) DESC, 2 ASC`, start, end)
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

	budgets := map[int64]domain.Budget{}
	rows, err = s.DB.QueryContext(ctx, `
		SELECT b.label_id, l.name, b.amount_minor
		FROM budgets b
		JOIN labels l ON l.id = b.label_id`)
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
				periodBudget := monthly * int64(months)
				remaining := periodBudget - row.spend
				c.MonthlyBudgetMinor = &monthly
				c.PeriodBudgetMinor = &periodBudget
				c.RemainingMinor = &remaining
				c.OverBudget = row.spend > periodBudget
				if c.OverBudget {
					c.OverBudgetByMinor = row.spend - periodBudget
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
		periodBudget := monthly * int64(months)
		remaining := periodBudget
		d.Categories = append(d.Categories, domain.CategorySpend{
			LabelID:            &id,
			LabelName:          b.LabelName,
			MonthlyBudgetMinor: &monthly,
			PeriodBudgetMinor:  &periodBudget,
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
		if totalSpend > 0 {
			c.SharePct = int((c.SpendMinor*100 + totalSpend/2) / totalSpend)
		}
		if c.MonthlyBudgetMinor != nil {
			d.BudgetCount++
			d.TotalBudgetMinor += *c.PeriodBudgetMinor
			d.BudgetedSpendMinor += c.SpendMinor
			if c.OverBudget {
				d.OverBudgetCount++
				d.OverBudgetMinor += c.SpendMinor - *c.PeriodBudgetMinor
			}
		} else {
			d.UnbudgetedSpendMinor += c.SpendMinor
		}
	}
	if d.TotalBudgetMinor > 0 {
		d.BudgetPct = int((d.BudgetedSpendMinor*100 + d.TotalBudgetMinor/2) / d.TotalBudgetMinor)
		if d.BudgetPct > 100 {
			d.BudgetPct = 100
		}
	}

	rows, err = s.DB.QueryContext(ctx, `
		SELECT payee, COALESCE(SUM(-amount_minor), 0), COUNT(*)
		FROM transactions
		WHERE deleted_at IS NULL AND excluded = 0
			AND posted_on >= ? AND posted_on <= ?
			AND amount_minor < 0
		GROUP BY payee
		ORDER BY SUM(-amount_minor) DESC, payee ASC
		LIMIT 5`, start, end)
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
		From: start, To: end, Excluded: &included, Limit: 5,
	})
	if err != nil {
		return domain.Dashboard{}, err
	}
	d.Recent = recent.Transactions

	return d, nil
}

func calendarMonths(start, end time.Time) int {
	return (end.Year()-start.Year())*12 + int(end.Month()-start.Month()) + 1
}
