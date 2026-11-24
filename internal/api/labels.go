package api

import (
	"net/http"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

type labelRequest struct {
	UserID int64            `json:"user_id"`
	Name   string           `json:"name"`
	Kind   domain.LabelKind `json:"kind"`
}

func (a *api) listLabels(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.readUser(w, r)
	if !ok {
		return
	}
	labels, err := a.st.ListLabels(r.Context(), userID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"labels": labels})
}

func (a *api) createLabel(w http.ResponseWriter, r *http.Request) {
	var req labelRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	userID, ok := a.bodyUser(w, r, req.UserID)
	if !ok {
		return
	}
	label, err := a.st.CreateLabelWithKind(r.Context(), userID, req.Name, req.Kind)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, label)
}

func (a *api) renameLabel(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if _, ok := a.checkLabelOwner(w, r, id); !ok {
		return
	}
	var req labelRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	label, err := a.st.RenameLabel(r.Context(), id, req.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, label)
}

func (a *api) deleteLabel(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if _, ok := a.checkLabelOwner(w, r, id); !ok {
		return
	}
	if err := a.st.DeleteLabel(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
