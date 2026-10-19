package mcpserver_test

import (
	"bufio"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thompson-ad/hewn/internal/authn/authntest"
	"github.com/thompson-ad/hewn/internal/mcpserver"
	"github.com/thompson-ad/hewn/internal/mcpserver/mcpservertest"
	"github.com/thompson-ad/hewn/internal/sqlite/sqlitetest"
	"github.com/thompson-ad/hewn/internal/training"
)

var update = os.Getenv("HEWN_UPDATE_GOLDEN") == "1"

// TestToolSnapshots pins every tool's contract (A41): name, title,
// annotations with their explicit pointer values, description, and both
// schemas, against testdata/tools/<name>.json. Regenerate with make golden
// and review the diff: it is the contract agents depend on.
func TestToolSnapshots(t *testing.T) {
	t.Parallel()
	srv := mcpservertest.Start(t, mcpservertest.Options{})
	srv.EnableUser(t, "user_a", "A")
	session := srv.Connect(t, srv.Issuer.Token(t, "user_a"))
	res, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		got := snapshot(t, tool)
		path := filepath.Join("testdata", "tools", tool.Name+".json")
		if update {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v (run make golden)", tool.Name, err)
			continue
		}
		if diff := cmp.Diff(string(want), string(got)); diff != "" {
			t.Errorf("%s contract changed (-snapshot +served):\n%s", tool.Name, diff)
		}
	}
	if !slices.IsSorted(names) {
		t.Errorf("tools/list is not sorted by name: %v", names)
	}
	files, _ := filepath.Glob(filepath.Join("testdata", "tools", "*.json"))
	for _, f := range files {
		if name := strings.TrimSuffix(filepath.Base(f), ".json"); !slices.Contains(names, name) {
			t.Errorf("snapshot %s has no tool; tools are never removed (roadmap §3 rule 2)", f)
		}
	}
}

// TestInputSchemasUseOnlyKeywordsHewnExplains keeps every input schema to
// the keywords the argument check explains (decision 0037), so a refusal
// never falls back to the validator's own words. A schema that needs
// another keyword teaches explain first.
func TestInputSchemasUseOnlyKeywordsHewnExplains(t *testing.T) {
	t.Parallel()
	srv := mcpservertest.Start(t, mcpservertest.Options{})
	srv.EnableUser(t, "user_a", "A")
	session := srv.Connect(t, srv.Issuer.Token(t, "user_a"))
	res, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	explained := []string{"type", "description", "enum", "properties", "required", "additionalProperties", "items"}
	for _, tool := range res.Tools {
		b, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema any
		if err := json.Unmarshal(b, &schema); err != nil {
			t.Fatal(err)
		}
		var walk func(path string, s any)
		walk = func(path string, s any) {
			m, ok := s.(map[string]any) // true and false are schemas too, with no keywords
			if !ok {
				return
			}
			for k, v := range m {
				switch {
				case !slices.Contains(explained, k):
					t.Errorf("%s: %s uses %q, which the argument check does not explain", tool.Name, path, k)
				case k == "properties":
					for name, p := range v.(map[string]any) {
						walk(path+"/"+name, p)
					}
				case k == "items" || k == "additionalProperties":
					walk(path+"/"+k, v)
				}
			}
		}
		walk("#", schema)
	}
}

