package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

type dashboardResponse struct {
	domain.Dashboard
	Periods []domain.Period `json:"periods"`
}

func (a *api) dashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	today := time.Now().Format(domain.DateLayout)
	periods, err := a.st.ListCompletedPeriods(ctx, today)
	if err != nil {
		writeError(w, err)
		return
	}
	start := strings.TrimSpace(r.URL.Query().Get("period_start"))
	end := strings.TrimSpace(r.URL.Query().Get("period_end"))
	if (start == "") != (end == "") {
		writeError(w, domain.Invalid("period", "period_start and period_end are both required"))
		return
	}
	d := domain.Dashboard{
		Categories: []domain.CategorySpend{},
		Merchants:  []domain.MerchantSpend{},
		Recent:     []domain.Transaction{},
	}
	if start == "" {
		if len(periods) > 0 {
			start, end = periods[0].Start, periods[0].End
		}
	}
	if start != "" {
		d, err = a.st.Dashboard(ctx, start, end)
		if err != nil {
			writeError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, dashboardResponse{Dashboard: d, Periods: periods})
}

func (a *api) listBudgets(w http.ResponseWriter, r *http.Request) {
	budgets, err := a.st.ListBudgets(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"budgets": budgets})
}

type budgetRequest struct {
	AmountMinor *int64 `json:"amount_minor"`
}

func (a *api) setBudget(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var req budgetRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if req.AmountMinor == nil {
		if err := a.st.DeleteBudget(r.Context(), id); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	budget, err := a.st.SetBudget(r.Context(), id, *req.AmountMinor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, budget)
}

func (a *api) deleteBudget(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := a.st.DeleteBudget(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
