package mcpserver

import (
	"fmt"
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
		MaxRequestBodyBytes:          2 << 20,
		PropagateRequestCancellation: true,
		DisableLocalhostProtection:   !s.cfg.LocalhostProtection,
	})
	mux.Handle("/mcp", auth.RequireBearerToken(verifier, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: metadataURL,
		ClockSkew:           60 * time.Second,
	})(mcpHandler))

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
