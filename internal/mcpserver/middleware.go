package mcpserver

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thompson-ad/hewn/internal/training"
)

// requestLog collects what one HTTP request did. The HTTP middleware creates
// it; the MCP layer fills in the tool, the user and the error code, because
// the request context reaches the tool handler.
type requestLog struct {
	id string

	mu     sync.Mutex
	userID string
	tool   string
	code   string
}

func (rl *requestLog) set(f func(*requestLog)) {
	if rl == nil {
		return
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()
	f(rl)
}

type requestLogKey struct{}

func requestLogFrom(ctx context.Context) *requestLog {
	rl, _ := ctx.Value(requestLogKey{}).(*requestLog)
	return rl
}

// requestID is the id of the request ctx belongs to, or a fresh one.
func requestID(ctx context.Context) string {
	if rl := requestLogFrom(ctx); rl != nil {
		return rl.id
	}
	return newRequestID()
}

func newRequestID() string {
	return "req_" + strings.ToLower(rand.Text()[:16])
}

// logRequests writes one JSON line per HTTP request: method, path, status,
// duration, user id, tool, code and request id. It never logs headers,
// tokens or bodies.
func (s *server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rl := &requestLog{id: newRequestID()}
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), requestLogKey{}, rl)))

		rl.mu.Lock()
		attrs := []slog.Attr{
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", sw.status),
			slog.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000),
			slog.String("request_id", rl.id),
		}
		if rl.userID != "" {
			attrs = append(attrs, slog.String("user_id", rl.userID))
		}
		if rl.tool != "" {
			attrs = append(attrs, slog.String("tool", rl.tool))
		}
		if rl.code != "" {
			attrs = append(attrs, slog.String("code", rl.code))
		}
		rl.mu.Unlock()
		s.log.LogAttrs(r.Context(), slog.LevelInfo, "request", attrs...)
	})
}

// statusWriter records the status code. It passes Flush through, which the
// streamable transport needs for server-sent events.
type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.status = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	w.wroteHeader = true
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// recoverMiddleware turns a panic anywhere below it into an internal error
// carrying the request id, logged with its stack. The SDK does not recover
// panics; without this one bad call would end the process (A42).
func recoverMiddleware(log *slog.Logger) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (res mcp.Result, err error) {
			defer func() {
				r := recover()
				if r == nil {
					return
				}
				id := requestID(ctx)
				requestLogFrom(ctx).set(func(rl *requestLog) { rl.code = string(training.CodeInternal) })
				log.ErrorContext(ctx, "panic", "request_id", id, "method", method,
					"panic", fmt.Sprint(r), "stack", string(debug.Stack()))
				e := training.Internal(id)
				if method == "tools/call" {
					res, err = toolError(e), nil
					return
				}
				res, err = nil, e
			}()
			return next(ctx, method, req)
		}
	}
}

// logMiddleware records which tool a call is for, and logs each MCP method
// at debug.
func logMiddleware(log *slog.Logger) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if call, ok := req.(*mcp.CallToolRequest); ok && call.Params != nil {
				requestLogFrom(ctx).set(func(rl *requestLog) { rl.tool = call.Params.Name })
			}
			log.DebugContext(ctx, "mcp", "method", method, "request_id", requestID(ctx))
			return next(ctx, method, req)
		}
	}
}

// DefaultRateBurst and DefaultRatePerSecond are the per-account rate limit
// unless Config says otherwise (decision 0051): a burst well beyond what
// one conversation does, and a rate no agent working for a person reaches.
const (
	DefaultRateBurst     = 60
	DefaultRatePerSecond = 10
)

// rateLimiter is a token bucket per subject: a subject may make burst calls
// at once and regains perSecond each second, up to burst again. A refused
// call costs nothing.
type rateLimiter struct {
	burst, perSecond float64

	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	at     time.Time // when tokens was last brought up to date
}

func newRateLimiter(burst int, perSecond float64) *rateLimiter {
	return &rateLimiter{burst: float64(burst), perSecond: perSecond, buckets: map[string]*bucket{}}
}

// allow says whether subject may make a call at now, and takes a token if so.
func (l *rateLimiter) allow(subject string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[subject]
	if !ok {
		// A bucket that has refilled is the same as none: drop those first,
		// so the map holds only recent callers.
		maps.DeleteFunc(l.buckets, func(_ string, b *bucket) bool { return l.refilled(b, now) >= l.burst })
		b = &bucket{tokens: l.burst, at: now}
		l.buckets[subject] = b
	}
	b.tokens = l.refilled(b, now)
	if now.After(b.at) { // a clock that steps back gains nothing
		b.at = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// refilled is b's tokens at now.
func (l *rateLimiter) refilled(b *bucket, now time.Time) float64 {
	gained := 0.0
	if d := now.Sub(b.at); d > 0 {
		gained = d.Seconds() * l.perSecond
	}
	return min(l.burst, b.tokens+gained)
}

// rateLimit refuses a tools/call over its account's rate before any work is
// done, with a rate_limited tool error that, for a write, says nothing was
// changed (decision 0051). The account is the token's subject; a call
// without one goes on, to be refused as forbidden. Other methods are not
// limited.
func (s *server) rateLimit(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		call, ok := req.(*mcp.CallToolRequest)
		if !ok || call.Params == nil || call.Extra == nil || call.Extra.TokenInfo == nil {
			return next(ctx, method, req)
		}
		if s.limits.allow(call.Extra.TokenInfo.UserID, time.Now()) {
			return next(ctx, method, req)
		}
		e := training.RateLimited(s.cfg.RateBurst, s.cfg.RatePerSecond)
		if _, write := s.previews[call.Params.Name]; write {
			e = nothingChanged(e)
		}
		requestLogFrom(ctx).set(func(rl *requestLog) { rl.code = string(e.Code) })
		return toolError(e), nil
	}
}

// describeErrors gives every tool error that has no _meta of its own the one
// its error calls for (decision 0055). The SDK builds a typed handler's
// error result and keeps the error on it; Hewn's other results come from
// toolError already. An error that isn't a *training.Error is the SDK's own
// refusal of the arguments, which checkArguments leaves it no reason to make.
func describeErrors(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		res, err := next(ctx, method, req)
		r, ok := res.(*mcp.CallToolResult)
		if err != nil || !ok || r == nil || !r.IsError || r.Meta[errorMetaKey] != nil {
			return res, err
		}
		e, ok := errors.AsType[*training.Error](r.GetError())
		if !ok {
			e = training.Invalid("arguments", "the arguments were refused").WithHint("check them against the tool's input schema")
		}
		if r.Meta == nil {
			r.Meta = mcp.Meta{}
		}
		r.Meta[errorMetaKey] = errorMeta(e)[errorMetaKey]
		return r, nil
	}
}
