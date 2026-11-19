package api

import (
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/domain"
	"github.com/muhan-alan-li/falcon/internal/importer"
)

const maxUploadBytes = 64 << 20

func (a *api) listFormats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"formats": importer.Formats()})
}

func (a *api) listImports(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.readUser(w, r)
	if !ok {
		return
	}
	imports, err := a.st.ListImports(r.Context(), userID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imports": imports})
}

type importResponse struct {
	Import   domain.Import `json:"import"`
	RowCount int           `json:"row_count"`
}

func (a *api) createImport(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength > maxUploadBytes {
		writeErrorCode(w, http.StatusRequestEntityTooLarge, "file_too_large",
			"file is too large; the maximum is 64 MiB")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		if isBodyTooLarge(err) {
			writeErrorCode(w, http.StatusRequestEntityTooLarge, "file_too_large",
				"file is too large; the maximum is 64 MiB")
			return
		}
		writeError(w, domain.Invalid("body", "request must use multipart/form-data"))
		return
	}
	defer r.MultipartForm.RemoveAll()

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, domain.Invalid("file", "file is required"))
		return
	}
	defer file.Close()

	accountID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("account_id")), 10, 64)
	if err != nil || accountID <= 0 {
		writeError(w, domain.Invalid("account_id", "account_id is required"))
		return
	}
	periodStart := strings.TrimSpace(r.FormValue("period_start"))
	periodEnd := strings.TrimSpace(r.FormValue("period_end"))
	if periodStart == "" {
		writeError(w, domain.Invalid("period_start", "period_start is required"))
		return
	}
	if periodEnd == "" {
		writeError(w, domain.Invalid("period_end", "period_end is required"))
		return
	}
	if err := domain.ValidateDate(periodStart, "period_start"); err != nil {
		writeError(w, err)
		return
	}
	if err := domain.ValidateDate(periodEnd, "period_end"); err != nil {
		writeError(w, err)
		return
	}
	if periodStart > periodEnd {
		writeError(w, domain.Invalid("period", "period start is after period end"))
		return
	}

	acct, err := a.st.GetAccount(r.Context(), accountID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, domain.Invalid("account_id", "account does not exist"))
			return
		}
		writeError(w, err)
		return
	}
	if acct.PlaidLinked {
		writeErrorCode(
			w,
			http.StatusConflict,
			"plaid_account_linked",
			"account is linked to plaid",
		)
		return
	}
	if _, ok := a.checkAccountOwner(w, r, accountID); !ok {
		return
	}

	data, err := io.ReadAll(file)
	if err != nil {
		if isBodyTooLarge(err) {
			writeErrorCode(w, http.StatusRequestEntityTooLarge, "file_too_large",
				"file is too large; the maximum is 64 MiB")
			return
		}
		writeError(w, err)
		return
	}
	if len(data) > maxUploadBytes {
		writeErrorCode(w, http.StatusRequestEntityTooLarge, "file_too_large",
			"file is too large; the maximum is 64 MiB")
		return
	}

	res, err := importer.Run(
		r.Context(),
		a.st,
		config.Config{DataDir: filepath.Dir(a.st.Path)},
		importer.Options{
			Data:        data,
			FileName:    header.Filename,
			AccountID:   accountID,
			UserID:      acct.UserID,
			PeriodStart: &periodStart,
			PeriodEnd:   &periodEnd,
		},
	)
	if err != nil {
		if errors.Is(err, domain.ErrPlaidAccountLinked) {
			writeErrorCode(
				w,
				http.StatusConflict,
				"plaid_account_linked",
				"account is linked to plaid",
			)
			return
		}
		var dup *importer.DuplicateError
		if errors.As(err, &dup) {
			writeErrorCode(w, http.StatusConflict, "duplicate_hash", dup.Error())
			return
		}
		writeErrorCode(w, http.StatusBadRequest, "import_failed", err.Error())
		return
	}

	imp, err := a.st.GetImport(r.Context(), res.ImportID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, importResponse{Import: imp, RowCount: res.RowCount})
}
