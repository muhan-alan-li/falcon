package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/muhan-alan-li/falcon/internal/domain"
	"github.com/muhan-alan-li/falcon/internal/plaid"
)

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	code := "internal_error"
	status := http.StatusInternalServerError
	msg := "internal error"
	var v *domain.ValidationError
	switch {
	case errors.As(err, &v):
		status = http.StatusBadRequest
		code = "validation_error"
		msg = v.Error()
	case errors.Is(err, domain.ErrValidation):
		status = http.StatusBadRequest
		code = "validation_error"
		msg = "the request violates a data rule"
	case errors.Is(err, domain.ErrNotFound):
		status = http.StatusNotFound
		code = "not_found"
		msg = "not found"
	case errors.Is(err, domain.ErrConflict):
		status = http.StatusConflict
		code = "conflict"
		msg = "conflict"
	}
	var body errorBody
	body.Error.Code = code
	body.Error.Message = msg
	writeJSON(w, status, body)
}

func writeErrorCode(w http.ResponseWriter, status int, code, message string) {
	var body errorBody
	body.Error.Code = code
	body.Error.Message = message
	writeJSON(w, status, body)
}

func writePlaidError(w http.ResponseWriter, err error) {
	var pe *plaid.APIError
	if errors.As(err, &pe) {
		writeErrorCode(w, pe.Status, pe.Code, pe.Message)
		return
	}
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		writeErrorCode(w, http.StatusBadRequest, "validation_error", ve.Error())
		return
	}
	if errors.Is(err, domain.ErrPlaidAccountLinked) {
		writeErrorCode(
			w,
			http.StatusConflict,
			"plaid_account_linked",
			"the account is linked to plaid",
		)
		return
	}
	if errors.Is(err, domain.ErrConflict) {
		writeErrorCode(w, http.StatusConflict, "conflict", "conflict")
		return
	}
	if errors.Is(err, domain.ErrNotFound) {
		writeErrorCode(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	writeError(w, err)
}

func isBodyTooLarge(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

const maxJSONBytes = 1 << 20

func decodeJSON(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, maxJSONBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return domain.Invalid("body", "invalid JSON body")
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return domain.Invalid("body", "invalid JSON body")
	}
	return nil
}

func parseID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, domain.Invalid("id", "invalid id")
	}
	return id, nil
}

func boolPtr(b bool) *bool { return &b }
