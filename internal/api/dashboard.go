package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

func (a *api) dashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, ok := a.readUser(w, r)
	if !ok {
		return
	}
	accountID, ok := a.dashboardAccount(w, r, userID)
	if !ok {
		return
	}
	month := strings.TrimSpace(r.URL.Query().Get("month"))
	if month == "" {
		var err error
		month, err = a.st.LatestDashboardMonth(ctx, userID, accountID)
		if err != nil {
			writeError(w, err)
			return
		}
	}
	d, err := a.st.Dashboard(ctx, userID, month, accountID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// dashboardAccount reads the optional account_id filter. It writes an error
// and returns false when the value is invalid or belongs to another user.
func (a *api) dashboardAccount(w http.ResponseWriter, r *http.Request, userID int64) (*int64, bool) {
	v := strings.TrimSpace(r.URL.Query().Get("account_id"))
	if v == "" {
		return nil, true
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, domain.Invalid("account_id", "invalid value"))
		return nil, false
	}
	acctUser, err := a.st.UserForAccount(r.Context(), id)
	if err != nil {
		writeError(w, domain.Invalid("account_id", "account does not exist"))
		return nil, false
	}
	if acctUser != userID {
		writeError(w, domain.ErrNotFound)
		return nil, false
	}
	return &id, true
}

// dashboardMonths returns the months with included rows. The order is newest
// first. The account_id filter is optional.
func (a *api) dashboardMonths(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.readUser(w, r)
	if !ok {
		return
	}
	accountID, ok := a.dashboardAccount(w, r, userID)
	if !ok {
		return
	}
	months, err := a.st.DashboardMonths(r.Context(), userID, accountID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"months": months})
}

func (a *api) listBudgets(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.readUser(w, r)
	if !ok {
		return
	}
	budgets, err := a.st.ListBudgets(r.Context(), userID)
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
	if _, ok := a.checkLabelOwner(w, r, id); !ok {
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
	if _, ok := a.checkLabelOwner(w, r, id); !ok {
		return
	}
	if err := a.st.DeleteBudget(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
