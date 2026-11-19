package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/db"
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
	dataDir := global.String(
		"data-dir",
		"",
		"data directory (default BUDGET_DATA_DIR or ./data)",
	)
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

func checkNoArgs(cmd string, args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("%s takes no arguments", cmd)
	}
	return nil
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
func runVersion(args []string) error {
	if err := checkNoArgs("version", args); err != nil {
		return err
	}
	fmt.Println("budget 0.2.0")
	return nil
}
