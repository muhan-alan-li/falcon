package config

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	DefaultDataDir = "./data"
	DefaultAddr    = "127.0.0.1:8080"
)

type Config struct {
	DataDir string
	Addr    string

	// Cloudflare Access. Both values must be set to enable the token guard.
	AccessTeamDomain string
	AccessAudience   string

	// DevTrustLocal lets a request with no Access token pass. Development only.
	DevTrustLocal bool

	// DevUserEmail is the user for a request with no Access token.
	// Development only. The value comes from BUDGET_DEV_USER.
	DevUserEmail string
}

// Load reads the configuration from the environment.
func Load() Config {
	return Config{
		DataDir:          envOr("BUDGET_DATA_DIR", DefaultDataDir),
		Addr:             envOr("BUDGET_ADDR", DefaultAddr),
		AccessTeamDomain: os.Getenv("BUDGET_ACCESS_TEAM_DOMAIN"),
		AccessAudience:   os.Getenv("BUDGET_ACCESS_AUDIENCE"),
		DevTrustLocal:    envBool("BUDGET_DEV_TRUST_LOCAL"),
		DevUserEmail:     os.Getenv("BUDGET_DEV_USER"),
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string) bool {
	v := strings.ToLower(os.Getenv(key))
	return v == "1" || v == "true" || v == "yes"
}

func (c Config) DBPath() string     { return filepath.Join(c.DataDir, "budget.db") }
func (c Config) ImportsDir() string { return filepath.Join(c.DataDir, "imports") }
func (c Config) BackupsDir() string { return filepath.Join(c.DataDir, "backups") }

// EnsureDirs creates the data directory tree.
func (c Config) EnsureDirs() error {
	for _, dir := range []string{c.DataDir, c.ImportsDir(), c.BackupsDir()} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}
