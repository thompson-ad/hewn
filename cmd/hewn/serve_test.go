package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// syncBuffer is a concurrency-safe stderr.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestServeRefusesADevTokenInProduction(t *testing.T) {
	t.Parallel()
	getenv := env("HEWN_DB_PATH", filepath.Join(t.TempDir(), "hewn.db"),
		"OAUTH_ISSUER", "https://hewn.authkit.app", "HEWN_DEV_TOKEN", "letmein")
	_, err := hewn(t, getenv, "serve")
	if err == nil || !strings.Contains(err.Error(), "HEWN_DEV_TOKEN is set while HEWN_ENV=production") {
		t.Errorf("serve = %v, want a refusal", err)
	}
}

func TestServeRefusesWithoutAnIssuerInProduction(t *testing.T) {
	t.Parallel()
	_, err := hewn(t, env("HEWN_DB_PATH", filepath.Join(t.TempDir(), "hewn.db")), "serve")
	if err == nil || !strings.Contains(err.Error(), "OAUTH_ISSUER is required") {
		t.Errorf("serve = %v, want a refusal", err)
	}
}

// TestServeLifecycle starts the real serve in-process: it migrates, listens,
// answers /up and an MCP call with the dev token, and stops cleanly when its
// context ends (as on SIGTERM).
func TestServeLifecycle(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(t.TempDir(), "hewn.db")
	getenv := env(
		"HEWN_ENV", "development",
		"HEWN_ADDR", "127.0.0.1:0",
		"HEWN_DB_PATH", dbPath,
		"HEWN_PUBLIC_URL", "http://127.0.0.1:8080",
		"HEWN_DEV_TOKEN", "dev-token-for-tests",
		"HEWN_LOG_LEVEL", "debug",
	)
	ctx, cancel := context.WithCancel(t.Context())
	var stderr syncBuffer
	done := make(chan error, 1)
	go func() { done <- run(ctx, []string{"serve"}, getenv, io.Discard, &stderr) }()

	addr := waitForListening(t, &stderr, done)

	// The schema was migrated before listening, so the CLI can enable the dev user.
	if _, err := hewn(t, getenv, "user", "add", "--subject", "dev", "--name", "Dev"); err != nil {
		t.Fatalf("user add: %v", err)
	}

	resp, err := http.Get("http://" + addr + "/up") //nolint:noctx // a one-line probe
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || string(body) != "ok dev\n" {
		t.Errorf("/up = %d %q", resp.StatusCode, body)
	}

	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+addr+"/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_profile","arguments":{}}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer dev-token-for-tests")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), `\"units\":\"kg\"`) {
		t.Errorf("tools/call get_profile = %d %s", resp.StatusCode, body)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serve returned %v after its context ended, want nil", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("serve did not stop within 15s")
	}
	if !strings.Contains(stderr.String(), `"msg":"stopped"`) {
		t.Errorf("no clean stop in the log:\n%s", stderr.String())
	}
	if strings.Contains(stderr.String(), "dev-token-for-tests") {
		t.Error("the log contains the dev token")
	}
}

func waitForListening(t *testing.T, stderr *syncBuffer, done <-chan error) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			t.Fatalf("serve exited early: %v\n%s", err, stderr.String())
		default:
		}
		for line := range strings.Lines(stderr.String()) {
			var l struct {
				Msg  string `json:"msg"`
				Addr string `json:"addr"`
			}
			if json.Unmarshal([]byte(line), &l) == nil && l.Msg == "listening" {
				return l.Addr
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("serve never logged listening:\n%s", stderr.String())
	return ""
}
