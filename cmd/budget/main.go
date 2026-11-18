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
	"github.com/muhan-alan-li/falcon/internal/plaid"
	plsync "github.com/muhan-alan-li/falcon/internal/plaid/sync"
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
	case "user":
		return runUser(cfg, rest)
	case "seed":
		return runSeed(cfg, rest)
	case "import":
		return runImport(cfg, rest)
	case "backup":
		return runBackup(cfg, rest)
	case "export":
		return runExport(cfg, rest)
	case "plaid":
		return runPlaid(cfg, rest)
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
  user      list users
  seed      apply a local SQL seed file
  import    import or list statements
  backup    write a database backup
  export    export transactions as CSV
  plaid     manage Plaid connections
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
	devUser := fs.String("dev-user", "", "email of the development user")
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
	if *devUser == "" {
		*devUser = cfg.DevUserEmail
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
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var svc *plaid.Service
	if cfg.PlaidEnabled {
		var err error
		svc, err = plaid.NewService(st, cfg)
		if err != nil {
			return err
		}
		if svc != nil {
			worker := plsync.NewWorker(svc, 10*time.Second)
			svc.Wake = worker.Wake
			go worker.Run(ctx)
		}
	}
	root := http.NewServeMux()
	root.Handle("/api/v1/", api.New(st, api.Options{DevUserEmail: *devUser, Plaid: svc}))
	root.Handle("/", web.New())
	handler := httpx.SameOriginGuardExempt(root, http.MethodPost, "/api/v1/plaid/webhook")
	if verifier != nil {
		handler = access.GuardExempt(handler, verifier, *devTrust, http.MethodPost, "/api/v1/plaid/webhook")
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
	fmt.Println("budget 0.2.0")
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
	userName := fs.String("user", "", "user name")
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
	if *userName == "" {
		return fmt.Errorf("--user is required; run \"budget user list\" to see the users")
	}
	owner, err := st.FindUserByName(context.Background(), *userName)
	if err != nil {
		return fmt.Errorf("user %q: %w", *userName, err)
	}
	a, err := st.CreateAccount(context.Background(), domain.Account{
		UserID:   owner.ID,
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
	fs := flag.NewFlagSet("account list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	userName := fs.String("user", "", "user name; empty lists every user")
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
	var userID int64
	if *userName != "" {
		owner, err := st.FindUserByName(context.Background(), *userName)
		if err != nil {
			return fmt.Errorf("user %q: %w", *userName, err)
		}
		userID = owner.ID
	}
	accounts, err := st.ListAccounts(context.Background(), userID)
	if err != nil {
		return err
	}
	if len(accounts) == 0 {
		fmt.Println("no accounts")
		return nil
	}
	users, err := st.ListUsers(context.Background())
	if err != nil {
		return err
	}
	names := map[int64]string{}
	for _, u := range users {
		names[u.ID] = u.Name
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tUSER\tNAME\tTYPE\tCURRENCY")
	for _, a := range accounts {
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\n",
			a.ID, names[a.UserID], a.Name, a.Type, a.Currency)
	}
	return tw.Flush()
}

func runUser(cfg config.Config, args []string) error {
	if len(args) == 0 || args[0] != "list" {
		return fmt.Errorf("usage: budget user list")
	}
	if err := checkNoArgs("user list", args[1:]); err != nil {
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
	users, err := st.ListUsers(context.Background())
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME")
	for _, u := range users {
		fmt.Fprintf(tw, "%d\t%s\n", u.ID, u.Name)
	}
	return tw.Flush()
}

func runSeed(cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("seed", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	file := fs.String("file", "", "SQL seed file to apply")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" {
		return fmt.Errorf("--file is required")
	}
	body, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	st, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	if err := st.ApplyScript(ctx, string(body)); err != nil {
		return fmt.Errorf("seed %s: %w", *file, err)
	}
	fmt.Printf("seed applied from %s\n", *file)
	return nil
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
	userName := fs.String("user", "", "user name; empty searches every user")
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
	var userID int64
	if *userName != "" {
		owner, err := st.FindUserByName(context.Background(), *userName)
		if err != nil {
			return fmt.Errorf("user %q: %w", *userName, err)
		}
		userID = owner.ID
	}
	res, err := importer.Run(context.Background(), st, cfg, importer.Options{
		FilePath:    *file,
		AccountName: *account,
		UserID:      userID,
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
	fs := flag.NewFlagSet("import list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	userName := fs.String("user", "", "user name; empty lists every user")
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
	var userID int64
	if *userName != "" {
		owner, err := st.FindUserByName(context.Background(), *userName)
		if err != nil {
			return fmt.Errorf("user %q: %w", *userName, err)
		}
		userID = owner.ID
	}
	imports, err := st.ListImports(context.Background(), userID)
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
	userName := fs.String("user", "", "user name; empty exports every user")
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
	var userID int64
	if *userName != "" {
		owner, err := st.FindUserByName(context.Background(), *userName)
		if err != nil {
			return fmt.Errorf("user %q: %w", *userName, err)
		}
		userID = owner.ID
	}
	page, err := st.ListTransactions(context.Background(), domain.TransactionFilter{
		UserID:         userID,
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

func runPlaid(cfg config.Config, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("plaid subcommand is required (list, sync)")
	}
	switch args[0] {
	case "list":
		return runPlaidList(cfg, args[1:])
	case "sync":
		return runPlaidSync(cfg, args[1:])
	default:
		return fmt.Errorf("unknown plaid subcommand %q", args[0])
	}
}

func plaidServiceForCLI(cfg config.Config, st *db.Store) (*plaid.Service, error) {
	if !cfg.PlaidEnabled {
		return nil, fmt.Errorf("plaid is not enabled")
	}
	svc, err := plaid.NewService(st, cfg)
	if err != nil {
		return nil, err
	}
	if svc == nil {
		return nil, fmt.Errorf("plaid is not configured")
	}
	return svc, nil
}

func runPlaidList(cfg config.Config, args []string) error {
	if err := checkNoArgs("plaid list", args); err != nil {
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
	svc, err := plaidServiceForCLI(cfg, st)
	if err != nil {
		return err
	}
	_ = svc
	users, err := st.ListUsers(context.Background())
	if err != nil {
		return err
	}
	userNames := map[int64]string{}
	for _, u := range users {
		userNames[u.ID] = u.Name
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tUSER\tINSTITUTION\tSTATUS\tLAST_SYNCED\tLAST_ERROR")
	ctx := context.Background()
	found := false
	for _, u := range users {
		items, err := st.ListPlaidItems(ctx, u.ID)
		if err != nil {
			return err
		}
		for _, it := range items {
			found = true
			last := "-"
			if it.LastSyncedAt != nil {
				last = it.LastSyncedAt.UTC().Format(time.RFC3339)
			}
			fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\n",
				it.ID, userNames[u.ID], it.InstitutionName, it.Status, last, it.LastError)
		}
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if !found {
		fmt.Println("no plaid items")
	}
	return nil
}

func runPlaidSync(cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("plaid sync", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	itemID := fs.Int64("item", 0, "plaid item id")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *itemID <= 0 {
		return fmt.Errorf("--item is required")
	}
	st, err := openStore(cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(context.Background()); err != nil {
		return err
	}
	svc, err := plaidServiceForCLI(cfg, st)
	if err != nil {
		return err
	}
	added, modified, removed, skipped, err := svc.SyncItem(context.Background(), *itemID)
	if err != nil {
		return err
	}
	fmt.Printf("added=%d modified=%d removed=%d skipped=%d\n", added, modified, removed, skipped)
	return nil
}
