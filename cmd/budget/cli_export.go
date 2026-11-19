package main

import (
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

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
			domain.CSVCell(tx.AccountName),
			tx.Currency,
			tx.PostedOn,
			derefString(tx.TransactedOn),
			domain.FormatMinor(tx.AmountMinor),
			strconv.FormatInt(tx.AmountMinor, 10),
			domain.CSVCell(tx.Payee),
			domain.CSVCell(tx.Memo),
			domain.CSVCell(derefString(tx.LabelName)),
			strconv.FormatBool(tx.Excluded),
			domain.CSVCell(derefString(tx.SourceFileName)),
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

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
