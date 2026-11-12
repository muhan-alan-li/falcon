// Package web provides the server-rendered web client.
package web

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
	webassets "github.com/muhan-alan-li/falcon/web"
)

// pageSize is the number of transaction rows on one page.
const pageSize = 100

type server struct {
	st       *db.Store
	pages    map[string]*template.Template
	partials *template.Template
}

// New returns the web handler. It serves all paths that are not /api/v1.
func New(st *db.Store) http.Handler {
	s, err := newServer(st)
	if err != nil {
		panic(fmt.Sprintf("web: %v", err))
	}
	r := chi.NewRouter()
	r.Get("/", s.handleDashboard)
	r.Get("/dashboard", s.handleDashboard)

	r.Get("/transactions", s.handleTransactions)
	r.Get("/transactions/rows", s.handleTransactionRows)
	r.Get("/transactions/new", s.handleNewTransaction)
	r.Post("/transactions", s.handleCreateTransaction)
	r.Post("/transactions/bulk-delete", s.handleBulkDelete)
	r.Get("/transactions/{id}/edit", s.handleEditTransaction)
	r.Post("/transactions/{id}", s.handleUpdateTransaction)
	r.Post("/transactions/{id}/delete", s.handleDeleteTransaction)
	r.Post("/transactions/{id}/label", s.handleSetLabel)
	r.Post("/transactions/{id}/exclude", s.handleToggleExclude)

	r.Get("/labels", s.handleLabels)
	r.Post("/labels", s.handleCreateLabel)
	r.Post("/labels/{id}/rename", s.handleRenameLabel)
	r.Post("/labels/{id}/delete", s.handleDeleteLabel)

	r.Get("/accounts", s.handleAccounts)
	r.Post("/accounts", s.handleCreateAccount)

	r.Get("/budgets", s.handleBudgets)
	r.Post("/budgets", s.handleSaveBudgets)

	r.Get("/reports", s.handleReports)
	r.Get("/imports", s.handleImports)

	r.Handle("/static/*", staticHandler())

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		s.render(w, http.StatusNotFound, "error", errorData{
			baseData: baseData{Title: "Not found"},
			Message:  "The page does not exist.",
		})
	})
	return r
}

func newServer(st *db.Store) (*server, error) {
	css, err := fs.ReadFile(webassets.FS, "static/app.css")
	if err != nil {
		return nil, err
	}
	htmx, err := fs.ReadFile(webassets.FS, "static/htmx.min.js")
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	h.Write(css)
	h.Write(htmx)
	version := hex.EncodeToString(h.Sum(nil))[:12]
	funcs := template.FuncMap{
		"asset": func(path string) string {
			return path + "?v=" + version
		},
		"money": domain.FormatMinor,
		"selstr": func(value, want string) string {
			if value == want {
				return " selected"
			}
			return ""
		},
		"eqint": func(p *int64, v int64) bool {
			return p != nil && *p == v
		},
		"deref": func(p *string) string {
			if p == nil {
				return ""
			}
			return *p
		},
		"typelabel": func(t domain.AccountType) string {
			switch t {
			case domain.AccountChequing:
				return "Chequing"
			case domain.AccountSavings:
				return "Savings"
			case domain.AccountCreditCard:
				return "Credit card"
			default:
				return string(t)
			}
		},
		"row": func(labels []domain.LabelWithCount, tx domain.Transaction) rowData {
			return rowData{Tx: tx, Labels: labels}
		},
	}

	pages := map[string]*template.Template{}
	for _, name := range []string{
		"transactions", "transaction_form", "labels", "accounts",
		"dashboard", "budgets", "reports", "imports", "error",
	} {
		t, err := template.New(name).Funcs(funcs).ParseFS(webassets.FS,
			"templates/layout.html", "templates/partials.html", "templates/"+name+".html")
		if err != nil {
			return nil, err
		}
		pages[name] = t
	}
	partials, err := template.New("partials").Funcs(funcs).
		ParseFS(webassets.FS, "templates/partials.html")
	if err != nil {
		return nil, err
	}
	return &server{st: st, pages: pages, partials: partials}, nil
}

func staticHandler() http.Handler {
	sub, err := fs.Sub(webassets.FS, "static")
	if err != nil {
		panic(fmt.Sprintf("web: static files: %v", err))
	}
	files := http.FileServer(http.FS(sub))
	return http.StripPrefix("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		files.ServeHTTP(w, r)
	}))
}

func (s *server) render(w http.ResponseWriter, status int, page string, data any) {
	t, ok := s.pages[page]
	if !ok {
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := t.ExecuteTemplate(w, "layout", data); err != nil {
		log.Printf("web: render %s: %v", page, err)
	}
}

func (s *server) renderPartial(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := s.partials.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("web: render partial %s: %v", name, err)
	}
}

type baseData struct {
	Title string
	Nav   string
}

