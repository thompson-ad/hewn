package mcpserver

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

// routes lists every route (design §10.2).
func (s *server) routes(verifier auth.TokenVerifier) http.Handler {
	mux := http.NewServeMux()

	resource := s.cfg.PublicURL + "/mcp"
	metadataURL := s.cfg.PublicURL + "/.well-known/oauth-protected-resource/mcp"

	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s.mcp }, &mcp.StreamableHTTPOptions{
		Stateless:                    true,
		MaxRequestBodyBytes:          maxBody, // limitBody answers first; this stays as a backstop
		PropagateRequestCancellation: true,
		DisableLocalhostProtection:   !s.cfg.LocalhostProtection,
	})
	mux.Handle("/mcp", auth.RequireBearerToken(verifier, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: metadataURL,
		ClockSkew:           60 * time.Second,
	})(limitBody(maxBody, mcpHandler)))

	var servers []string
	if s.cfg.Issuer != "" {
		servers = []string{s.cfg.Issuer}
	}
	metadata := auth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
		Resource:               resource,
		AuthorizationServers:   servers,
		BearerMethodsSupported: []string{"header"},
		ResourceName:           "Hewn",
	})
	// No method in the pattern: the SDK handler answers CORS preflight itself.
	mux.Handle("/.well-known/oauth-protected-resource/mcp", metadata)
	mux.Handle("/.well-known/oauth-protected-resource", metadata)

	mux.HandleFunc("GET /up", s.up)
	mux.HandleFunc("GET /{$}", s.landing())

	return s.logRequests(mux)
}

// maxBody is the most a request to /mcp may carry: twice the largest
// program document (programdoc.MaxBytes), with room for its JSON escaping.
const maxBody = 2 << 20

// tooLargeBody is the answer to a body over maxBody: a JSON-RPC error, with
// no id because the body was never read whole, saying how large a program
// document may be and the ways under it (decision 0054).
const tooLargeBody = `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"the request is over 2 MB. ` +
	`A program document may be 1,000,000 bytes: leave out link-only columns, or import a block of weeks with resume_at"}}`

// limitBody reads a request's body up to limit before next sees it, and
// answers one over the limit with 413 and tooLargeBody, where the SDK would
// answer plain text. The SDK reads the whole body anyway, so nothing is
// streamed that could have been.
func limitBody(limit int64, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body == nil || r.Body == http.NoBody {
			next.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
		if _, over := errors.AsType[*http.MaxBytesError](err); over {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			_, _ = io.WriteString(w, tooLargeBody) // a client that has gone needs telling nothing
			return
		}
		if err != nil {
			http.Error(w, "the request body could not be read", http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(w, r)
	})
}

// up is the health check: the reader answers SELECT 1 and the library is
// loaded. The body names the running revision so a deploy can wait for
// exactly its own build.
func (s *server) up(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := s.db.Ping(r.Context()); err != nil {
		s.log.ErrorContext(r.Context(), "health check failed", "error", err.Error())
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	if s.lib == nil || s.lib.Len() == 0 {
		s.log.ErrorContext(r.Context(), "health check failed", "error", "the movement library is not loaded")
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	fmt.Fprintf(w, "ok %s\n", s.cfg.Version)
}
