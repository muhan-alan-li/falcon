package main

import (
	"context"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/muhan-alan-li/falcon/internal/access"
	"github.com/muhan-alan-li/falcon/internal/api"
	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
	"github.com/muhan-alan-li/falcon/internal/httpx"
	"github.com/muhan-alan-li/falcon/internal/importer"
	"github.com/muhan-alan-li/falcon/internal/web"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	global := flag.NewFlagSet("budget", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	dataDir := global.String("data-dir", "", "data directory (default BUDGET_DATA_DIR or ./data)")
	if err := global.Parse(args); err != nil {
		return err
	}
	cmd := global.Arg(0)
	if cmd == "" {
		usage()
		return fmt.Errorf("command is required")
	}
	cfg := config.Load()
	if *dataDir != "" {
		cfg.DataDir = *dataDir
	}

	rest := global.Args()[1:]
	switch cmd {
	case "migrate":
		return runMigrate(cfg, rest)
	case "serve":
		return runServe(cfg, rest)
	case "version":
		return runVersion(rest)
	case "account":
		return runAccount(cfg, rest)
	case "import":
		return runImport(cfg, rest)
	case "backup":
		return runBackup(cfg, rest)
	case "export":
		return runExport(cfg, rest)
	default:
		usage()
		return fmt.Errorf("unknown command %q", cmd)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: budget [--data-dir DIR] <command> [flags]

commands:
  migrate   apply database migrations
  serve     start the HTTP server
  account   manage accounts
  import    import or list statements
  backup    write a database backup
  export    export transactions as CSV
  version   print the version`)
}

func openStore(cfg config.Config) (*db.Store, error) {
	if err := cfg.EnsureDirs(); err != nil {
		return nil, err
	}
	return db.Open(cfg.DBPath())
}

func runMigrate(cfg config.Config, args []string) error {
	if err := checkNoArgs("migrate", args); err != nil {
		return err
	}
	st, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(context.Background()); err != nil {
		return err
	}
	fmt.Println("migrations applied:", st.Path)
	return nil
}

// addrList collects listen addresses. Repeat --addr for more addresses.
type addrList []string

func (a *addrList) String() string { return strings.Join(*a, ",") }

func (a *addrList) Set(value string) error {
	for _, part := range strings.Split(value, ",") {
		addr := strings.TrimSpace(part)
		if addr == "" {
			return fmt.Errorf("listen address is empty")
		}
		*a = append(*a, addr)
	}
	return nil
}

func runServe(cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var addrs addrList
	fs.Var(&addrs, "addr", "listen address; repeat the flag for more addresses")
	cfTeam := fs.String("cf-team", "", "Cloudflare Access team domain, for example example.cloudflareaccess.com")
	cfAud := fs.String("cf-aud", "", "Cloudflare Access application audience tag")
	devTrust := fs.Bool("dev-trust-local", false, "trust requests with no Access token (development only)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *cfTeam == "" {
		*cfTeam = cfg.AccessTeamDomain
	}
	if *cfAud == "" {
		*cfAud = cfg.AccessAudience
	}
	if !*devTrust {
		*devTrust = cfg.DevTrustLocal
	}
	var verifier *access.Verifier
	if *cfTeam != "" && *cfAud != "" {
		verifier = access.NewVerifier(*cfTeam, *cfAud)
	} else {
		fmt.Fprintln(os.Stderr, "warning: access guard disabled; set --cf-team and --cf-aud to require Cloudflare Access tokens")
	}
	if len(addrs) == 0 {
		addrs = append(addrs, cfg.Addr)
	}
	st, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(context.Background()); err != nil {
		return err
	}
	root := http.NewServeMux()
	root.Handle("/api/v1/", api.New(st))
	root.Handle("/", web.New())
	handler := httpx.SameOriginGuard(root)
	if verifier != nil {
		handler = access.Guard(handler, verifier, *devTrust)
	}

	errs := make(chan error, len(addrs))
	for _, addr := range addrs {
		srv := &http.Server{
			Addr:              addr,
			Handler:           handler,
			ReadHeaderTimeout: 5 * time.Second,
		}
		fmt.Println("listening on http://" + addr)
		go func() {
			errs <- srv.ListenAndServe()
		}()
	}
	err = <-errs
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func runVersion(args []string) error {
	if err := checkNoArgs("version", args); err != nil {
		return err
	}
	fmt.Println("budget 0.1.0")
	return nil
}

func runAccount(cfg config.Config, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("account subcommand is required")
	}
	switch args[0] {
	case "add":
		return runAccountAdd(cfg, args[1:])
	case "list":
		return runAccountList(cfg, args[1:])
	default:
		return fmt.Errorf("unknown account subcommand %q", args[0])
	}
}

func runAccountAdd(cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("account add", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	name := fs.String("name", "", "account name")
	typ := fs.String("type", "", "account type")
	currency := fs.String("currency", "", "currency")
	format := fs.String("format", "", "statement format id")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(context.Background()); err != nil {
		return err
	}
	a, err := st.CreateAccount(context.Background(), domain.Account{
		Name:     *name,
		Type:     domain.AccountType(*typ),
		Currency: *currency,
		Format:   *format,
	})
	if err != nil {
		return err
	}
	fmt.Printf("account %d: %s\n", a.ID, a.Name)
	return nil
}

func runAccountList(cfg config.Config, args []string) error {
	if err := checkNoArgs("account list", args); err != nil {
		return err
	}
	st, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(context.Background()); err != nil {
		return err
	}
	accounts, err := st.ListAccounts(context.Background())
	if err != nil {
		return err
	}
	if len(accounts) == 0 {
		fmt.Println("no accounts")
		return nil
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tTYPE\tCURRENCY")
	for _, a := range accounts {
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\n", a.ID, a.Name, a.Type, a.Currency)
	}
	return tw.Flush()
}

func runImport(cfg config.Config, args []string) error {
	if len(args) > 0 && args[0] == "list" {
		return runImportList(cfg, args[1:])
	}
	return runImportFile(cfg, args)
}

func runImportFile(cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	file := fs.String("file", "", "CSV file path")
	account := fs.String("account", "", "account name")
	periodStart := fs.String("period-start", "", "period start date")
	periodEnd := fs.String("period-end", "", "period end date")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var startPtr, endPtr *string
	if *periodStart != "" {
		startPtr = periodStart
	}
	if *periodEnd != "" {
		endPtr = periodEnd
	}
	st, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(context.Background()); err != nil {
		return err
	}
	res, err := importer.Run(context.Background(), st, cfg, importer.Options{
		FilePath:    *file,
		AccountName: *account,
		PeriodStart: startPtr,
		PeriodEnd:   endPtr,
	})
	if err != nil {
		return err
	}
	hash := res.SHA256
	if len(hash) > 12 {
		hash = hash[:12]
	}
	fmt.Printf("import %d: %d rows, hash %s\n", res.ImportID, res.RowCount, hash)
	return nil
}

func runImportList(cfg config.Config, args []string) error {
	if err := checkNoArgs("import list", args); err != nil {
		return err
	}
	st, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(context.Background()); err != nil {
		return err
	}
	imports, err := st.ListImports(context.Background())
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tFILE\tACCOUNT\tPERIOD\tROWS\tIMPORTED")
	for _, imp := range imports {
		acct, err := st.GetAccount(context.Background(), imp.AccountID)
		if err != nil {
			return err
		}
		period := formatPeriod(imp.PeriodStart, imp.PeriodEnd)
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%d\t%s\n",
			imp.ID, imp.FileName, acct.Name, period, imp.RowCount,
			imp.ImportedAt.UTC().Format(domain.DateLayout))
	}
	return tw.Flush()
}

func formatPeriod(start, end *string) string {
	s, e := "", ""
	if start != nil {
		s = *start
	}
	if end != nil {
		e = *end
	}
	if s == "" && e == "" {
		return "-"
	}
	return s + ".." + e
}

func runBackup(cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	out := fs.String("out", "", "output path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := cfg.EnsureDirs(); err != nil {
		return err
	}
	path := *out
	if path == "" {
		ts := time.Now().UTC().Format("20060102T150405Z")
		path = cfg.BackupsDir() + "/budget-" + ts + ".db"
	}
	st, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(context.Background()); err != nil {
		return err
	}
	if err := st.Backup(context.Background(), path); err != nil {
		return err
	}
	fmt.Println(path)
	return nil
}

func runExport(cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	out := fs.String("out", "-", "output file or - for stdout")
	includeDeleted := fs.Bool("include-deleted", false, "include deleted transactions")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(context.Background()); err != nil {
		return err
	}
	page, err := st.ListTransactions(context.Background(), domain.TransactionFilter{
		Limit:          0,
		IncludeDeleted: *includeDeleted,
	})
	if err != nil {
		return err
	}
	var w io.Writer = os.Stdout
	var f *os.File
	if *out != "-" {
		var err error
		f, err = os.Create(*out)
		if err != nil {
			return err
		}
		defer f.Close()
		w = f
	}
	cw := csv.NewWriter(w)
	header := []string{
		"id", "account", "currency", "posted_on", "transacted_on", "amount", "amount_minor",
		"payee", "memo", "label", "excluded", "source_file", "created_at", "updated_at",
	}
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, tx := range page.Transactions {
		row := []string{
			strconv.FormatInt(tx.ID, 10),
			tx.AccountName,
			tx.Currency,
			tx.PostedOn,
			derefString(tx.TransactedOn),
			domain.FormatMinor(tx.AmountMinor),
			strconv.FormatInt(tx.AmountMinor, 10),
			tx.Payee,
			tx.Memo,
			derefString(tx.LabelName),
			strconv.FormatBool(tx.Excluded),
			derefString(tx.SourceFileName),
			tx.CreatedAt.UTC().Format(time.RFC3339),
			tx.UpdatedAt.UTC().Format(time.RFC3339),
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func checkNoArgs(cmd string, args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("%s takes no arguments", cmd)
	}
	return nil
}
