package config

import (
	"flag"
	"io"
	"testing"
	"time"
)

func mapEnv(values map[string]string) func(string) string {
	return func(k string) string { return values[k] }
}

func TestLoadFrom_DefaultsEnvAndFlags(t *testing.T) {
	cfg, err := loadFrom(nil, mapEnv(nil), flag.ContinueOnError, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error with defaults: %v", err)
	}
	if cfg.Port != 8080 || cfg.ListingServiceURL != "http://localhost:6000" || cfg.UserServiceURL != "http://localhost:6001" || cfg.HTTPTimeout != 5*time.Second || !cfg.Debug {
		t.Fatalf("unexpected default config: %+v", cfg)
	}

	env := mapEnv(map[string]string{
		"PORT":                "8081",
		"LISTING_SERVICE_URL": "http://listing-service:6000/",
		"USER_SERVICE_URL":    "https://user-service:6001/",
		"HTTP_TIMEOUT":        "3s",
		"DEBUG":               "false",
	})
	cfg, err = loadFrom([]string{"--port=8082"}, env, flag.ContinueOnError, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error with env+flag: %v", err)
	}
	if cfg.Port != 8082 || cfg.ListingServiceURL != "http://listing-service:6000" || cfg.UserServiceURL != "https://user-service:6001" || cfg.HTTPTimeout != 3*time.Second || cfg.Debug {
		t.Fatalf("unexpected merged config: %+v", cfg)
	}
}

func TestLoadFrom_ValidationErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		env  map[string]string
	}{
		{name: "port zero", args: []string{"--port=0"}},
		{name: "port above 65535", args: []string{"--port=70000"}},
		{name: "empty listing url", args: []string{"--listing-service-url=   "}},
		{name: "invalid listing url scheme", args: []string{"--listing-service-url=ftp://listing:6000"}},
		{name: "missing user url host", args: []string{"--user-service-url=http://"}},
		{name: "non-positive timeout", args: []string{"--http-timeout=0s"}},
		{name: "negative env timeout", env: map[string]string{"HTTP_TIMEOUT": "-2s"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := loadFrom(tc.args, mapEnv(tc.env), flag.ContinueOnError, io.Discard); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}
