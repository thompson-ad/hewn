package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

// env builds a getenv from pairs; tests never use t.Setenv (design §11.1 CLI).
func env(pairs ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i+1 < len(pairs); i += 2 {
		m[pairs[i]] = pairs[i+1]
	}
	return func(k string) string { return m[k] }
}

func TestVersionPrintsDev(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{"version"}, env(), &stdout, &stderr); err != nil {
		t.Fatalf("run version: %v", err)
	}
	if got := stdout.String(); got != "dev\n" {
		t.Errorf("version printed %q, want %q", got, "dev\n")
	}
}

func TestUnknownCommandIsUsageError(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"frobnicate"}} {
		var stdout, stderr bytes.Buffer
		err := run(t.Context(), args, env(), &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), "usage: hewn") {
			t.Errorf("run(%q) = %v, want a usage error", args, err)
		}
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	t.Parallel()
	c, err := loadConfig(env())
	if err != nil {
		t.Fatal(err)
	}
	want := config{
		Env:        "production",
		Addr:       "127.0.0.1:8080",
		DBPath:     "/var/lib/hewn/hewn.db",
		PublicURL:  "https://app.hewn.me",
		Audience:   "https://app.hewn.me/mcp",
		DevSubject: "dev",
		LogLevel:   slog.LevelInfo,
	}
	if c != want {
		t.Errorf("defaults:\n got %+v\nwant %+v", c, want)
	}
}

func TestLoadConfigDerivesFromIssuer(t *testing.T) {
	t.Parallel()
	c, err := loadConfig(env("OAUTH_ISSUER", "https://hewn.authkit.app/", "HEWN_LOG_LEVEL", "debug"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Issuer != "https://hewn.authkit.app" {
		t.Errorf("issuer = %q, want the trailing slash trimmed", c.Issuer)
	}
	if c.JWKSURL != "https://hewn.authkit.app/oauth2/jwks" {
		t.Errorf("jwks = %q", c.JWKSURL)
	}
	if c.LogLevel != slog.LevelDebug {
		t.Errorf("log level = %v", c.LogLevel)
	}
}

// The rate limit is left to the server's defaults unless both are given, as
// a scratch server measuring load does (decision 0051).
func TestLoadConfigReadsTheRateLimit(t *testing.T) {
	t.Parallel()
	c, err := loadConfig(env("HEWN_RATE_BURST", "1000", "HEWN_RATE_PER_SECOND", "2.5"))
	if err != nil {
		t.Fatal(err)
	}
	if c.RateBurst != 1000 || c.RatePerSecond != 2.5 {
		t.Errorf("rate limit = %d, %v", c.RateBurst, c.RatePerSecond)
	}
}

// A write asks the host to confirm it only when HEWN_CONFIRM_WITH_HOST is 1
// (decision 0057); unset, it is off.
func TestLoadConfigReadsConfirmWithHost(t *testing.T) {
	t.Parallel()
	for value, want := range map[string]bool{"": false, "0": false, "1": true} {
		c, err := loadConfig(env("HEWN_CONFIRM_WITH_HOST", value))
		if err != nil || c.ConfirmWithHost != want {
			t.Errorf("HEWN_CONFIRM_WITH_HOST=%q: %v, %v; want %v", value, c.ConfirmWithHost, err, want)
		}
	}
}

func TestLoadConfigRejects(t *testing.T) {
	t.Parallel()
	tests := map[string]func(string) string{
		"unknown env":              env("HEWN_ENV", "staging"),
		"bad log level":            env("HEWN_LOG_LEVEL", "loud"),
		"blank db path":            env("HEWN_DB_PATH", "  "),
		"a burst that isn't one":   env("HEWN_RATE_BURST", "lots"),
		"a fractional burst":       env("HEWN_RATE_BURST", "1.5"),
		"a burst below one":        env("HEWN_RATE_BURST", "0"),
		"a rate that isn't one":    env("HEWN_RATE_PER_SECOND", "fast"),
		"a rate of zero":           env("HEWN_RATE_PER_SECOND", "0"),
		"a negative rate":          env("HEWN_RATE_PER_SECOND", "-1"),
		"a rate that isn't finite": env("HEWN_RATE_PER_SECOND", "Inf"),
		"a confirm that isn't 0/1": env("HEWN_CONFIRM_WITH_HOST", "yes"),
	}
	for name, getenv := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := loadConfig(getenv); err == nil {
				t.Error("loadConfig accepted it")
			}
		})
	}
}

func TestValidateServe(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		getenv  func(string) string
		wantErr string
	}{
		{"production with issuer", env("OAUTH_ISSUER", "https://hewn.authkit.app"), ""},
		{"production without issuer", env(), "OAUTH_ISSUER is required"},
		{"dev token in production", env("OAUTH_ISSUER", "https://hewn.authkit.app", "HEWN_DEV_TOKEN", "x"), "refusing to start"},
		{"development with dev token", env("HEWN_ENV", "development", "HEWN_DEV_TOKEN", "x", "HEWN_PUBLIC_URL", "http://127.0.0.1:8080"), ""},
		{"development with nothing", env("HEWN_ENV", "development"), "no token can ever be accepted"},
		{"http public url in production", env("OAUTH_ISSUER", "https://hewn.authkit.app", "HEWN_PUBLIC_URL", "http://app.hewn.me"), "must be https"},
		{"relative public url", env("HEWN_ENV", "development", "HEWN_DEV_TOKEN", "x", "HEWN_PUBLIC_URL", "app.hewn.me"), "absolute"},
		{"http issuer in production", env("OAUTH_ISSUER", "http://hewn.authkit.app"), "OAUTH_ISSUER must be"},
		{"http issuer in development", env("HEWN_ENV", "development", "OAUTH_ISSUER", "http://127.0.0.1:9999"), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c, err := loadConfig(tt.getenv)
			if err != nil {
				t.Fatal(err)
			}
			err = c.validateServe()
			switch {
			case tt.wantErr == "" && err != nil:
				t.Errorf("unexpected error: %v", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Errorf("error = %v, want one containing %q", err, tt.wantErr)
			}
		})
	}
}
