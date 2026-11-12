package config

import (
	"os"
	"path/filepath"
)

const (
	DefaultDataDir = "./data"
	DefaultAddr    = "127.0.0.1:8080"
)

type Config struct {
	DataDir string
	Addr    string
}

// Load reads the configuration from the environment.
func Load() Config {
	return Config{
		DataDir: envOr("BUDGET_DATA_DIR", DefaultDataDir),
		Addr:    envOr("BUDGET_ADDR", DefaultAddr),
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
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
