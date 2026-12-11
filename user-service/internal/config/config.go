package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// Config holds runtime configuration for the user service.
type Config struct {
	Port   int
	DBPath string
	Debug  bool
}

// Validate checks that all runtime configuration values are valid.
func (c Config) Validate() error {
	var errs []string
	if c.Port < 1 || c.Port > 65535 {
		errs = append(errs, fmt.Sprintf("port must be between 1 and 65535, got %d", c.Port))
	}
	if strings.TrimSpace(c.DBPath) == "" {
		errs = append(errs, "db path must not be empty")
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// Load reads and validates configuration from environment variables and CLI flags.
// CLI flags take precedence over environment variables, which override defaults.
func Load() (Config, error) {
	return loadFrom(os.Args[1:], os.Getenv, flag.ExitOnError, os.Stderr)
}

func loadFrom(args []string, getenv func(string) string, errorHandling flag.ErrorHandling, errOut io.Writer) (Config, error) {
	defaultPort := getEnvInt(getenv, "PORT", 6001)
	defaultDB := getEnvString(getenv, "DB_PATH", "users.db")
	defaultDebug := getEnvBool(getenv, "DEBUG", true)

	fs := flag.NewFlagSet("user-service", errorHandling)
	fs.SetOutput(errOut)
	port := fs.Int("port", defaultPort, "Port number to run the user service on")
	dbPath := fs.String("db", defaultDB, "Path to the SQLite database file")
	debug := fs.Bool("debug", defaultDebug, "Run in debug mode")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	cfg := Config{
		Port:   *port,
		DBPath: strings.TrimSpace(*dbPath),
		Debug:  *debug,
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return cfg, nil
}

func getEnvString(getenv func(string) string, key, fallback string) string {
	if v := getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(getenv func(string) string, key string, fallback int) int {
	if v := getenv(key); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func getEnvBool(getenv func(string) string, key string, fallback bool) bool {
	if v := getenv(key); v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			return parsed
		}
	}
	return fallback
}
