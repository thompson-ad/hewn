// Package authntest is a real, local token issuer for tests: an RSA key, a
// JWKS endpoint served by net/http, and real RS256 JWTs. Nothing is stubbed;
// the verifier under test fetches and checks keys exactly as in production.
package authntest

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Issuer is a test authorization server. URL is its issuer identifier and
// JWKSURL its key set, both on a real loopback listener.
type Issuer struct {
	URL      string
	JWKSURL  string
	Audience string // the audience tokens carry by default

	mu   sync.Mutex
	keys []signingKey // published in the JWKS; the last one signs
	gen  int
}

type signingKey struct {
	kid string
	key *rsa.PrivateKey
}

// RSA keys are slow to generate under -race; tests share a small pool.
var keyPool = sync.OnceValues(func() ([]*rsa.PrivateKey, error) {
	keys := make([]*rsa.PrivateKey, 4)
	for i := range keys {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return nil, err
		}
		keys[i] = k
	}
	return keys, nil
})

func poolKey(tb testing.TB, i int) *rsa.PrivateKey {
	tb.Helper()
	keys, err := keyPool()
	if err != nil {
		tb.Fatalf("authntest: generate keys: %v", err)
	}
	return keys[i%len(keys)]
}

// NewIssuer starts an issuer for audience on a loopback listener, stopped at cleanup.
func NewIssuer(tb testing.TB, audience string) *Issuer {
	tb.Helper()
	iss := newIssuer(tb, audience)
	srv := httptest.NewServer(iss.Handler())
	tb.Cleanup(srv.Close)
	iss.URL = srv.URL
	iss.JWKSURL = srv.URL + "/oauth2/jwks"
	return iss
}

// NewInMemoryIssuer is an issuer with no listener, for synctest bubbles,
// where a goroutine blocked on a socket would stop fake time. Its URL is
// nominal; fetch its JWKS with Client.
func NewInMemoryIssuer(tb testing.TB, audience string) *Issuer {
	tb.Helper()
	iss := newIssuer(tb, audience)
	iss.URL = "https://issuer.test"
	iss.JWKSURL = iss.URL + "/oauth2/jwks"
	return iss
}

func newIssuer(tb testing.TB, audience string) *Issuer {
	tb.Helper()
	iss := &Issuer{Audience: audience}
	iss.keys = []signingKey{{kid: "key-0", key: poolKey(tb, 0)}}
	return iss
}

// Handler serves the JWKS at /oauth2/jwks.
func (iss *Issuer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /oauth2/jwks", func(w http.ResponseWriter, _ *http.Request) {
		iss.mu.Lock()
		type jwk struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Use string `json:"use"`
			Alg string `json:"alg"`
			N   string `json:"n"`
			E   string `json:"e"`
		}
		var set struct {
			Keys []jwk `json:"keys"`
		}
		for _, k := range iss.keys {
			pub := k.key.PublicKey
			set.Keys = append(set.Keys, jwk{
				Kty: "RSA", Kid: k.kid, Use: "sig", Alg: "RS256",
				N: base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
				E: base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
			})
		}
		iss.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(set)
	})
	return mux
}

// Client is an *http.Client whose transport serves the issuer's handler in
// process: real HTTP semantics, no socket.
func (iss *Issuer) Client() *http.Client {
	return &http.Client{Transport: handlerTransport{iss.Handler()}}
}

type handlerTransport struct{ h http.Handler }

func (t handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	t.h.ServeHTTP(rec, r)
	return rec.Result(), nil
}

// Rotate publishes a new signing key and retires the old one from the JWKS.
// Tokens minted afterwards carry the new kid.
func (iss *Issuer) Rotate(tb testing.TB) {
	tb.Helper()
	iss.mu.Lock()
	defer iss.mu.Unlock()
	iss.gen++
	iss.keys = []signingKey{{kid: "key-" + strconv.Itoa(iss.gen), key: poolKey(tb, iss.gen)}}
}

// TokenOption changes one aspect of a minted token.
type TokenOption func(*tokenSpec)

type tokenSpec struct {
	claims     jwt.MapClaims
	hs256      bool
	unknownKID bool
}

// Audience sets the aud claim.
func Audience(aud string) TokenOption { return func(s *tokenSpec) { s.claims["aud"] = aud } }

// IssuedBy sets the iss claim.
func IssuedBy(iss string) TokenOption { return func(s *tokenSpec) { s.claims["iss"] = iss } }

// ExpiresAt sets the exp claim.
func ExpiresAt(t time.Time) TokenOption { return func(s *tokenSpec) { s.claims["exp"] = t.Unix() } }

// NoExpiry omits the exp claim.
func NoExpiry() TokenOption { return func(s *tokenSpec) { delete(s.claims, "exp") } }

// NoSubject omits the sub claim.
func NoSubject() TokenOption { return func(s *tokenSpec) { delete(s.claims, "sub") } }

// HS256 signs with HMAC instead of RS256 (an algorithm-confusion attempt).
func HS256() TokenOption { return func(s *tokenSpec) { s.hs256 = true } }

// UnknownKID signs with a key the JWKS has never published.
func UnknownKID() TokenOption { return func(s *tokenSpec) { s.unknownKID = true } }

// Token mints a JWT for subject: RS256, signed by the current key, issued by
// this issuer for its audience, expiring in an hour (by time.Now, which is
// fake inside a synctest bubble).
func (iss *Issuer) Token(tb testing.TB, subject string, opts ...TokenOption) string {
	tb.Helper()
	now := time.Now()
	spec := tokenSpec{claims: jwt.MapClaims{
		"iss": iss.URL,
		"aud": iss.Audience,
		"sub": subject,
		"iat": now.Unix(),
		"exp": now.Add(time.Hour).Unix(),
	}}
	for _, o := range opts {
		o(&spec)
	}
	iss.mu.Lock()
	current := iss.keys[len(iss.keys)-1]
	iss.mu.Unlock()

	var (
		signed string
		err    error
	)
	switch {
	case spec.hs256:
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, spec.claims)
		tok.Header["kid"] = current.kid
		// The HMAC secret is the public modulus, the classic confusion attack.
		signed, err = tok.SignedString(current.key.N.Bytes())
	case spec.unknownKID:
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, spec.claims)
		tok.Header["kid"] = "never-published"
		signed, err = tok.SignedString(poolKey(tb, 3))
	default:
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, spec.claims)
		tok.Header["kid"] = current.kid
		signed, err = tok.SignedString(current.key)
	}
	if err != nil {
		tb.Fatalf("authntest: sign token: %v", err)
	}
	return signed
}
