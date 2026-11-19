package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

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
