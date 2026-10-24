package training

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestCheckIdempotencyKey(t *testing.T) {
	t.Parallel()
	hint := " Next: pass the idempotency_key preview_write returned, or leave it out"
	tests := []struct {
		name, key, want string
	}{
		{"a preview's key", NewIdempotencyKey(), ""},
		{"an agent's own", "retry-1_A", ""},
		{"one character", "k", ""},
		{"100 characters", strings.Repeat("k", 100), ""},
		{"101 characters", strings.Repeat("k", 101),
			"invalid_input: idempotency_key: keys are 1–100 letters, digits, _ or -, not 101 characters" + hint},
		{"a space", "two words", `invalid_input: idempotency_key: keys are 1–100 letters, digits, _ or -, not "two words"` + hint},
		{"a dot", "ik.1", `invalid_input: idempotency_key: keys are 1–100 letters, digits, _ or -, not "ik.1"` + hint},
		{"a letter outside ASCII", "clé", `invalid_input: idempotency_key: keys are 1–100 letters, digits, _ or -, not "clé"` + hint},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ""
			if err := CheckIdempotencyKey(tt.key); err != nil {
				got = err.Error()
			}
			if got != tt.want {
				t.Errorf("CheckIdempotencyKey(%.20q)\n got %q\nwant %q", tt.key, got, tt.want)
			}
		})
	}
}

func TestNewIdempotencyKey(t *testing.T) {
	t.Parallel()
	a, b := NewIdempotencyKey(), NewIdempotencyKey()
	if !regexp.MustCompile(`^ik_[0-9a-z]{26}$`).MatchString(a) || a == b {
		t.Errorf("NewIdempotencyKey() = %q, then %q: want two different ik_ keys of 26 characters", a, b)
	}
}

func TestArgumentsSHA256(t *testing.T) {
	t.Parallel()
	base := ArgumentsSHA256(map[string]any{"gym": "Home", "performances": []any{map[string]any{"slot": 1.0, "status": "done"}}})
	tests := []struct {
		name string
		args map[string]any
		same bool
	}{
		{"the same arguments", map[string]any{"gym": "Home", "performances": []any{map[string]any{"slot": 1.0, "status": "done"}}}, true},
		{"with the key, which is left out", map[string]any{"gym": "Home", "idempotency_key": "k",
			"performances": []any{map[string]any{"status": "done", "slot": 1.0}}}, true},
		{"another value", map[string]any{"gym": "City Gym", "performances": []any{map[string]any{"slot": 1.0, "status": "done"}}}, false},
		{"another field", map[string]any{"gym": "Home", "notes": "", "performances": []any{map[string]any{"slot": 1.0, "status": "done"}}}, false},
		{"a key nested deeper is an argument", map[string]any{"gym": "Home",
			"performances": []any{map[string]any{"slot": 1.0, "status": "done", "idempotency_key": "k"}}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ArgumentsSHA256(tt.args)
			if (got == base) != tt.same || len(got) != 64 {
				t.Errorf("ArgumentsSHA256 = %s, base %s: want same %v and 64 hex digits", got, base, tt.same)
			}
		})
	}
	if ArgumentsSHA256(nil) != ArgumentsSHA256(map[string]any{}) {
		t.Error("no arguments hash differently from {}")
	}
}

func TestKeyedWriteAgainst(t *testing.T) {
	t.Parallel()
	w := KeyedWrite{Key: "k", Tool: "record_workout", ArgsSHA256: "aaa"}
	hint := " Next: preview again for a new key"
	// Only a write that landed stores its key, so a key's other arguments are most likely that write sent again, changed.
	landed := " Next: the write sent with this key at 2026-10-12T18:00:00Z was stored: if this is that write sent again, " +
		"send it exactly as first sent (every argument, program_id included) or read it back with list_recent_workouts or get_program; " +
		"for a different write, preview again for a new key"
	tests := []struct {
		name       string
		used       *UsedKey
		wantReplay bool
		wantErr    string
	}{
		{"a key not used", nil, false, ""},
		{"used for the same call", &UsedKey{Tool: "record_workout", ArgsSHA256: "aaa", CreatedAt: "2026-10-12T18:00:00Z"}, true, ""},
		{"used for other arguments", &UsedKey{Tool: "record_workout", ArgsSHA256: "bbb", CreatedAt: "2026-10-12T18:00:00Z"}, false,
			"conflict: idempotency_key: already used at 2026-10-12T18:00:00Z for different arguments" + landed},
		{"used with another tool", &UsedKey{Tool: "import_program", ArgsSHA256: "aaa", CreatedAt: "2026-10-12T18:00:00Z"}, false,
			"conflict: idempotency_key: already used at 2026-10-12T18:00:00Z for import_program" + hint},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			replay, err := w.Against(tt.used)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if replay != tt.wantReplay || got != tt.wantErr {
				t.Errorf("Against = %v, %q; want %v, %q", replay, got, tt.wantReplay, tt.wantErr)
			}
		})
	}
}

func TestReplayWarning(t *testing.T) {
	t.Parallel()
	got := ReplayWarning(UsedKey{CreatedAt: "2026-10-12T18:00:00Z"}, "ik_x")
	want := "this replays the result of the call made at 2026-10-12T18:00:00Z with idempotency_key ik_x; nothing new was changed"
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ReplayWarning (-want +got):\n%s", diff)
	}
}

func TestUsedKeyLiveAt(t *testing.T) {
	t.Parallel()
	used := UsedKey{CreatedAt: "2026-10-12T18:00:00Z"}
	at := time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"when it was stored", at, true},
		{"seven days on", at.Add(KeyLifetime), true},
		{"a second past seven days, when the next write purges it", at.Add(KeyLifetime + time.Second), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := used.LiveAt(tt.now); got != tt.want {
				t.Errorf("LiveAt(%v) = %v, want %v", tt.now, got, tt.want)
			}
		})
	}
}

func TestKeysExpireBefore(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 19, 18, 0, 0, 0, time.FixedZone("NZDT", 13*3600))
	if got, want := KeysExpireBefore(now), "2026-10-12T05:00:00Z"; got != want {
		t.Errorf("KeysExpireBefore(%v) = %s, want %s: seven days earlier, in UTC", now, got, want)
	}
}
