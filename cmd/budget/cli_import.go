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
	"github.com/muhan-alan-li/falcon/internal/importer"
)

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
