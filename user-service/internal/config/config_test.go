package config

import (
	"flag"
	"io"
	"testing"
)

func mapEnv(values map[string]string) func(string) string {
	return func(k string) string { return values[k] }
}

func TestLoadFrom_DefaultsEnvAndFlags(t *testing.T) {
	cfg, err := loadFrom(nil, mapEnv(nil), flag.ContinueOnError, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error with defaults: %v", err)
	}
	if cfg.Port != 6001 || cfg.DBPath != "users.db" || !cfg.Debug {
		t.Fatalf("unexpected default config: %+v", cfg)
	}

	env := mapEnv(map[string]string{
		"PORT":    "7001",
		"DB_PATH": "/data/env.db",
		"DEBUG":   "false",
	})
	cfg, err = loadFrom([]string{"--port=7002"}, env, flag.ContinueOnError, io.Discard)
	if err != nil {
		t.Fatalf("unexpected error with env+flag: %v", err)
	}
	if cfg.Port != 7002 || cfg.DBPath != "/data/env.db" || cfg.Debug {
		t.Fatalf("expected flag to override env, got %+v", cfg)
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
		{name: "empty db path", args: []string{"--db=   "}},
		{name: "invalid env port", env: map[string]string{"PORT": "-5"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := loadFrom(tc.args, mapEnv(tc.env), flag.ContinueOnError, io.Discard); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}
