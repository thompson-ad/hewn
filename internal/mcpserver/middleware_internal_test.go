package mcpserver

import (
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
