package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/plaid"
)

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
			fmt.Fprintf(
				tw,
				"%d\t%s\t%s\t%s\t%s\t%s\n",
				it.ID,
				userNames[u.ID],
				it.InstitutionName,
				it.Status,
				last,
				it.LastError,
			)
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
	fmt.Printf(
		"added=%d modified=%d removed=%d skipped=%d\n",
		added,
		modified,
		removed,
		skipped,
	)
	return nil
}
