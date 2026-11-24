package config

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultDataDir = "./data"
	DefaultAddr    = "127.0.0.1:8080"

	DefaultPlaidSyncInterval = 6 * time.Hour
	DefaultPlaidMaxItems     = 2

	// A centroid score is a cosine value, not a probability, so it is lower
	// than a classifier probability for the same confident match.
	DefaultClassifyThreshold = 0.50
)

// Config holds the runtime settings of the server.
type Config struct {
	DataDir string
	Addr    string

	// Cloudflare Access. Both values must be set to enable the token guard.
	AccessTeamDomain string
	AccessAudience   string

	// AllowedEmails limits the app to these verified emails. The value comes
	// from BUDGET_ALLOWED_EMAILS as a comma-separated list. An empty list
	// admits nobody, so the server refuses to start without one.
	AllowedEmails []string

	// ConnectionsEmails limits the Connections view to these verified emails.
	// The value comes from BUDGET_CONNECTIONS_EMAILS as a comma-separated list.
	// Other users see the Import view.
	ConnectionsEmails []string

	// DevTrustLocal lets a request with no Access token pass. Development only.
	DevTrustLocal bool

	// DevUserEmail is the user for a request with no Access token.
	// Development only. The value comes from BUDGET_DEV_USER.
	DevUserEmail string

	// Plaid settings.
	PlaidEnabled      bool
	PlaidEnv          string
	PlaidClientID     string
	PlaidSecret       string
	PlaidWebhookURL   string
	PlaidRedirectURI  string
	PlaidTokenKey     string
	PlaidSyncInterval time.Duration
	PlaidMaxItems     int

	// Classify enables transaction labeling and sets the minimum centroid
	// score for an automatic label.
	ClassifyEnabled   bool
	ClassifyThreshold float64
}

// Load reads the configuration from the environment.
func Load() Config {
	return Config{
		DataDir:           envOr("BUDGET_DATA_DIR", DefaultDataDir),
		Addr:              envOr("BUDGET_ADDR", DefaultAddr),
		AccessTeamDomain:  os.Getenv("BUDGET_ACCESS_TEAM_DOMAIN"),
		AccessAudience:    os.Getenv("BUDGET_ACCESS_AUDIENCE"),
		AllowedEmails:     ParseEmails(os.Getenv("BUDGET_ALLOWED_EMAILS")),
		ConnectionsEmails: ParseEmails(os.Getenv("BUDGET_CONNECTIONS_EMAILS")),
		DevTrustLocal:     envBool("BUDGET_DEV_TRUST_LOCAL"),
		DevUserEmail:      os.Getenv("BUDGET_DEV_USER"),

		PlaidEnabled:      envBool("BUDGET_PLAID_ENABLED"),
		PlaidEnv:          strings.TrimSpace(os.Getenv("BUDGET_PLAID_ENV")),
		PlaidClientID:     strings.TrimSpace(os.Getenv("BUDGET_PLAID_CLIENT_ID")),
		PlaidSecret:       strings.TrimSpace(os.Getenv("BUDGET_PLAID_SECRET")),
		PlaidWebhookURL:   strings.TrimSpace(os.Getenv("BUDGET_PLAID_WEBHOOK_URL")),
		PlaidRedirectURI:  strings.TrimSpace(os.Getenv("BUDGET_PLAID_REDIRECT_URI")),
		PlaidTokenKey:     strings.TrimSpace(os.Getenv("BUDGET_PLAID_TOKEN_KEY")),
		PlaidSyncInterval: plaidSyncInterval(),
		PlaidMaxItems:     plaidMaxItems(),

		ClassifyEnabled:   envBool("BUDGET_CLASSIFY_ENABLED"),
		ClassifyThreshold: classifyThreshold(),
	}
}

func classifyThreshold() float64 {
	v := strings.TrimSpace(os.Getenv("BUDGET_CLASSIFY_THRESHOLD"))
	if v == "" {
		return DefaultClassifyThreshold
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0 || f > 1 || math.IsNaN(f) {
		return DefaultClassifyThreshold
	}
	return f
}

func plaidMaxItems() int {
	v := strings.TrimSpace(os.Getenv("BUDGET_PLAID_MAX_ITEMS"))
	if v == "" {
		return DefaultPlaidMaxItems
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func plaidSyncInterval() time.Duration {
	v := strings.TrimSpace(os.Getenv("BUDGET_PLAID_SYNC_INTERVAL"))
	if v == "" {
		return DefaultPlaidSyncInterval
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0
	}
	return d
}

// ParseEmails normalizes a comma-separated email list. It trims spaces,
// lowercases each address, drops empty parts, and removes duplicates.
// The order of first appearance is kept.
func ParseEmails(raw string) []string {
	out := []string{}
	seen := map[string]struct{}{}
	for _, part := range strings.Split(raw, ",") {
		email := strings.ToLower(strings.TrimSpace(part))
		if email == "" {
			continue
		}
		if _, dup := seen[email]; dup {
			continue
		}
		seen[email] = struct{}{}
		out = append(out, email)
	}
	return out
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	return v == "1" || v == "true" || v == "yes"
}

func (c Config) DBPath() string     { return filepath.Join(c.DataDir, "budget.db") }
func (c Config) ImportsDir() string { return filepath.Join(c.DataDir, "imports") }
func (c Config) BackupsDir() string { return filepath.Join(c.DataDir, "backups") }

// EnsureDirs creates the data directory tree.
func (c Config) EnsureDirs() error {
	for _, dir := range []string{c.DataDir, c.ImportsDir(), c.BackupsDir()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

// PlaidBaseURL returns the Plaid API base URL for the configured environment.
func (c Config) PlaidBaseURL() string {
	switch c.PlaidEnv {
	case "sandbox":
		return "https://sandbox.plaid.com"
	case "production":
		return "https://production.plaid.com"
	default:
		return ""
	}
}

// PlaidConfigured reports whether the Plaid configuration is complete.
// It returns nil when Plaid is not enabled.
func (c Config) PlaidConfigured() error {
	if !c.PlaidEnabled {
		return nil
	}
	switch c.PlaidEnv {
	case "sandbox", "production":
	default:
		return fmt.Errorf("plaid environment must be sandbox or production")
	}
	if c.PlaidClientID == "" {
		return fmt.Errorf("plaid client id is required")
	}
	if c.PlaidSecret == "" {
		return fmt.Errorf("plaid secret is required")
	}
	if c.PlaidTokenKey == "" {
		return fmt.Errorf("plaid token key is required")
	}
	if c.PlaidSyncInterval <= 0 {
		return fmt.Errorf("plaid sync interval must be greater than zero")
	}
	if c.PlaidMaxItems <= 0 {
		return fmt.Errorf("plaid max items must be greater than zero")
	}
	return nil
}
