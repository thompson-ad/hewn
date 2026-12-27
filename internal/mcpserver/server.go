// Package mcpserver is Hewn's edge: the HTTP routes, the MCP server and
// every tool handler. A handler is thin: db.Read → load → a pure rule
// from training → shape the output. A write is a plan (load → rule) and a
// save, which addWriteTool runs in the write's one transaction.
//
// It receives its token verifier as an auth.TokenVerifier and never imports
// authn (enforced by internal/arch); cmd wires the two together.
package mcpserver

import (
	"context"
	"crypto/rand"
	"log/slog"
	"maps"
	"net/http"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/training"
)

// Config is what the edge needs to know about where it is deployed.
type Config struct {
	Version   string // the VCS revision, or "dev": served at /up and as the MCP implementation version
	PublicURL string // e.g. https://app.hewn.me; the MCP resource is PublicURL + "/mcp"
	Issuer    string // the one authorization server named in the resource metadata; may be empty in development

	// LocalhostProtection keeps the SDK's DNS-rebinding guard, which refuses
	// requests that reach a loopback listener with a non-loopback Host. It is
	// off in production, where Caddy forwards Host: app.hewn.me to 127.0.0.1.
	LocalhostProtection bool

	// WriteWait is how long a write waits for the writer, which takes one
	// write at a time, before it fails as busy (decision 0050); 0 means
	// DefaultWriteWait. Tests set it short.
	WriteWait time.Duration

	// RateBurst is how many tool calls one account may make at once, and
	// RatePerSecond how many it regains each second: a token bucket per
	// subject (decision 0051). 0 means DefaultRateBurst and
	// DefaultRatePerSecond.
	RateBurst     int
	RatePerSecond float64

	// ConfirmWithHost lets a write ask the host to confirm it: a 2026-07-28
	// client that takes form elicitation gets input_required for a write's
	// tools/call, and the write commits only on the user's yes in the host
	// (decision 0057). Off by default, and off in production until the owner
	// turns it on (HEWN_CONFIRM_WITH_HOST=1).
	ConfirmWithHost bool

	// PanicToolForTests registers test_panic, a tool whose handler panics
	// (A42). Never set outside tests.
	PanicToolForTests bool
}

// DefaultWriteWait is how long a write waits for the writer unless
// Config.WriteWait says otherwise: long enough for a burst of writes ahead
// of it, short enough that a host waiting 10 s for a result hears back first.
const DefaultWriteWait = 5 * time.Second

// fixedForAnHour is the cache hint on what is fixed for the life of the
// binary, such as the manual: anyone may cache it for an hour.
var fixedForAnHour = mcp.Cacheable{TTLMs: int(time.Hour / time.Millisecond), CacheScope: "public"}

// cacheable gives the answers that are fixed for the life of the binary, and
// the same for everyone, an hour's cache hint (decision 0054): the tool and
// resource lists and server/discover. resources/read keeps the hint its
// handler set (decision 0053).
func cacheable(_ context.Context, req mcp.Request, c *mcp.Cacheable) {
	switch req.(type) {
	case *mcp.ListToolsRequest, *mcp.ListResourcesRequest, *mcp.ServerRequest[*mcp.DiscoverParams]:
		*c = fixedForAnHour
	}
}

// server holds the edge's dependencies. Every one is passed in New.
type server struct {
	cfg     Config
	db      *sqlite.DB
	lib     *training.Library
	now     func() time.Time
	log     *slog.Logger
	mcp     *mcp.Server
	unknown *subjectLog
	limits  *rateLimiter

	// confirmKey signs the state of a host's confirmation (decision 0057).
	// It is made at start, so a restart asks again.
	confirmKey []byte

	previews map[string]previewer   // write tool name → its preview (addWriteTool)
	inputs   map[string]inputSchema // tool name → its input schema, to check arguments (addTool)
}

// New builds the whole HTTP handler: every route in routes.go, behind the
// request log. lib is the movement library (training.LoadLibrary); now may
// be nil (time.Now).
func New(cfg Config, db *sqlite.DB, lib *training.Library, verifier auth.TokenVerifier, now func() time.Time, log *slog.Logger) http.Handler {
	if now == nil {
		now = time.Now
	}
	if cfg.WriteWait == 0 {
		cfg.WriteWait = DefaultWriteWait
	}
	if cfg.RateBurst == 0 {
		cfg.RateBurst = DefaultRateBurst
	}
	if cfg.RatePerSecond == 0 {
		cfg.RatePerSecond = DefaultRatePerSecond
	}
	s := &server{
		cfg:     cfg,
		db:      db,
		lib:     lib,
		now:     now,
		log:     log,
		unknown: &subjectLog{last: map[string]time.Time{}},
		limits:  newRateLimiter(cfg.RateBurst, cfg.RatePerSecond),

		confirmKey: make([]byte, 32),

		previews: map[string]previewer{},
		inputs:   map[string]inputSchema{},
	}
	_, _ = rand.Read(s.confirmKey) // crypto/rand.Read never fails
	s.mcp = mcp.NewServer(&mcp.Implementation{Name: "hewn", Title: "Hewn", Version: cfg.Version}, &mcp.ServerOptions{
		Instructions: manualText,
		Logger:       slog.New(minLevel{log.Handler(), slog.LevelWarn}), // the SDK logs every stateless connect at info
		Capabilities: &mcp.ServerCapabilities{},                         // tools and resources are inferred; no logging capability
		SetCacheable: cacheable,
	})
	s.mcp.AddReceivingMiddleware(recoverMiddleware(log), describeErrors, logMiddleware(log), s.rateLimit, s.checkArguments) // first is outermost
	s.addTools()
	s.addResources()
	return s.routes(verifier)
}

// addTools registers every tool. A feature adds its tools here;
// preview_write comes last, because it lists the write tools.
func (s *server) addTools() {
	s.addProfileTools()
	s.addProgramTools()
	s.addWorkoutTools()
	s.addNextTools()
	s.addHistoryTools()
	s.addMovementTools()
	s.addPreviewTool()
	if s.cfg.PanicToolForTests {
		s.addPanicTool()
	}
}

// write runs fn as one write transaction (design §6). It waits at most
// cfg.WriteWait for the writer, then fails as busy with nothing changed; the
// transaction itself runs under ctx.
func (s *server) write(ctx context.Context, fn func(*sqlite.Tx) error) error {
	return s.db.WriteWithin(ctx, s.cfg.WriteWait, fn)
}

// subjectLog remembers when each unknown subject was last logged, so the
// warning fires at most once per subject per hour (design §9). Entries an
// hour old are dropped whenever one is logged, so the map holds only the
// last hour's subjects.
type subjectLog struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func (l *subjectLog) due(subject string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if last, ok := l.last[subject]; ok && now.Sub(last) < time.Hour {
		return false
	}
	maps.DeleteFunc(l.last, func(_ string, last time.Time) bool { return now.Sub(last) >= time.Hour })
	l.last[subject] = now
	return true
}

// minLevel drops records below min.
type minLevel struct {
	slog.Handler
	min slog.Level
}

func (h minLevel) Enabled(ctx context.Context, l slog.Level) bool {
	return l >= h.min && h.Handler.Enabled(ctx, l)
}

func (h minLevel) WithAttrs(as []slog.Attr) slog.Handler {
	return minLevel{h.Handler.WithAttrs(as), h.min}
}

func (h minLevel) WithGroup(name string) slog.Handler {
	return minLevel{h.Handler.WithGroup(name), h.min}
}
