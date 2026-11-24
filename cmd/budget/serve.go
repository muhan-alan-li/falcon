package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/muhan-alan-li/falcon/internal/access"
	"github.com/muhan-alan-li/falcon/internal/api"
	"github.com/muhan-alan-li/falcon/internal/classify"
	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/httpx"
	"github.com/muhan-alan-li/falcon/internal/plaid"
	plsync "github.com/muhan-alan-li/falcon/internal/plaid/sync"
	"github.com/muhan-alan-li/falcon/internal/web"
)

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

// loopbackAddr reports whether addr keeps traffic on the local machine.
// An empty host, such as ":8080", listens on every interface, so it is not
// a loopback address.
func loopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func runServe(cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var addrs addrList
	fs.Var(&addrs, "addr", "listen address; repeat the flag for more addresses")
	cfTeam := fs.String(
		"cf-team",
		"",
		"Cloudflare Access team domain, for example example.cloudflareaccess.com",
	)
	cfAud := fs.String("cf-aud", "", "Cloudflare Access application audience tag")
	allowedFlag := fs.String(
		"allowed-emails",
		"",
		"comma-separated emails allowed to use the app",
	)
	devTrust := fs.Bool(
		"dev-trust-local",
		false,
		"trust requests with no Access token (development only)",
	)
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
	var allowedEmails []string
	if strings.TrimSpace(*allowedFlag) != "" {
		allowedEmails = config.ParseEmails(*allowedFlag)
	} else {
		allowedEmails = cfg.AllowedEmails
	}
	if len(allowedEmails) == 0 && !*devTrust {
		return fmt.Errorf(
			"refusing to start: BUDGET_ALLOWED_EMAILS is empty; set it or pass --dev-trust-local",
		)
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
	// Cloudflare Tunnel forwards to a loopback address. Refuse to listen
	// anywhere else unless the app can verify a token, because nothing else
	// guards a non-loopback port.
	for _, addr := range addrs {
		if loopbackAddr(addr) {
			continue
		}
		if verifier == nil {
			return fmt.Errorf(
				"refusing to listen on %s: the access guard is off; set --cf-team and --cf-aud",
				addr,
			)
		}
		if *devTrust {
			return fmt.Errorf(
				"refusing to listen on %s: --dev-trust-local accepts requests without a token",
				addr,
			)
		}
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
	logf := func(format string, args ...any) { log.Printf(format, args...) }
	var svc *plaid.Service
	if cfg.PlaidEnabled {
		var err error
		svc, err = plaid.NewService(st, cfg)
		if err != nil {
			return err
		}
		if svc != nil {
			worker := plsync.NewWorker(svc, st, 10*time.Second)
			svc.Wake = worker.Wake
			go worker.Run(ctx)
		}
	}
	var labelWorker *classify.Worker
	if cfg.ClassifyEnabled {
		svc := classify.NewService(st, cfg.ClassifyThreshold, logf)
		labelWorker = classify.NewWorker(svc, 1024, logf)
		go labelWorker.Run(ctx)
	}
	root := http.NewServeMux()
	root.Handle("/api/v1/", api.New(st, api.Options{
		DevUserEmail:      *devUser,
		AllowedEmails:     allowedEmails,
		ConnectionsEmails: cfg.ConnectionsEmails,
		Plaid:             svc,
		Classify:          labelWorker,
	}))
	root.Handle("/", web.New())
	handler := httpx.SameOriginGuardExempt(root, http.MethodPost, "/api/v1/plaid/webhook")
	if verifier != nil {
		handler = access.GuardExempt(
			handler,
			verifier,
			*devTrust,
			http.MethodPost,
			"/api/v1/plaid/webhook",
		)
	}
	handler = httpx.SecurityHeaders(handler)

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
