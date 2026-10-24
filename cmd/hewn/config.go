package main

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"strconv"
	"strings"
)

// config is the process configuration (design §10.1), read through an
// injected getenv with defaults from cmp.Or.
type config struct {
	Env        string // production | development
	Addr       string
	DBPath     string
	PublicURL  string
	Issuer     string
	Audience   string
	JWKSURL    string
	DevToken   string
	DevSubject string
	LogLevel   slog.Level

	// RateBurst and RatePerSecond are the per-account rate limit; 0 leaves
	// each to the server's default (decision 0051).
	RateBurst     int
	RatePerSecond float64

	// ConfirmWithHost lets a write ask a host that can show a form to
	// confirm it (decision 0057): HEWN_CONFIRM_WITH_HOST=1. Off by default,
	// and deploy/hewn.env does not set it.
	ConfirmWithHost bool
}

const (
	envProduction  = "production"
	envDevelopment = "development"
)

// loadConfig reads every variable and applies defaults. It validates only what
// every subcommand needs; serve adds validateServe.
func loadConfig(getenv func(string) string) (config, error) {
	c := config{
		Env:        cmp.Or(getenv("HEWN_ENV"), envProduction),
		Addr:       cmp.Or(getenv("HEWN_ADDR"), "127.0.0.1:8080"),
		DBPath:     cmp.Or(getenv("HEWN_DB_PATH"), "/var/lib/hewn/hewn.db"),
		PublicURL:  strings.TrimRight(cmp.Or(getenv("HEWN_PUBLIC_URL"), "https://app.hewn.me"), "/"),
		Issuer:     strings.TrimRight(getenv("OAUTH_ISSUER"), "/"),
		DevToken:   getenv("HEWN_DEV_TOKEN"),
		DevSubject: cmp.Or(getenv("HEWN_DEV_SUBJECT"), "dev"),
	}
	c.Audience = cmp.Or(getenv("OAUTH_AUDIENCE"), c.PublicURL+"/mcp")
	if c.Issuer != "" {
		c.JWKSURL = cmp.Or(getenv("OAUTH_JWKS_URL"), c.Issuer+"/oauth2/jwks")
	} else {
		c.JWKSURL = getenv("OAUTH_JWKS_URL")
	}
	if err := c.LogLevel.UnmarshalText([]byte(cmp.Or(getenv("HEWN_LOG_LEVEL"), "info"))); err != nil {
		return config{}, fmt.Errorf("HEWN_LOG_LEVEL: %w", err)
	}
	if v := getenv("HEWN_RATE_BURST"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return config{}, fmt.Errorf("HEWN_RATE_BURST must be a whole number of calls, at least 1, got %q", v)
		}
		c.RateBurst = n
	}
	if v := getenv("HEWN_RATE_PER_SECOND"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || !(f > 0) || math.IsInf(f, 0) {
			return config{}, fmt.Errorf("HEWN_RATE_PER_SECOND must be a number of calls a second above 0, got %q", v)
		}
		c.RatePerSecond = f
	}
	switch v := getenv("HEWN_CONFIRM_WITH_HOST"); v {
	case "", "0":
	case "1":
		c.ConfirmWithHost = true
	default:
		return config{}, fmt.Errorf("HEWN_CONFIRM_WITH_HOST must be 1 (on) or 0 (off), got %q", v)
	}
	if c.Env != envProduction && c.Env != envDevelopment {
		return config{}, fmt.Errorf("HEWN_ENV must be %q or %q, got %q", envProduction, envDevelopment, c.Env)
	}
	if strings.TrimSpace(c.DBPath) == "" {
		return config{}, errors.New("HEWN_DB_PATH is empty")
	}
	return c, nil
}

// validateServe checks what only serve needs: an issuer in production, a
// usable public URL, and that the dev token never reaches production (§9).
func (c config) validateServe() error {
	if c.DevToken != "" && c.Env == envProduction {
		return errors.New("HEWN_DEV_TOKEN is set while HEWN_ENV=production; refusing to start")
	}
	if c.Env == envProduction && c.Issuer == "" {
		return errors.New("OAUTH_ISSUER is required in production")
	}
	if c.Env == envDevelopment && c.Issuer == "" && c.DevToken == "" {
		return errors.New("development needs OAUTH_ISSUER or HEWN_DEV_TOKEN, or no token can ever be accepted")
	}
	u, err := url.Parse(c.PublicURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("HEWN_PUBLIC_URL must be an absolute http(s) URL, got %q", c.PublicURL)
	}
	if c.Env == envProduction && u.Scheme != "https" {
		return fmt.Errorf("HEWN_PUBLIC_URL must be https in production, got %q", c.PublicURL)
	}
	if c.Issuer != "" {
		u, err := url.Parse(c.Issuer)
		ok := err == nil && u.Host != "" && (u.Scheme == "https" || (c.Env == envDevelopment && u.Scheme == "http"))
		if !ok {
			return fmt.Errorf("OAUTH_ISSUER must be an absolute https URL, got %q", c.Issuer)
		}
	}
	return nil
}
