package api

import (
	"errors"
	"net/http"

	"github.com/muhan-alan-li/falcon/internal/classify"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

type generateLabelsRequest struct {
	IDs []int64 `json:"ids"`
}

const maxGenerateLabels = 1000

// generateLabels queues a labeling job. The worker writes labels later, so the
// response returns before any model work starts.
func (a *api) generateLabels(w http.ResponseWriter, r *http.Request) {
	if a.classify == nil {
		writeErrorCode(w, http.StatusConflict, "classify_disabled",
			"automatic labeling is disabled")
		return
	}
	var req generateLabelsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if len(req.IDs) == 0 {
		writeError(w, domain.Invalid("ids", "at least one id is required"))
		return
	}
	if len(req.IDs) > maxGenerateLabels {
		writeError(w, domain.Invalid("ids", "too many ids in one request"))
		return
	}
	for _, id := range req.IDs {
		if _, ok := a.checkTransactionOwner(w, r, id); !ok {
			return
		}
	}
	user, ok := userFrom(r)
	if !ok {
		writeErrorCode(w, http.StatusUnauthorized, "unauthorized", "no user in the request")
		return
	}
	if err := a.classify.Enqueue(classify.Job{UserID: user.ID, IDs: req.IDs}); err != nil {
		if errors.Is(err, classify.ErrQueueFull) {
			writeErrorCode(w, http.StatusServiceUnavailable, "queue_full",
				"the label queue is full; try again in a moment")
			return
		}
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]int{"queued": len(req.IDs)})
}

// queueClassify adds the ids of a new import to the label queue. A full queue
// is reported to the caller, which logs it without failing the import.
func (a *api) queueClassify(userID int64, ids []int64) error {
	if a.classify == nil || len(ids) == 0 {
		return nil
	}
	return a.classify.Enqueue(classify.Job{UserID: userID, IDs: ids})
}
