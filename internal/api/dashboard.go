package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

func (a *api) dashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	spaceID, ok := a.readSpace(w, r)
	if !ok {
		return
	}
	month := strings.TrimSpace(r.URL.Query().Get("month"))
	var accountID *int64
	if v := strings.TrimSpace(r.URL.Query().Get("account_id")); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, domain.Invalid("account_id", "invalid value"))
			return
		}
		accountID = &id
		acctSpace, err := a.st.SpaceForAccount(ctx, id)
		if err != nil {
			writeError(w, domain.Invalid("account_id", "account does not exist"))
			return
		}
		if acctSpace != spaceID {
			writeError(w, domain.ErrNotFound)
			return
		}
	}
	if month == "" {
		var err error
		month, err = a.st.LatestDashboardMonth(ctx, spaceID, accountID)
		if err != nil {
			writeError(w, err)
			return
		}
	}
	d, err := a.st.Dashboard(ctx, spaceID, month, accountID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (a *api) listBudgets(w http.ResponseWriter, r *http.Request) {
	spaceID, ok := a.readSpace(w, r)
	if !ok {
		return
	}
	budgets, err := a.st.ListBudgets(r.Context(), spaceID)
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
	if _, ok := a.checkLabelSpace(w, r, id); !ok {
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
	if _, ok := a.checkLabelSpace(w, r, id); !ok {
		return
	}
	if err := a.st.DeleteBudget(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
