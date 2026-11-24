package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/domain"
	"github.com/muhan-alan-li/falcon/internal/importer"
)

const (
	maxUploadBytes = 64 << 20
	// pdfImportScript is the temporary external importer for PDF statements.
	pdfImportScript = "scripts/import_rbc_pdf.py"
	// pdfImportTimeout stops a crafted PDF that makes pdftotext run forever.
	pdfImportTimeout = 2 * time.Minute
	// pdfHeaderBytes is the range that the PDF standard allows for the header.
	pdfHeaderBytes = 1024
)

// pdfMagic marks a PDF file.
var pdfMagic = []byte("%PDF-")

// pdfActiveTokens are the PDF keys that can run code, start a program, or
// carry another file. A bank statement needs none of them. The short /JS key
// is left out: a compressed stream can contain it by chance.
var pdfActiveTokens = [][]byte{
	[]byte("/JavaScript"),
	[]byte("/Launch"),
	[]byte("/EmbeddedFile"),
	[]byte("/RichMedia"),
	[]byte("/SubmitForm"),
	[]byte("/ImportData"),
	[]byte("/GoToR"),
}

// checkUpload refuses an empty or dangerous file before a parser reads it.
// The scan is a cheap guard, not a PDF parser: an object stream can hide a
// token. pdftotext is the last line of defense, and it never runs a script.
func checkUpload(data []byte, pdf bool) error {
	if len(data) == 0 {
		return errors.New("file is empty")
	}
	if !pdf {
		if bytes.IndexByte(data, 0) >= 0 {
			return errors.New("file contains a NUL byte")
		}
		return nil
	}
	head := data
	if len(head) > pdfHeaderBytes {
		head = head[:pdfHeaderBytes]
	}
	if !bytes.Contains(head, pdfMagic) {
		return errors.New("file is not a PDF")
	}
	for _, token := range pdfActiveTokens {
		if bytes.Contains(data, token) {
			return fmt.Errorf("file contains active content: %s", token)
		}
	}
	return nil
}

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

// pdfImportInput holds the values the external PDF importer needs.
type pdfImportInput struct {
	Data        []byte
	FileName    string
	AccountID   int64
	UserName    string
	PeriodStart string
	PeriodEnd   string
	DBPath      string
}

// pdfImportArgs builds the arguments for the temporary PDF import script.
func pdfImportArgs(in pdfImportInput) []string {
	args := []string{
		pdfImportScript,
		"--account-id", strconv.FormatInt(in.AccountID, 10),
		"--from", in.PeriodStart,
		"--to", in.PeriodEnd,
		"--db", in.DBPath,
	}
	if in.UserName != "" {
		args = append(args, "--user", in.UserName)
	}
	return append(args, "--apply", in.FileName)
}

// runPDFImport writes the upload to a private temporary file and calls the
// external script. The script owns the database write through the budget CLI.
func runPDFImport(ctx context.Context, in pdfImportInput) error {
	dir, err := os.MkdirTemp("", "budget-pdf-import-")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(dir)

	name := filepath.Base(in.FileName)
	if name == "." || name == string(filepath.Separator) {
		name = "statement.pdf"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, in.Data, 0o600); err != nil {
		return fmt.Errorf("write pdf: %w", err)
	}
	in.FileName = path

	python := os.Getenv("BUDGET_PDF_IMPORT_PYTHON")
	if python == "" {
		python = "python3"
	}
	ctx, cancel := context.WithTimeout(ctx, pdfImportTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, pdfImportArgs(in)...)
	// The child gets a small environment. A parser exploit must not read the
	// Plaid keys or the Access settings of the server.
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"BUDGET_DATA_DIR=" + filepath.Dir(in.DBPath),
	}
	// The script runs the budget CLI, so the binary directory must be on PATH.
	if exe, err := os.Executable(); err == nil {
		env[0] = "PATH=" + filepath.Dir(
			exe,
		) + string(
			os.PathListSeparator,
		) + os.Getenv(
			"PATH",
		)
	}
	for _, key := range []string{"HOME", "LANG", "LC_ALL", "TMPDIR", "TZ"} {
		if v := os.Getenv(key); v != "" {
			env = append(env, key+"="+v)
		}
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("PDF import timed out after %s", pdfImportTimeout)
		}
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	return nil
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

	name := strings.ToLower(header.Filename)
	isPDF := strings.HasSuffix(name, ".pdf")
	kind := "csv"
	if isPDF {
		kind = "pdf"
	}
	if !isPDF && !strings.HasSuffix(name, ".csv") {
		writeError(w, domain.Invalid("file", "file must be a .csv or .pdf file"))
		return
	}
	if err := checkUpload(data, isPDF); err != nil {
		slog.Warn("import rejected",
			"account_id", accountID,
			"file", header.Filename,
			"bytes", len(data),
			"kind", kind,
			"err", err,
		)
		writeError(w, domain.Invalid("file", err.Error()))
		return
	}
	slog.Info("import upload",
		"account_id", accountID,
		"file", header.Filename,
		"bytes", len(data),
		"kind", kind,
	)
	if isPDF {
		user, ok := userFrom(r)
		if !ok {
			writeErrorCode(
				w,
				http.StatusUnauthorized,
				"unauthorized",
				"no user in the request",
			)
			return
		}
		if err := runPDFImport(r.Context(), pdfImportInput{
			Data:        data,
			FileName:    header.Filename,
			AccountID:   accountID,
			UserName:    user.Name,
			PeriodStart: periodStart,
			PeriodEnd:   periodEnd,
			DBPath:      a.st.Path,
		}); err != nil {
			slog.Warn("import failed",
				"account_id", accountID,
				"file", header.Filename,
				"kind", "pdf",
				"err", err,
			)
			writeErrorCode(w, http.StatusBadRequest, "import_failed", err.Error())
			return
		}
		imports, err := a.st.ListImports(r.Context(), acct.UserID)
		if err != nil {
			writeError(w, err)
			return
		}
		imp := domain.Import{}
		for _, candidate := range imports {
			if candidate.AccountID == accountID {
				imp = candidate
				break
			}
		}
		if ids, err := a.st.ListTransactionIDsByImport(r.Context(), imp.ID); err != nil {
			slog.Warn("label generation ids failed", "import_id", imp.ID, "err", err)
		} else if err := a.queueClassify(acct.UserID, ids); err != nil {
			slog.Warn("label generation not queued", "import_id", imp.ID, "err", err)
		}
		writeJSON(
			w,
			http.StatusCreated,
			importResponse{Import: imp, RowCount: imp.RowCount},
		)
		return
	}
	// The CSV path keeps the in-process Go importer.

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
		slog.Warn("import failed",
			"account_id", accountID,
			"file", header.Filename,
			"kind", "csv",
			"err", err,
		)
		writeErrorCode(w, http.StatusBadRequest, "import_failed", err.Error())
		return
	}
	if err := a.queueClassify(acct.UserID, res.TransactionIDs); err != nil {
		slog.Warn("label generation not queued", "import_id", res.ImportID, "err", err)
	}

	imp, err := a.st.GetImport(r.Context(), res.ImportID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, importResponse{Import: imp, RowCount: res.RowCount})
}
