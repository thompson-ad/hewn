// Package hewntest is the language acceptance scenarios are written in
// (design §11.1): Start gives a running Hewn, User an enabled user with a
// connected client. Scenarios say what happens; this package knows how.
//
// Everything goes through the real edge: real JWTs, real SQLite, the SDK
// client over HTTP. Fixtures reach state through the tools, never SQL, and
// check the state they made before returning. A fixture or builder is added
// when a second scenario would otherwise repeat setup, not before.
package hewntest

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thompson-ad/hewn/internal/authn/authntest"
	"github.com/thompson-ad/hewn/internal/mcpserver/mcpservertest"
)

// Server is a running Hewn.
type Server struct {
	d *mcpservertest.Server
}

// Option varies the server.
type Option func(*mcpservertest.Options)

// WithPanicTool registers test_panic, a tool whose handler panics.
func WithPanicTool() Option { return func(o *mcpservertest.Options) { o.PanicTool = true } }

// WithClock makes the tools read time from now (today's date, stored
// timestamps). Tokens are still checked against the real clock, so a fixed
// clock far from today does not expire them.
func WithClock(now func() time.Time) Option { return func(o *mcpservertest.Options) { o.Now = now } }

// WithWriteWait makes a write wait at most d for the writer, which takes one
// write at a time, before it is busy.
func WithWriteWait(d time.Duration) Option { return func(o *mcpservertest.Options) { o.WriteWait = d } }

// WithConfirmWithHost lets a write ask a host that can confirm it, a
// 2026-07-28 client that takes form elicitation, before it commits.
func WithConfirmWithHost() Option { return func(o *mcpservertest.Options) { o.ConfirmWithHost = true } }

// WithRateLimit limits each account to burst tool calls at once, regaining
// perSecond each second. Without it, a scenario's server never limits.
func WithRateLimit(burst int, perSecond float64) Option {
	return func(o *mcpservertest.Options) { o.RateBurst, o.RatePerSecond = burst, perSecond }
}

// Start runs a server for the life of the test.
func Start(tb testing.TB, opts ...Option) *Server {
	tb.Helper()
	var o mcpservertest.Options
	for _, opt := range opts {
		opt(&o)
	}
	return &Server{d: mcpservertest.Start(tb, o)}
}

// URL is the server's base URL; the MCP endpoint is URL() + "/mcp".
func (s *Server) URL() string { return s.d.URL }

// HoldWriter takes the server's writer, as a long write in flight would,
// until release is called (at the latest, when the test ends). It changes no
// data: every other write waits for it, or is busy.
func (s *Server) HoldWriter(tb testing.TB) (release func()) {
	tb.Helper()
	return s.d.HoldWriter(tb)
}

// Logs is everything the server has logged, one JSON object per line.
func (s *Server) Logs() string { return s.d.Logs.String() }

// User enables a user called name (subject "user_<name>") and connects a
// client for them.
func (s *Server) User(tb testing.TB, name string) *User {
	tb.Helper()
	subject := "user_" + strings.ToLower(name)
	s.d.EnableUser(tb, subject, name)
	return &User{Name: name, Subject: subject, session: s.d.Connect(tb, s.d.Issuer.Token(tb, subject))}
}

// Stranger connects a client with a valid token for a subject that has not
// been enabled.
func (s *Server) Stranger(tb testing.TB, subject string) *User {
	tb.Helper()
	return &User{Name: subject, Subject: subject, session: s.d.Connect(tb, s.d.Issuer.Token(tb, subject))}
}

// TokenOption changes one aspect of a token from Token.
type TokenOption = authntest.TokenOption

// Token mints a real token from the server's issuer for subject.
func (s *Server) Token(tb testing.TB, subject string, opts ...TokenOption) string {
	tb.Helper()
	return s.d.Issuer.Token(tb, subject, opts...)
}

// Token variations for the auth scenarios.
var (
	WrongAudience = func() TokenOption { return authntest.Audience("https://elsewhere.example/mcp") }
	WrongIssuer   = func() TokenOption { return authntest.IssuedBy("https://not-our-issuer.authkit.app") }
	Expired       = func() TokenOption { return authntest.ExpiresAt(time.Now().Add(-5 * time.Minute)) }
	NoExpiry      = authntest.NoExpiry
	HS256         = authntest.HS256
	UnknownKID    = authntest.UnknownKID
)

// Response is a plain HTTP response.
type Response struct {
	Status int
	Header http.Header
	Body   string
}

// Get fetches path with no credentials.
func (s *Server) Get(tb testing.TB, path string) Response {
	tb.Helper()
	req, err := http.NewRequestWithContext(tb.Context(), http.MethodGet, s.d.URL+path, nil)
	if err != nil {
		tb.Fatal(err)
	}
	return do(tb, req)
}

