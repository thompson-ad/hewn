// Package mcpservertest is the protocol driver: the production edge from
// mcpserver.New on an httptest listener, verifying real JWTs from an
// authntest issuer with the real authn verifier, on a real migrated SQLite
// file from sqlitetest, called through the SDK's own client over Streamable
// HTTP. Nothing is stubbed.
package mcpservertest

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thompson-ad/hewn/internal/authn"
	"github.com/thompson-ad/hewn/internal/authn/authntest"
	"github.com/thompson-ad/hewn/internal/mcpserver"
	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/sqlite/sqlitetest"
	"github.com/thompson-ad/hewn/internal/training"
)

// Options vary the server under test.
type Options struct {
	Now       func() time.Time // the tools' clock; nil means time.Now. Tokens are always checked against the real clock.
	PanicTool bool             // register test_panic (A42)
	Version   string           // default "test"
	WriteWait time.Duration    // how long a write waits for the writer; 0 means the server's default

	// ConfirmWithHost lets a write ask a 2026-07-28 host that takes form
	// elicitation to confirm it.
	ConfirmWithHost bool

	// RateBurst and RatePerSecond set the per-account rate limit. With
	// RateBurst 0 the limit is too high to reach: only the scenarios about
	// it are limited.
	RateBurst     int
	RatePerSecond float64
}

// Server is a running edge.
type Server struct {
	URL    string // base URL; the MCP endpoint is URL + "/mcp"
	DB     *sqlite.DB
	Issuer *authntest.Issuer
	Logs   *Logs
}

// Start runs the production handler for the life of the test.
func Start(tb testing.TB, opts Options) *Server {
	tb.Helper()
	ts := httptest.NewUnstartedServer(nil)
	url := "http://" + ts.Listener.Addr().String()

	db := sqlitetest.Open(tb)
	iss := authntest.NewIssuer(tb, url+"/mcp")
	logs := &Logs{}
	log := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))

	verifier, err := authn.New(tb.Context(), authn.Config{Issuer: iss.URL, Audience: url + "/mcp", JWKSURL: iss.JWKSURL, Log: log})
	if err != nil {
		tb.Fatalf("mcpservertest: verifier: %v", err)
	}
	lib, err := training.LoadLibrary()
	if err != nil {
		tb.Fatalf("mcpservertest: library: %v", err)
	}
	if opts.RateBurst == 0 {
		opts.RateBurst = 1 << 30
	}
	version := opts.Version
	if version == "" {
		version = "test"
	}
	ts.Config.Handler = mcpserver.New(mcpserver.Config{
		Version:             version,
		PublicURL:           url,
		Issuer:              iss.URL,
		LocalhostProtection: true,
		PanicToolForTests:   opts.PanicTool,
		ConfirmWithHost:     opts.ConfirmWithHost,
		WriteWait:           opts.WriteWait,
		RateBurst:           opts.RateBurst,
		RatePerSecond:       opts.RatePerSecond,
	}, db, lib, verifier.Verify, opts.Now, log)
	ts.Start()
	tb.Cleanup(ts.Close)
	return &Server{URL: url, DB: db, Issuer: iss, Logs: logs}
}

// EnableUser enables subject exactly as `hewn user add` does.
func (s *Server) EnableUser(tb testing.TB, subject, name string) sqlite.User {
	tb.Helper()
	var u sqlite.User
	err := s.DB.Write(tb.Context(), func(tx *sqlite.Tx) (err error) {
		u, err = tx.AddUser(subject, name, sqlitetest.SeedTime)
		return err
	})
	if err != nil {
		tb.Fatalf("mcpservertest: enable %s: %v", subject, err)
	}
	return u
}

// HoldWriter takes the writer, which runs one write at a time, as a long
// write in flight would, until release is called. It changes no data.
func (s *Server) HoldWriter(tb testing.TB) (release func()) {
	tb.Helper()
	held, done, finished := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		finished <- s.DB.Write(context.Background(), func(*sqlite.Tx) error {
			close(held)
			<-done
			return nil
		})
	}()
	<-held
	var once sync.Once
	release = func() {
		once.Do(func() {
			close(done)
			if err := <-finished; err != nil {
				tb.Errorf("mcpservertest: the held write: %v", err)
			}
		})
	}
	tb.Cleanup(release)
	return release
}

// Connect opens an SDK client session that sends token as its bearer token.
// It speaks the SDK's latest protocol, 2026-07-28, and takes no elicitation.
func (s *Server) Connect(tb testing.TB, token string) *mcp.ClientSession {
	tb.Helper()
	return s.ConnectWith(tb, token, nil, "")
}

// ConnectWith is Connect with the client's options, such as an
// ElicitationHandler, and the protocol it speaks ("" for the latest).
func (s *Server) ConnectWith(tb testing.TB, token string, opts *mcp.ClientOptions, protocol string) *mcp.ClientSession {
	tb.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "hewn-test-client", Version: "test"}, opts)
	session, err := client.Connect(tb.Context(), &mcp.StreamableClientTransport{
		Endpoint:             s.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: Bearer(token)},
		DisableStandaloneSSE: true,
	}, &mcp.ClientSessionOptions{ProtocolVersion: protocol})
	if err != nil {
		tb.Fatalf("mcpservertest: connect: %v", err)
	}
	tb.Cleanup(func() { _ = session.Close() })
	return session
}

// Bearer is a transport that adds an Authorization header.
type Bearer string

// RoundTrip implements http.RoundTripper.
func (b Bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

// Logs is a concurrency-safe buffer for the server's JSON log.
type Logs struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *Logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

// String is everything logged so far.
func (l *Logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}
