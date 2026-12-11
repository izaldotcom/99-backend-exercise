package config

import (
	"flag"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime configuration for the public API layer.
type Config struct {
	Port              int
	ListingServiceURL string
	UserServiceURL    string
	HTTPTimeout       time.Duration
	Debug             bool
}

// Load reads configuration from environment variables and CLI flags.
// CLI flags take precedence over environment variables, which override defaults.
func Load() Config {
	defaultPort := getEnvInt("PORT", 8080)
	defaultListingURL := getEnvString("LISTING_SERVICE_URL", "http://localhost:6000")
	defaultUserURL := getEnvString("USER_SERVICE_URL", "http://localhost:6001")
	defaultTimeout := getEnvDuration("HTTP_TIMEOUT", 5*time.Second)
	defaultDebug := getEnvBool("DEBUG", true)

	port := flag.Int("port", defaultPort, "Port number to run the public API on")
	listingURL := flag.String("listing-service-url", defaultListingURL, "Base URL of the listing service")
	userURL := flag.String("user-service-url", defaultUserURL, "Base URL of the user service")
	httpTimeout := flag.Duration("http-timeout", defaultTimeout, "HTTP client timeout for downstream service calls")
	debug := flag.Bool("debug", defaultDebug, "Run in debug mode")
	flag.Parse()

	return Config{
		Port:              *port,
		ListingServiceURL: strings.TrimRight(*listingURL, "/"),
		UserServiceURL:    strings.TrimRight(*userURL, "/"),
		HTTPTimeout:       *httpTimeout,
		Debug:             *debug,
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

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if parsed, err := time.ParseDuration(v); err == nil {
			return parsed
		}
	}
	return fallback
}
