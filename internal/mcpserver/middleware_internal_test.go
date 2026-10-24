package mcpserver

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

// The rate limit is a token bucket per subject (decision 0051): burst calls
// at once, perSecond regained each second, a refused call costing nothing.
func TestRateLimiterIsATokenBucketPerSubject(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	type try struct {
		subject string
		after   time.Duration // since t0
	}
	tests := []struct {
		name  string
		burst int
		rate  float64
		tries []try
		want  []bool
	}{
		{"a burst, then refused", 3, 2,
			[]try{{"a", 0}, {"a", 0}, {"a", 0}, {"a", 0}, {"a", 100 * time.Millisecond}},
			[]bool{true, true, true, false, false}},
		{"regains its rate", 3, 2,
			[]try{{"a", 0}, {"a", 0}, {"a", 0}, {"a", 500 * time.Millisecond}, {"a", 500 * time.Millisecond}, {"a", time.Second}},
			[]bool{true, true, true, true, false, true}},
		{"never more than the burst", 2, 10,
			[]try{{"a", 0}, {"a", time.Hour}, {"a", time.Hour}, {"a", time.Hour}},
			[]bool{true, true, true, false}},
		{"each subject has its own", 1, 1,
			[]try{{"a", 0}, {"a", 0}, {"b", 0}, {"b", 0}},
			[]bool{true, false, true, false}},
		{"a clock that steps back gains nothing", 1, 1,
			[]try{{"a", time.Second}, {"a", 0}, {"a", 1500 * time.Millisecond}, {"a", 2 * time.Second}},
			[]bool{true, false, false, true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newRateLimiter(tt.burst, tt.rate)
			var got []bool
			for _, c := range tt.tries {
				got = append(got, l.allow(c.subject, t0.Add(c.after)))
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("allowed (-want +got):\n%s", diff)
			}
		})
	}
}

// A bucket that has refilled is the same as none, so it is dropped when a
// new subject arrives, and the map holds only recent callers.
func TestRateLimiterForgetsFullBuckets(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	l := newRateLimiter(10, 1)
	l.allow("a", t0)
	l.allow("b", t0.Add(500*time.Millisecond))
	l.allow("c", t0.Add(1100*time.Millisecond)) // a has refilled; b hasn't
	if _, ok := l.buckets["a"]; ok || len(l.buckets) != 2 {
		t.Errorf("buckets = %v, want b and c", l.buckets)
	}
}

// A body over the limit is answered 413 with a JSON-RPC error an agent can
// read, whether its length was declared or not; a body within it reaches the
// next handler whole (decision 0054).
func TestLimitBodyAnswersAnOversizedBodyAsJSONRPC(t *testing.T) {
	t.Parallel()
	echo := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		fmt.Fprintf(w, "got %d bytes", len(b))
	})
	h := limitBody(10, echo)
	tests := []struct {
		name     string
		body     io.Reader
		status   int
		response string
	}{
		{"within the limit", strings.NewReader("0123456789"), 200, "got 10 bytes"},
		{"over it", strings.NewReader("0123456789x"), 413, tooLargeBody},
		{"over it, length undeclared", io.MultiReader(strings.NewReader("01234"), strings.NewReader("56789x")), 413, tooLargeBody},
		{"no body", nil, 200, "got 0 bytes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", tt.body)
			if tt.name == "over it, length undeclared" {
				req.ContentLength = -1
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.status || rec.Body.String() != tt.response {
				t.Errorf("status %d, body %q; want %d, %q", rec.Code, rec.Body.String(), tt.status, tt.response)
			}
			if tt.status == 413 && rec.Header().Get("Content-Type") != "application/json" {
				t.Errorf("Content-Type = %q", rec.Header().Get("Content-Type"))
			}
		})
	}
	var m struct {
		JSONRPC string `json:"jsonrpc"`
		ID      any    `json:"id"`
		Error   struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(tooLargeBody), &m); err != nil || m.JSONRPC != "2.0" || m.ID != nil || m.Error.Code != -32600 ||
		!strings.HasPrefix(m.Error.Message, "the request is over 2 MB. ") {
		t.Errorf("tooLargeBody = %s (%v)", tooLargeBody, err)
	}
}

// An unknown tool is named, cut short, with every tool there is (decision 0054).
func TestUnknownToolNamesTheTools(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		tools []string
		want  string
	}{
		{"log_workout", []string{"record_workout", "get_profile"}, `unknown tool "log_workout"; Hewn's tools are get_profile and record_workout`},
		{"x", []string{"c", "a", "b"}, `unknown tool "x"; Hewn's tools are a, b and c`},
		{strings.Repeat("y", 41), []string{"a"}, `unknown tool "` + strings.Repeat("y", 40) + `…"; Hewn's tools are a`},
	}
	for _, tt := range tests {
		if got := unknownTool(tt.name, tt.tools); got.Code != -32602 || got.Message != tt.want {
			t.Errorf("unknownTool(%q) = %d %q, want -32602 %q", tt.name, got.Code, got.Message, tt.want)
		}
	}
}
