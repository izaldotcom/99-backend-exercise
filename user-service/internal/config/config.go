package config

import (
	"flag"
	"os"
	"strconv"
)

// Config holds runtime configuration for the user service.
type Config struct {
	Port   int
	DBPath string
	Debug  bool
}

// Load reads configuration from environment variables and CLI flags.
// CLI flags take precedence over environment variables, which override defaults.
func Load() Config {
	defaultPort := getEnvInt("PORT", 6001)
	defaultDB := getEnvString("DB_PATH", "users.db")
	defaultDebug := getEnvBool("DEBUG", true)

	port := flag.Int("port", defaultPort, "Port number to run the user service on")
	dbPath := flag.String("db", defaultDB, "Path to the SQLite database file")
	debug := flag.Bool("debug", defaultDebug, "Run in debug mode")
	flag.Parse()

	return Config{
		Port:   *port,
		DBPath: *dbPath,
		Debug:  *debug,
	}
}

func getEnvString(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			return parsed
		}
	}
	return fallback
}
