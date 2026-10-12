package authn_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"

	"github.com/thompson-ad/hewn/internal/authn"
	"github.com/thompson-ad/hewn/internal/authn/authntest"
)

const audience = "https://app.hewn.me/mcp"

func newVerifier(t *testing.T, iss *authntest.Issuer) *authn.Verifier {
	t.Helper()
	v, err := authn.New(t.Context(), authn.Config{Issuer: iss.URL, Audience: audience, JWKSURL: iss.JWKSURL})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestVerifyAcceptsAGoodToken(t *testing.T) {
	t.Parallel()
	iss := authntest.NewIssuer(t, audience)
	v := newVerifier(t, iss)
	info, err := v.Verify(t.Context(), iss.Token(t, "user_01"), nil)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if info.UserID != "user_01" {
		t.Errorf("subject = %q", info.UserID)
	}
	if d := time.Until(info.Expiration); d < 59*time.Minute || d > time.Hour {
		t.Errorf("expiration in %v, want about an hour", d)
	}
}

// Every rejection must wrap auth.ErrInvalidToken, or the SDK answers 500 (A38).
func TestVerifyRejectsWithErrInvalidToken(t *testing.T) {
	t.Parallel()
	iss := authntest.NewIssuer(t, audience)
	v := newVerifier(t, iss)
	tests := map[string]string{
		"wrong audience": iss.Token(t, "u", authntest.Audience("https://elsewhere.example/mcp")),
		"wrong issuer":   iss.Token(t, "u", authntest.IssuedBy("https://evil.authkit.app")),
		"expired":        iss.Token(t, "u", authntest.ExpiresAt(time.Now().Add(-2*time.Minute))),
		"no expiry":      iss.Token(t, "u", authntest.NoExpiry()),
		"no subject":     iss.Token(t, "u", authntest.NoSubject()),
		"alg HS256":      iss.Token(t, "u", authntest.HS256()),
		"unknown kid":    iss.Token(t, "u", authntest.UnknownKID()),
		"garbage":        "not.a.jwt",
		"empty":          "",
	}
	for name, tok := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			info, err := v.Verify(t.Context(), tok, nil)
			if !errors.Is(err, auth.ErrInvalidToken) {
				t.Errorf("Verify = %v, %v; want an error wrapping auth.ErrInvalidToken", info, err)
			}
		})
	}
}

func TestVerifyAllowsClockSkew(t *testing.T) {
	t.Parallel()
	iss := authntest.NewIssuer(t, audience)
	v := newVerifier(t, iss)
	tok := iss.Token(t, "u", authntest.ExpiresAt(time.Now().Add(-30*time.Second)))
	if _, err := v.Verify(t.Context(), tok, nil); err != nil {
		t.Errorf("a token 30s past exp was rejected despite the 60s leeway: %v", err)
	}
}

func TestDevToken(t *testing.T) {
	t.Parallel()
	v, err := authn.New(t.Context(), authn.Config{DevToken: "s3cret-dev", DevSubject: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	info, err := v.Verify(t.Context(), "s3cret-dev", nil)
	if err != nil || info.UserID != "dev" || info.Expiration.IsZero() {
		t.Errorf("dev token = %+v, %v", info, err)
	}
	if _, err := v.Verify(t.Context(), "s3cret-dex", nil); !errors.Is(err, auth.ErrInvalidToken) {
		t.Errorf("a near-miss dev token = %v, want ErrInvalidToken", err)
	}
}

func TestNewNeedsAnIssuerOrADevToken(t *testing.T) {
	t.Parallel()
	if _, err := authn.New(t.Context(), authn.Config{}); err == nil {
		t.Error("New with nothing succeeded")
	}
}

func TestStartupSurvivesAnUnreachableJWKS(t *testing.T) {
	t.Parallel()
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	v, err := authn.New(t.Context(), authn.Config{Issuer: dead.URL, Audience: audience})
	if err != nil {
		t.Fatalf("New failed when the JWKS was unreachable: %v", err)
	}
	if _, err := v.Verify(t.Context(), "x.y.z", nil); !errors.Is(err, auth.ErrInvalidToken) {
		t.Errorf("Verify = %v, want ErrInvalidToken", err)
	}
}

// guarded is the production middleware around a handler that echoes the subject.
func guarded(v *authn.Verifier) http.Handler {
	return auth.RequireBearerToken(v.Verify, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: "https://app.hewn.me/.well-known/oauth-protected-resource/mcp",
		ClockSkew:           60 * time.Second,
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(auth.TokenInfoFromContext(r.Context()).UserID))
	}))
}

func status(t *testing.T, h http.Handler, token string) int {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", strings.NewReader("{}"))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

// TestExpiryInFakeTime: a token is good until exp plus the 60s skew, then 401.
func TestExpiryInFakeTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		iss := authntest.NewInMemoryIssuer(t, audience)
		v, err := authn.New(t.Context(), authn.Config{Issuer: iss.URL, Audience: audience, HTTPClient: iss.Client()})
		if err != nil {
			t.Fatal(err)
		}
		h := guarded(v)
		tok := iss.Token(t, "user_01", authntest.ExpiresAt(time.Now().Add(5*time.Minute)))
		if got := status(t, h, tok); got != http.StatusOK {
			t.Fatalf("fresh token: %d", got)
		}
		time.Sleep(5*time.Minute + 50*time.Second)
		if got := status(t, h, tok); got != http.StatusOK {
			t.Errorf("within the skew: %d, want 200", got)
		}
		time.Sleep(20 * time.Second)
		if got := status(t, h, tok); got != http.StatusUnauthorized {
			t.Errorf("past exp + skew: %d, want 401", got)
		}
	})
}

// TestJWKSRefreshInFakeTime: a rotated key is fetched on its unknown kid; a
// second rotation inside the rate limit waits for the 15-minute refresh.
func TestJWKSRefreshInFakeTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		iss := authntest.NewInMemoryIssuer(t, audience)
		v, err := authn.New(t.Context(), authn.Config{Issuer: iss.URL, Audience: audience, HTTPClient: iss.Client()})
		if err != nil {
			t.Fatal(err)
		}
		h := guarded(v)
		if got := status(t, h, iss.Token(t, "u")); got != http.StatusOK {
			t.Fatalf("first key: %d", got)
		}

		iss.Rotate(t)
		if got := status(t, h, iss.Token(t, "u")); got != http.StatusOK {
			t.Errorf("after a rotation, the unknown kid should trigger a refresh: %d", got)
		}

		iss.Rotate(t)
		tok := iss.Token(t, "u")
		if got := status(t, h, tok); got != http.StatusUnauthorized {
			t.Errorf("a second unknown kid inside the rate limit: %d, want 401", got)
		}
		time.Sleep(15*time.Minute + time.Second)
		synctest.Wait()
		if got := status(t, h, iss.Token(t, "u")); got != http.StatusOK {
			t.Errorf("after the periodic refresh: %d, want 200", got)
		}
	})
}
