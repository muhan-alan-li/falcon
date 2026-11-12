package web

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

type periodOption struct {
	Start    string
	End      string
	Label    string
	Value    string
	Selected bool
}

type dashboardData struct {
	baseData
	D             domain.Dashboard
	HasPeriod     bool
	IsLatest      bool
	PeriodLabel   string
	PeriodOptions []periodOption
}

func (s *server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	today := time.Now().Format(domain.DateLayout)
	periods, err := s.st.ListCompletedPeriods(ctx, today)
	if err != nil {
		s.fail(w, err)
		return
	}

	data := dashboardData{
		baseData: baseData{Title: "Dashboard", Nav: "dashboard"},
		D: domain.Dashboard{
			Categories: []domain.CategorySpend{},
			Merchants:  []domain.MerchantSpend{},
			Recent:     []domain.Transaction{},
		},
	}
	for _, p := range periods {
		data.PeriodOptions = append(data.PeriodOptions, periodOption{
			Start: p.Start,
			End:   p.End,
			Label: formatPeriodLabel(p.Start, p.End),
			Value: p.Start + "|" + p.End,
		})
	}
	if len(periods) == 0 {
		s.render(w, http.StatusOK, "dashboard", data)
		return
	}

	selected := periods[0]
	if raw := strings.TrimSpace(r.URL.Query().Get("period")); raw != "" {
		parts := strings.SplitN(raw, "|", 2)
		if len(parts) != 2 {
			s.fail(w, domain.Invalid("period", "period is not valid"))
			return
		}
		selected = domain.Period{Start: parts[0], End: parts[1]}
		found := false
		for _, p := range periods {
			if p.Start == selected.Start && p.End == selected.End {
				found = true
				break
			}
		}
		if !found {
			s.fail(w, domain.Invalid("period", "period is not a completed statement period"))
			return
		}
	}
	d, err := s.st.Dashboard(ctx, selected.Start, selected.End)
	if err != nil {
		s.fail(w, err)
		return
	}
	data.D = d
	data.HasPeriod = true
	data.PeriodLabel = formatPeriodLabel(selected.Start, selected.End)
	data.IsLatest = selected.Start == periods[0].Start && selected.End == periods[0].End
	for i := range data.PeriodOptions {
		data.PeriodOptions[i].Selected = data.PeriodOptions[i].Start == selected.Start &&
			data.PeriodOptions[i].End == selected.End
	}
	s.render(w, http.StatusOK, "dashboard", data)
}

type budgetRow struct {
	ID                int64
	Name              string
	Count             int
	Amount            string
	HasBudget         bool
	HasPreview        bool
	SpendMinor        int64
	PeriodBudgetMinor int64
	BudgetPct         int
	OverBudget        bool
	OverByMinor       int64
}

type budgetsData struct {
	baseData
	Rows        []budgetRow
	Error       string
	Saved       bool
	HasPeriod   bool
	PeriodLabel string
}

func (s *server) handleBudgets(w http.ResponseWriter, r *http.Request) {
	s.renderBudgets(w, r, http.StatusOK, "", false, false)
}

func (s *server) handleSaveBudgets(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		s.renderBudgets(w, r, http.StatusBadRequest, "The form is not valid.", false, true)
		return
	}
	labels, err := s.st.ListLabels(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	amounts := make(map[int64]*int64, len(labels))
	for _, l := range labels {
		raw := strings.TrimSpace(r.PostFormValue("budget_" + strconv.FormatInt(l.ID, 10)))
		if raw == "" {
			amounts[l.ID] = nil
			continue
		}
		value, err := domain.ParseMoneyInput(raw)
		if err != nil {
			s.renderBudgets(w, r, http.StatusBadRequest, fmt.Sprintf("%s: %v", l.Name, err), false, true)
			return
		}
		if value < 0 {
			s.renderBudgets(w, r, http.StatusBadRequest, l.Name+": budget must be zero or more.", false, true)
			return
		}
		amount := value
		amounts[l.ID] = &amount
	}
	if err := s.st.ReplaceBudgets(ctx, amounts); err != nil {
		s.renderBudgets(w, r, statusFor(err), err.Error(), false, true)
		return
	}
	if isHTMX(r) {
		s.renderBudgets(w, r, http.StatusOK, "", true, true)
		return
	}
	http.Redirect(w, r, "/budgets", http.StatusSeeOther)
}