func snapshot(t *testing.T, tool *mcp.Tool) []byte {
	t.Helper()
	// Annotations are written out field by field so a pointer left nil
	// (which means true for destructiveHint and openWorldHint) shows as such.
	var ann map[string]any
	if a := tool.Annotations; a != nil {
		ann = map[string]any{
			"readOnlyHint":    a.ReadOnlyHint,
			"idempotentHint":  a.IdempotentHint,
			"destructiveHint": ptr(a.DestructiveHint),
			"openWorldHint":   ptr(a.OpenWorldHint),
		}
	}
	b, err := json.MarshalIndent(map[string]any{
		"name":         tool.Name,
		"title":        tool.Title,
		"annotations":  ann,
		"description":  tool.Description,
		"inputSchema":  tool.InputSchema,
		"outputSchema": tool.OutputSchema,
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

func ptr(b *bool) any {
	if b == nil {
		return "nil (means true)"
	}
	return *b
}

// clock is a settable time source.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func TestUnknownSubjectIsLoggedOncePerHour(t *testing.T) {
	t.Parallel()
	clk := &clock{t: time.Now()}
	srv := mcpservertest.Start(t, mcpservertest.Options{Now: clk.now})
	call := func(subject string) {
		t.Helper()
		session := srv.Connect(t, srv.Issuer.Token(t, subject, authntest.ExpiresAt(time.Now().Add(4*time.Hour))))
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_profile", Arguments: map[string]any{}})
		if err != nil || !res.IsError {
			t.Fatalf("call as %s = %v, %v; want a forbidden tool error", subject, res, err)
		}
	}
	count := func(subject string) int {
		return strings.Count(srv.Logs.String(), `"msg":"unknown subject `+subject+`"`)
	}

	call("user_x")
	call("user_x")
	clk.advance(59 * time.Minute)
	call("user_x")
	if n := count("user_x"); n != 1 {
		t.Errorf("within the hour: logged %d times, want 1", n)
	}
	call("user_y")
	if n := count("user_y"); n != 1 {
		t.Errorf("a second subject: logged %d times, want 1", n)
	}
	clk.advance(2 * time.Minute)
	call("user_x")
	if n := count("user_x"); n != 2 {
		t.Errorf("after the hour: logged %d times, want 2", n)
	}
}

func TestRequestLogLine(t *testing.T) {
	t.Parallel()
	srv := mcpservertest.Start(t, mcpservertest.Options{})
	u := srv.EnableUser(t, "user_a", "A")
	token := srv.Issuer.Token(t, "user_a")
	session := srv.Connect(t, token)
	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_profile", Arguments: map[string]any{}}); err != nil {
		t.Fatal(err)
	}

	// The request line is written after the response is sent, so the client
	// can see the result before the line exists: wait for it.
	var logs string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if logs = srv.Logs.String(); strings.Contains(logs, `"tool":"get_profile"`) {
			break
		}
	}
	if strings.Contains(logs, token) || strings.Contains(strings.ToLower(logs), "authorization") {
		t.Error("the log contains the token or an Authorization header")
	}
	var found bool
	sc := bufio.NewScanner(strings.NewReader(logs))
	for sc.Scan() {
		var line map[string]any
		if json.Unmarshal(sc.Bytes(), &line) != nil || line["msg"] != "request" || line["tool"] != "get_profile" {
			continue
		}
		found = true
		if line["method"] != "POST" || line["path"] != "/mcp" || line["status"] != float64(200) ||
			line["user_id"] != u.ID || !strings.HasPrefix(line["request_id"].(string), "req_") || line["duration_ms"] == nil {
			t.Errorf("request log line = %v", line)
		}
	}
	if !found {
		t.Errorf("no request line for get_profile in:\n%s", logs)
	}
}

func TestUp(t *testing.T) {
	t.Parallel()
	srv := mcpservertest.Start(t, mcpservertest.Options{Version: "abc123"})
	resp, err := http.Get(srv.URL + "/up") //nolint:noctx // a one-line probe
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body := make([]byte, 64)
	n, _ := resp.Body.Read(body)
	if resp.StatusCode != 200 || string(body[:n]) != "ok abc123\n" {
		t.Errorf("/up = %d %q, want 200 \"ok abc123\\n\"", resp.StatusCode, body[:n])
	}
}

func TestMCPRejectsGETInStatelessMode(t *testing.T) {
	t.Parallel()
	srv := mcpservertest.Start(t, mcpservertest.Options{})
	srv.EnableUser(t, "user_a", "A")
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/mcp", nil)
	req.Header.Set("Authorization", "Bearer "+srv.Issuer.Token(t, "user_a"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET /mcp = %d, want 405", resp.StatusCode)
	}
}

// /up is 503 unless the movement library is loaded (design §10.2).
func TestUpNeedsTheLibrary(t *testing.T) {
	t.Parallel()
	for name, lib := range map[string]*training.Library{"nil": nil, "empty": {}} {
		h := mcpserver.New(mcpserver.Config{Version: "v"}, sqlitetest.Open(t), lib, nil, nil, slog.New(slog.DiscardHandler))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/up", nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s library: /up = %d, want 503", name, rec.Code)
		}
	}
}