// PostMCP sends a tools/list JSON-RPC request to /mcp the way any client
// would, with token as the bearer token ("" sends no Authorization header).
func (s *Server) PostMCP(tb testing.TB, token string) Response {
	tb.Helper()
	return s.Post(tb, token, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`, nil)
}

// Post sends body to /mcp as a plain JSON-RPC POST, with token as the bearer
// token ("" sends none) and header's extra headers, such as a 2026-07-28
// client's Mcp-Method.
func (s *Server) Post(tb testing.TB, token, body string, header map[string]string) Response {
	tb.Helper()
	req, err := http.NewRequestWithContext(tb.Context(), http.MethodPost, s.d.URL+"/mcp", strings.NewReader(body))
	if err != nil {
		tb.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	return do(tb, req)
}

// Message is the JSON-RPC message in the body, whether it came as JSON or
// as a server-sent event's data.
func (r Response) Message(tb testing.TB) json.RawMessage {
	tb.Helper()
	body := r.Body
	for line := range strings.Lines(r.Body) {
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			body = data
			break
		}
	}
	if !json.Valid([]byte(body)) {
		tb.Fatalf("hewntest: no JSON-RPC message in the %d response: %.300s", r.Status, r.Body)
	}
	return json.RawMessage(body)
}

func do(tb testing.TB, req *http.Request) Response {
	tb.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		tb.Fatalf("hewntest: %s %s: %v", req.Method, req.URL.Path, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		tb.Fatal(err)
	}
	return Response{Status: resp.StatusCode, Header: resp.Header, Body: string(b)}
}

// User is a connected client acting for one user.
type User struct {
	Name    string
	Subject string
	session *mcp.ClientSession
}

// Instructions are the server instructions the client received.
func (u *User) Instructions() string {
	return u.session.InitializeResult().Instructions
}

// Tools lists the tools as the client sees them, each as raw JSON, in the
// order the server sends them.
func (u *User) Tools(tb testing.TB) []json.RawMessage {
	tb.Helper()
	res, err := u.session.ListTools(tb.Context(), nil)
	if err != nil {
		tb.Fatalf("hewntest: tools/list: %v", err)
	}
	out := make([]json.RawMessage, len(res.Tools))
	for i, t := range res.Tools {
		b, err := json.Marshal(t)
		if err != nil {
			tb.Fatal(err)
		}
		out[i] = b
	}
	return out
}

// Capabilities are the server capabilities the client received at
// connection, as raw JSON.
func (u *User) Capabilities(tb testing.TB) json.RawMessage {
	tb.Helper()
	b, err := json.Marshal(u.session.InitializeResult().Capabilities)
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

// Resources lists the resources as the client sees them, each as raw JSON,
// in the order the server sends them.
func (u *User) Resources(tb testing.TB) []json.RawMessage {
	tb.Helper()
	res, err := u.session.ListResources(tb.Context(), nil)
	if err != nil {
		tb.Fatalf("hewntest: resources/list: %v", err)
	}
	out := make([]json.RawMessage, len(res.Resources))
	for i, r := range res.Resources {
		b, err := json.Marshal(r)
		if err != nil {
			tb.Fatal(err)
		}
		out[i] = b
	}
	return out
}

// ReadResource reads the resource at uri and returns the whole result as raw
// JSON: its contents and its cache hint. A protocol error fails the test.
func (u *User) ReadResource(tb testing.TB, uri string) json.RawMessage {
	tb.Helper()
	res, err := u.session.ReadResource(tb.Context(), &mcp.ReadResourceParams{URI: uri})
	if err != nil {
		tb.Fatalf("hewntest: resources/read %s: %v", uri, err)
	}
	b, err := json.Marshal(res)
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

// Result is a tool call's outcome.
type Result struct {
	IsError    bool
	Text       string          // content[0].text
	Structured json.RawMessage // structuredContent; empty on an error
	Meta       json.RawMessage // _meta, as sent; empty when there is none
}

// Call calls tool with args (nil means {}). A protocol error fails the test;
// a tool error is returned in the Result.
func (u *User) Call(tb testing.TB, tool string, args any) Result {
	tb.Helper()
	if args == nil {
		args = map[string]any{}
	}
	res, err := u.session.CallTool(tb.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		tb.Fatalf("hewntest: call %s: protocol error: %v", tool, err)
	}
	r := Result{IsError: res.IsError}
	if len(res.Content) > 0 {
		if tc, ok := res.Content[0].(*mcp.TextContent); ok {
			r.Text = tc.Text
		}
	}
	if res.StructuredContent != nil {
		b, err := json.Marshal(res.StructuredContent)
		if err != nil {
			tb.Fatal(err)
		}
		r.Structured = b
	}
	if len(res.Meta) > 0 {
		b, err := json.Marshal(res.Meta)
		if err != nil {
			tb.Fatal(err)
		}
		r.Meta = b
	}
	return r
}

// CallAndCancel calls tool with args and gives up after d, as a client that
// stops waiting would: the call's HTTP request is aborted. It returns what
// the client saw, which is an error unless the call answered within d.
func (u *User) CallAndCancel(tb testing.TB, tool string, args any, d time.Duration) error {
	tb.Helper()
	ctx, cancel := context.WithTimeout(tb.Context(), d)
	defer cancel()
	_, err := u.session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	return err
}

// Decode calls tool and decodes its structured output into out, failing the
// test on a tool error.
func (u *User) Decode(tb testing.TB, tool string, args, out any) Result {
	tb.Helper()
	r := u.Call(tb, tool, args)
	if r.IsError {
		tb.Fatalf("hewntest: %s returned a tool error: %s", tool, r.Text)
	}
	if err := json.Unmarshal(r.Structured, out); err != nil {
		tb.Fatalf("hewntest: decode %s output: %v\n%s", tool, err, r.Structured)
	}
	return r
}
