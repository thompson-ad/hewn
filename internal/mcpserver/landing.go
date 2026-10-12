package mcpserver

import (
	"bytes"
	_ "embed"
	"html/template"
	"net/http"
)

// landingHTML is the static page at / (design §10.2, decision 0014): what
// Hewn is and how to connect. No scripts, no user data. Its only variable is
// the MCP URL, filled in once at startup.
//
//go:embed landing.html
var landingHTML string

var landingTemplate = template.Must(template.New("landing").Parse(landingHTML))

// landing renders the page once and serves the bytes.
func (s *server) landing() http.HandlerFunc {
	var buf bytes.Buffer
	if err := landingTemplate.Execute(&buf, struct{ MCPURL string }{s.cfg.PublicURL + "/mcp"}); err != nil {
		panic("mcpserver: landing page: " + err.Error())
	}
	page := buf.Bytes()
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(page)
	}
}
