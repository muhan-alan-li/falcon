package api

import (
	"net/http"
)

type budgetRequest struct {
	AmountMinor *int64 `json:"amount_minor"`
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
