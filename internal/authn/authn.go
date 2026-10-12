// Package authn verifies the bearer tokens WorkOS AuthKit issues (design §9).
//
// Hewn is only an OAuth resource server: it checks an RS256 JWT's signature
// against the issuer's JWKS, its issuer, audience and expiry, and hands the
// subject to the MCP edge as an auth.TokenInfo. It issues nothing and stores
// no OAuth state. It imports nothing internal (enforced by internal/arch).
package authn

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/modelcontextprotocol/go-sdk/auth"
)

// Config configures a Verifier.
type Config struct {
	Issuer   string // e.g. https://<subdomain>.authkit.app; empty accepts no JWT (development with a dev token only)
	Audience string // the MCP URL, e.g. https://app.hewn.me/mcp
	JWKSURL  string // default <Issuer>/oauth2/jwks

	// DevToken, if set, is accepted for DevSubject. The caller must only set it
	// when HEWN_ENV=development (cmd refuses to start otherwise).
	DevToken   string
	DevSubject string

	Now        func() time.Time // nil means time.Now
	HTTPClient *http.Client     // for the JWKS; nil means http.DefaultClient
	Log        *slog.Logger     // JWKS refresh failures; nil means slog.Default()
}

// Verifier checks bearer tokens. Its Verify method is an auth.TokenVerifier.
type Verifier struct {
	keys       keyfunc.Keyfunc // nil when there is no issuer
	issuer     string
	audience   string
	devToken   string
	devSubject string
	now        func() time.Time
}

// JWKS refresh settings (design §9).
const (
	refreshInterval  = 15 * time.Minute
	jwksHTTPTimeout  = 5 * time.Second
	rateLimitWaitMax = 2 * time.Second
	leeway           = 60 * time.Second
)

// New builds a Verifier. The JWKS refreshes in the background until ctx
// ends; an unknown kid triggers a rate-limited refresh. The first fetch
// happens here and waits at most the 5s HTTP timeout; if it fails the
// verifier still starts and keeps retrying.
func New(ctx context.Context, cfg Config) (*Verifier, error) {
	if cfg.Issuer == "" && cfg.DevToken == "" {
		return nil, errors.New("authn: an issuer or a dev token is required")
	}
	if cfg.Issuer != "" && cfg.Audience == "" {
		return nil, errors.New("authn: an audience is required with an issuer")
	}
	v := &Verifier{
		issuer:     cfg.Issuer,
		audience:   cfg.Audience,
		devToken:   cfg.DevToken,
		devSubject: cfg.DevSubject,
		now:        cfg.Now,
	}
	if v.now == nil {
		v.now = time.Now
	}
	if v.devSubject == "" {
		v.devSubject = "dev"
	}
	if cfg.Issuer == "" {
		return v, nil
	}
	jwksURL := cfg.JWKSURL
	if jwksURL == "" {
		jwksURL = cfg.Issuer + "/oauth2/jwks"
	}
	log := cfg.Log
	if log == nil {
		log = slog.Default()
	}
	keys, err := keyfunc.NewDefaultOverrideCtx(ctx, []string{jwksURL}, keyfunc.Override{
		Client:           cfg.HTTPClient,
		RefreshInterval:  refreshInterval,
		HTTPTimeout:      jwksHTTPTimeout,
		RateLimitWaitMax: rateLimitWaitMax,
		RefreshErrorHandlerFunc: func(u string) func(context.Context, error) {
			return func(ctx context.Context, err error) {
				log.WarnContext(ctx, "jwks refresh failed", "url", u, "error", err.Error())
			}
		},
	})
	if err != nil {
		return nil, fmt.Errorf("authn: jwks: %w", err)
	}
	v.keys = keys
	return v, nil
}

// Verify checks raw and returns the subject and expiry. Every failure wraps
// auth.ErrInvalidToken, so the SDK middleware answers 401, never 500.
func (v *Verifier) Verify(ctx context.Context, raw string, _ *http.Request) (*auth.TokenInfo, error) {
	if v.devToken != "" && subtle.ConstantTimeCompare([]byte(raw), []byte(v.devToken)) == 1 {
		return &auth.TokenInfo{UserID: v.devSubject, Expiration: v.now().Add(time.Hour)}, nil
	}
	if v.keys == nil {
		return nil, fmt.Errorf("%w: no issuer is configured", auth.ErrInvalidToken)
	}
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(raw, &claims, v.keys.KeyfuncCtx(ctx),
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience(v.audience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(leeway),
		jwt.WithTimeFunc(v.now),
	)
	if err == nil && claims.Subject == "" {
		err = errors.New("token has no subject")
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %v", auth.ErrInvalidToken, err) //nolint:errorlint // the jwt error is detail for the 401 body, not something to match on
	}
	return &auth.TokenInfo{UserID: claims.Subject, Expiration: claims.ExpiresAt.Time}, nil
}
