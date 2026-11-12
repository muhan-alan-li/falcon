package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/muhan-alan-li/falcon/internal/api"
	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/httpx"
	"github.com/muhan-alan-li/falcon/internal/web"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "budget:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	global := flag.NewFlagSet("budget", flag.ContinueOnError)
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

	switch cmd {
	case "migrate":
		return runMigrate(cfg)
	case "serve":
		return runServe(cfg, global.Args()[1:])
	case "version":
		fmt.Println("budget 0.1.0")
		return nil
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
  version   print the version`)
}

func openStore(cfg config.Config) (*db.Store, error) {
	if err := cfg.EnsureDirs(); err != nil {
		return nil, err
	}
	return db.Open(cfg.DBPath())
}

func runMigrate(cfg config.Config) error {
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

func runServe(cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", cfg.Addr, "listen address")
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
	root := http.NewServeMux()
	root.Handle("/api/v1/", api.New(st))
	root.Handle("/", web.New(st))
	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpx.SameOriginGuard(root),
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Println("listening on http://" + *addr)
	return srv.ListenAndServe()
}
