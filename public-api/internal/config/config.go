package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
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

// Validate checks that all runtime configuration values are valid.
func (c Config) Validate() error {
	var errs []string
	if c.Port < 1 || c.Port > 65535 {
		errs = append(errs, fmt.Sprintf("port must be between 1 and 65535, got %d", c.Port))
	}
	if err := validateHTTPURL("listing_service_url", c.ListingServiceURL); err != nil {
		errs = append(errs, err.Error())
	}
	if err := validateHTTPURL("user_service_url", c.UserServiceURL); err != nil {
		errs = append(errs, err.Error())
	}
	if c.HTTPTimeout <= 0 {
		errs = append(errs, fmt.Sprintf("http_timeout must be greater than 0, got %s", c.HTTPTimeout))
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func validateHTTPURL(name, raw string) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("%s must not be empty", name)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%s must be a valid http(s) URL, got %q", name, raw)
	}
	return nil
}

// Load reads and validates configuration from environment variables and CLI flags.
// CLI flags take precedence over environment variables, which override defaults.
func Load() (Config, error) {
	return loadFrom(os.Args[1:], os.Getenv, flag.ExitOnError, os.Stderr)
}

func loadFrom(args []string, getenv func(string) string, errorHandling flag.ErrorHandling, errOut io.Writer) (Config, error) {
	defaultPort := getEnvInt(getenv, "PORT", 8080)
	defaultListingURL := getEnvString(getenv, "LISTING_SERVICE_URL", "http://localhost:6000")
	defaultUserURL := getEnvString(getenv, "USER_SERVICE_URL", "http://localhost:6001")
	defaultTimeout := getEnvDuration(getenv, "HTTP_TIMEOUT", 5*time.Second)
	defaultDebug := getEnvBool(getenv, "DEBUG", true)

	fs := flag.NewFlagSet("public-api", errorHandling)
	fs.SetOutput(errOut)
	port := fs.Int("port", defaultPort, "Port number to run the public API on")
	listingURL := fs.String("listing-service-url", defaultListingURL, "Base URL of the listing service")
	userURL := fs.String("user-service-url", defaultUserURL, "Base URL of the user service")
	httpTimeout := fs.Duration("http-timeout", defaultTimeout, "HTTP client timeout for downstream service calls")
	debug := fs.Bool("debug", defaultDebug, "Run in debug mode")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	cfg := Config{
		Port:              *port,
		ListingServiceURL: strings.TrimRight(strings.TrimSpace(*listingURL), "/"),
		UserServiceURL:    strings.TrimRight(strings.TrimSpace(*userURL), "/"),
		HTTPTimeout:       *httpTimeout,
		Debug:             *debug,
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

func getEnvDuration(getenv func(string) string, key string, fallback time.Duration) time.Duration {
	if v := getenv(key); v != "" {
		if parsed, err := time.ParseDuration(v); err == nil {
			return parsed
		}
	}
	return fallback
}