type errorData struct {
	baseData
	Message string
}

type filterView struct {
	AccountID string
	LabelID   string
	Unlabeled bool
	Excluded  string
	From      string
	To        string
	Q         string
	Sort      string
}

func parseFilter(r *http.Request) filterView {
	q := r.URL.Query()
	f := filterView{
		AccountID: strings.TrimSpace(q.Get("account_id")),
		LabelID:   strings.TrimSpace(q.Get("label_id")),
		Unlabeled: q.Get("unlabeled") == "1",
		Excluded:  q.Get("excluded"),
		From:      strings.TrimSpace(q.Get("from")),
		To:        strings.TrimSpace(q.Get("to")),
		Q:         strings.TrimSpace(q.Get("q")),
		Sort:      q.Get("sort"),
	}
	if f.Sort == "" {
		f.Sort = "date_desc"
	}
	return f
}

func (f filterView) toFilter(limit, offset int) domain.TransactionFilter {
	tf := domain.TransactionFilter{
		Unlabeled: f.Unlabeled,
		From:      f.From,
		To:        f.To,
		Query:     f.Q,
		Limit:     limit,
		Offset:    offset,
		Sort:      f.Sort,
	}
	if id, err := strconv.ParseInt(f.AccountID, 10, 64); err == nil {
		tf.AccountID = &id
	}
	if id, err := strconv.ParseInt(f.LabelID, 10, 64); err == nil {
		tf.LabelID = &id
	}
	if f.Excluded == "true" || f.Excluded == "false" {
		excluded := f.Excluded == "true"
		tf.Excluded = &excluded
	}
	return tf
}

func (f filterView) values(offset int) url.Values {
	v := url.Values{}
	if f.AccountID != "" {
		v.Set("account_id", f.AccountID)
	}
	if f.LabelID != "" {
		v.Set("label_id", f.LabelID)
	}
	if f.Unlabeled {
		v.Set("unlabeled", "1")
	}
	if f.Excluded != "" {
		v.Set("excluded", f.Excluded)
	}
	if f.From != "" {
		v.Set("from", f.From)
	}
	if f.To != "" {
		v.Set("to", f.To)
	}
	if f.Q != "" {
		v.Set("q", f.Q)
	}
	if f.Sort != "" && f.Sort != "date_desc" {
		v.Set("sort", f.Sort)
	}
	if offset > 0 {
		v.Set("offset", strconv.Itoa(offset))
	}
	return v
}

// URL returns the full transactions page URL for one page offset.
func (f filterView) URL(offset int) string {
	if v := f.values(offset); len(v) > 0 {
		return "/transactions?" + v.Encode()
	}
	return "/transactions"
}

// RowsURL returns the transaction rows URL for one page offset.
func (f filterView) RowsURL(offset int) string {
	if v := f.values(offset); len(v) > 0 {
		return "/transactions/rows?" + v.Encode()
	}
	return "/transactions/rows"
}

type rowData struct {
	Tx     domain.Transaction
	Labels []domain.LabelWithCount
}

type tableData struct {
	Page       domain.TransactionPage
	Filter     filterView
	Labels     []domain.LabelWithCount
	PrevOffset int
	NextOffset int
	HasPrev    bool
	HasNext    bool
	RowStart   int
	RowEnd     int
}

func newTableData(page domain.TransactionPage, f filterView, labels []domain.LabelWithCount) tableData {
	rowStart, rowEnd := 0, 0
	if len(page.Transactions) > 0 {
		rowStart = page.Offset + 1
		rowEnd = page.Offset + len(page.Transactions)
	}
	td := tableData{
		Page:       page,
		Filter:     f,
		Labels:     labels,
		PrevOffset: page.Offset - page.Limit,
		NextOffset: page.Offset + page.Limit,
		HasPrev:    page.Offset > 0,
		RowStart:   rowStart,
		RowEnd:     rowEnd,
	}
	if td.PrevOffset < 0 {
		td.PrevOffset = 0
	}
	td.HasNext = page.Offset+len(page.Transactions) < page.TotalCount
	return td
}

type transactionsData struct {
	baseData
	Accounts []domain.Account
	tableData
}

type transactionFormData struct {
	baseData
	Heading  string
	Action   string
	Tx       domain.Transaction
	Amount   string
	Accounts []domain.Account
	Labels   []domain.LabelWithCount
	Error    string
}

type labelsData struct {
	baseData
	Labels []domain.LabelWithCount
	Name   string
	Error  string
}

type accountsData struct {
	baseData
	Accounts []domain.Account
	Name     string
	Type     string
	Currency string
	Error    string
}

type reportsData struct {
	baseData
	Month     string
	AccountID string
	Accounts  []domain.Account
	Report    domain.SpendReport
}

type importView struct {
	domain.Import
	AccountName string
}

type importsData struct {
	baseData
	Imports []importView
}
