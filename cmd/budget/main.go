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
	case "space":
		return runSpace(cfg, rest)
	case "seed":
		return runSeed(cfg, rest)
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
  space     list spaces
  seed      apply a local SQL seed file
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
	root := http.NewServeMux()
	root.Handle("/api/v1/", api.New(st, api.Options{DevUserEmail: *devUser}))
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
	spaceName := fs.String("space", "", "space name")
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
	if *spaceName == "" {
		return fmt.Errorf("--space is required; run \"budget space list\" to see the spaces")
	}
	space, err := st.FindSpaceByName(context.Background(), *spaceName)
	if err != nil {
		return fmt.Errorf("space %q: %w", *spaceName, err)
	}
	a, err := st.CreateAccount(context.Background(), domain.Account{
		SpaceID:  space.ID,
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
	spaceName := fs.String("space", "", "space name; empty lists every space")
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
	var spaceID int64
	if *spaceName != "" {
		space, err := st.FindSpaceByName(context.Background(), *spaceName)
		if err != nil {
			return fmt.Errorf("space %q: %w", *spaceName, err)
		}
		spaceID = space.ID
	}
	accounts, err := st.ListAccounts(context.Background(), spaceID)
	if err != nil {
		return err
	}
	if len(accounts) == 0 {
		fmt.Println("no accounts")
		return nil
	}
	spaces, err := st.ListAllSpaces(context.Background())
	if err != nil {
		return err
	}
	names := map[int64]string{}
	for _, sp := range spaces {
		names[sp.ID] = sp.Name
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSPACE\tNAME\tTYPE\tCURRENCY")
	for _, a := range accounts {
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\n",
			a.ID, names[a.SpaceID], a.Name, a.Type, a.Currency)
	}
	return tw.Flush()
}

func runSpace(cfg config.Config, args []string) error {
	if len(args) == 0 || args[0] != "list" {
		return fmt.Errorf("usage: budget space list")
	}
	if err := checkNoArgs("space list", args[1:]); err != nil {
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
	spaces, err := st.ListAllSpaces(context.Background())
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tKIND\tNAME")
	for _, sp := range spaces {
		fmt.Fprintf(tw, "%d\t%s\t%s\n", sp.ID, sp.Kind, sp.Name)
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
	// A database with the pre-space schema needs the seed before the
	// migration. The migration moves the existing accounts to space 1,
	// the first personal space of the seed.
	seeded := false
	if hasTable(st, "accounts") && !hasColumn(st, "accounts", "space_id") {
		if err := st.ApplyScript(ctx, string(body)); err != nil {
			return fmt.Errorf("seed %s: %w", *file, err)
		}
		seeded = true
	}
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	if !seeded {
		if err := st.ApplyScript(ctx, string(body)); err != nil {
			return fmt.Errorf("seed %s: %w", *file, err)
		}
	}
	fmt.Printf("seed applied from %s\n", *file)
	return nil
}

// hasTable reports whether the database has one table.
func hasTable(st *db.Store, name string) bool {
	var count int
	err := st.DB.QueryRow(
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`,
		name).Scan(&count)
	return err == nil && count > 0
}

// hasColumn reports whether one table has one column.
func hasColumn(st *db.Store, table, column string) bool {
	var count int
	err := st.DB.QueryRow(
		`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`,
		table, column).Scan(&count)
	return err == nil && count > 0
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
	spaceName := fs.String("space", "", "space name; empty searches every space")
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
	var spaceID int64
	if *spaceName != "" {
		space, err := st.FindSpaceByName(context.Background(), *spaceName)
		if err != nil {
			return fmt.Errorf("space %q: %w", *spaceName, err)
		}
		spaceID = space.ID
	}
	res, err := importer.Run(context.Background(), st, cfg, importer.Options{
		FilePath:    *file,
		AccountName: *account,
		SpaceID:     spaceID,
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
	spaceName := fs.String("space", "", "space name; empty lists every space")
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
	var spaceID int64
	if *spaceName != "" {
		space, err := st.FindSpaceByName(context.Background(), *spaceName)
		if err != nil {
			return fmt.Errorf("space %q: %w", *spaceName, err)
		}
		spaceID = space.ID
	}
	imports, err := st.ListImports(context.Background(), spaceID)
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
	spaceName := fs.String("space", "", "space name; empty exports every space")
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
	var spaceID int64
	if *spaceName != "" {
		space, err := st.FindSpaceByName(context.Background(), *spaceName)
		if err != nil {
			return fmt.Errorf("space %q: %w", *spaceName, err)
		}
		spaceID = space.ID
	}
	page, err := st.ListTransactions(context.Background(), domain.TransactionFilter{
		SpaceID:        spaceID,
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