// renderBudgets renders the full page, or the form partial for HTMX.
// useForm keeps the values that the user sent after an error.
func (s *server) renderBudgets(w http.ResponseWriter, r *http.Request, status int, message string, saved, useForm bool) {
	rows, hasPeriod, periodLabel, err := s.budgetRows(r.Context(), r, useForm)
	if err != nil {
		s.fail(w, err)
		return
	}
	data := budgetsData{
		baseData:    baseData{Title: "Budgets", Nav: "budgets"},
		Rows:        rows,
		Error:       message,
		Saved:       saved,
		HasPeriod:   hasPeriod,
		PeriodLabel: periodLabel,
	}
	if isHTMX(r) {
		if status >= 400 {
			status = http.StatusOK
		}
		s.renderPartial(w, status, "budget-form", data)
		return
	}
	s.render(w, status, "budgets", data)
}

func (s *server) budgetRows(ctx context.Context, r *http.Request, useForm bool) ([]budgetRow, bool, string, error) {
	labels, err := s.st.ListLabels(ctx)
	if err != nil {
		return nil, false, "", err
	}
	budgets, err := s.st.ListBudgets(ctx)
	if err != nil {
		return nil, false, "", err
	}
	byLabel := make(map[int64]int64, len(budgets))
	for _, b := range budgets {
		byLabel[b.LabelID] = b.AmountMinor
	}
	today := time.Now().Format(domain.DateLayout)
	period, err := s.st.LatestCompletedPeriod(ctx, today)
	if err != nil {
		return nil, false, "", err
	}
	categories := map[int64]domain.CategorySpend{}
	periodLabel := ""
	hasPeriod := period != nil
	if period != nil {
		periodLabel = formatPeriodLabel(period.Start, period.End)
		d, err := s.st.Dashboard(ctx, period.Start, period.End)
		if err != nil {
			return nil, false, "", err
		}
		for _, c := range d.Categories {
			if c.LabelID != nil {
				categories[*c.LabelID] = c
			}
		}
	}
	rows := make([]budgetRow, 0, len(labels))
	for _, l := range labels {
		row := budgetRow{ID: l.ID, Name: l.Name, Count: l.TransactionCount}
		if amount, ok := byLabel[l.ID]; ok {
			row.Amount = domain.FormatMinor(amount)
			row.HasBudget = true
		}
		if useForm {
			if value, ok := r.PostForm["budget_"+strconv.FormatInt(l.ID, 10)]; ok {
				row.Amount = strings.TrimSpace(value[0])
			}
		}
		if c, ok := categories[l.ID]; ok && c.PeriodBudgetMinor != nil {
			row.HasPreview = true
			row.SpendMinor = c.SpendMinor
			row.PeriodBudgetMinor = *c.PeriodBudgetMinor
			row.OverBudget = c.OverBudget
			row.OverByMinor = c.OverBudgetByMinor
			if row.PeriodBudgetMinor > 0 {
				row.BudgetPct = int((c.SpendMinor*100 + row.PeriodBudgetMinor/2) / row.PeriodBudgetMinor)
			} else if c.SpendMinor > 0 {
				row.BudgetPct = 100
			}
			if row.BudgetPct > 100 {
				row.BudgetPct = 100
			}
		}
		rows = append(rows, row)
	}
	return rows, hasPeriod, periodLabel, nil
}

func formatPeriodLabel(start, end string) string {
	s, err1 := time.Parse(domain.DateLayout, start)
	e, err2 := time.Parse(domain.DateLayout, end)
	if err1 != nil || err2 != nil {
		return start + " – " + end
	}
	switch {
	case s.Year() == e.Year() && s.Month() == e.Month():
		return fmt.Sprintf("%s %d–%d, %d", s.Format("Jan"), s.Day(), e.Day(), s.Year())
	case s.Year() == e.Year():
		return fmt.Sprintf("%s %d – %s %d, %d", s.Format("Jan"), s.Day(), e.Format("Jan"), e.Day(), s.Year())
	default:
		return fmt.Sprintf("%s %d, %d – %s %d, %d",
			s.Format("Jan"), s.Day(), s.Year(), e.Format("Jan"), e.Day(), e.Year())
	}
}
