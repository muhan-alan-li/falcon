package api

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

// readUser returns the user scope of a read request. A request with no user_id
// uses the caller. Any signed-in user can view any user, and the server logs
// each read outside the caller's own scope.
func (a *api) readUser(w http.ResponseWriter, r *http.Request) (int64, bool) {
	current, ok := userFrom(r)
	if !ok {
		writeErrorCode(w, http.StatusUnauthorized, "unauthorized", "no user in the request")
		return 0, false
	}
	raw := strings.TrimSpace(r.URL.Query().Get("user_id"))
	if raw == "" {
		return current.ID, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, domain.Invalid("user_id", "invalid value"))
		return 0, false
	}
	if _, err := a.st.GetUser(r.Context(), id); err != nil {
		writeError(w, err)
		return 0, false
	}
	if id != current.ID {
		slog.Info("shared read scope",
			"viewer_user_id", current.ID,
			"scope_user_id", id,
			"method", r.Method,
			"path", r.URL.Path,
		)
	}
	return id, true
}

// bodyUser returns the user scope of a write request. A zero userID uses the
// caller. A write for another user is forbidden.
func (a *api) bodyUser(w http.ResponseWriter, r *http.Request, userID int64) (int64, bool) {
	current, ok := userFrom(r)
	if !ok {
		writeErrorCode(w, http.StatusUnauthorized, "unauthorized", "no user in the request")
		return 0, false
	}
	if userID <= 0 {
		userID = current.ID
	}
	if userID != current.ID {
		writeErrorCode(
			w,
			http.StatusForbidden,
			"forbidden",
			"you can only change your own data",
		)
		return 0, false
	}
	if _, err := a.st.GetUser(r.Context(), userID); err != nil {
		writeError(w, err)
		return 0, false
	}
	return userID, true
}

func (a *api) requireOwnUser(w http.ResponseWriter, r *http.Request, userID int64) bool {
	current, ok := userFrom(r)
	if !ok {
		writeErrorCode(w, http.StatusUnauthorized, "unauthorized", "no user in the request")
		return false
	}
	if userID != current.ID {
		writeErrorCode(
			w,
			http.StatusForbidden,
			"forbidden",
			"you can only change your own data",
		)
		return false
	}
	return true
}

func (a *api) checkAccountOwner(
	w http.ResponseWriter,
	r *http.Request,
	accountID int64,
) (int64, bool) {
	userID, err := a.st.UserForAccount(r.Context(), accountID)
	if err != nil {
		writeError(w, err)
		return 0, false
	}
	if !a.requireOwnUser(w, r, userID) {
		return 0, false
	}
	return userID, true
}

func (a *api) checkLabelOwner(w http.ResponseWriter, r *http.Request, labelID int64) (int64, bool) {
	userID, err := a.st.UserForLabel(r.Context(), labelID)
	if err != nil {
		writeError(w, err)
		return 0, false
	}
	if !a.requireOwnUser(w, r, userID) {
		return 0, false
	}
	return userID, true
}

func (a *api) checkTransactionOwner(
	w http.ResponseWriter,
	r *http.Request,
	transactionID int64,
) (int64, bool) {
	userID, err := a.st.UserForTransaction(r.Context(), transactionID)
	if err != nil {
		writeError(w, err)
		return 0, false
	}
	if !a.requireOwnUser(w, r, userID) {
		return 0, false
	}
	return userID, true
}
