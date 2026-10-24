package training

import (
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestConfirmState(t *testing.T) {
	t.Parallel()
	key := []byte("a per-process key of 32 bytes...")
	asked := time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)
	c := Confirming{UserID: "usr_a", Tool: "record_workout", ArgsSHA256: strings.Repeat("a", 64), Key: "ik_first"}
	state := ConfirmState(key, c, asked)
	tests := []struct {
		name  string
		key   []byte
		state string
		c     Confirming
		at    time.Time
		want  bool
	}{
		{"the call it was signed for, at once", key, state, c, asked, true},
		{"ten minutes on", key, state, c, asked.Add(ConfirmLifetime), true},
		{"a second past ten minutes", key, state, c, asked.Add(ConfirmLifetime + time.Second), false},
		{"another user", key, state, Confirming{UserID: "usr_b", Tool: c.Tool, ArgsSHA256: c.ArgsSHA256, Key: c.Key}, asked, false},
		{"another tool", key, state, Confirming{UserID: c.UserID, Tool: "import_program", ArgsSHA256: c.ArgsSHA256, Key: c.Key}, asked, false},
		{"other arguments", key, state, Confirming{UserID: c.UserID, Tool: c.Tool, ArgsSHA256: strings.Repeat("b", 64), Key: c.Key}, asked, false},
		{"another idempotency key", key, state, Confirming{UserID: c.UserID, Tool: c.Tool, ArgsSHA256: c.ArgsSHA256, Key: "ik_second"}, asked, false},
		{"no idempotency key", key, state, Confirming{UserID: c.UserID, Tool: c.Tool, ArgsSHA256: c.ArgsSHA256}, asked, false},
		{"another process's key", []byte("another key, after a restart...."), state, c, asked, false},
		{"a later expiry written in", key, laterExpiry(state), c, asked, false},
		{"not a state", key, "forged", c, asked, false},
		{"empty", key, "", c, asked, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ConfirmedBy(tt.key, tt.state, tt.c, tt.at); got != tt.want {
				t.Errorf("ConfirmedBy(%q) = %v, want %v", tt.state, got, tt.want)
			}
		})
	}
	if !strings.HasPrefix(state, "v1.") || ConfirmState(key, c, asked) != state {
		t.Errorf("ConfirmState = %q: want a v1 state, the same for the same call and time", state)
	}
}

// laterExpiry rewrites a state's expiry an hour later, keeping its signature.
func laterExpiry(state string) string {
	parts := strings.Split(state, ".")
	if len(parts) != 3 {
		return state
	}
	return parts[0] + "." + parts[1] + "9." + parts[2]
}

func TestConfirmMessage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name              string
		effects, warnings []string
		want              string
	}{
		{"effects", []string{"Records a one-off workout on 2026-10-12 at Home", "Adds Pull Up"}, nil,
			"Confirm this write to Hewn (record_workout):\n- Records a one-off workout on 2026-10-12 at Home\n- Adds Pull Up"},
		{"effects and warnings", []string{"Adds Pull Up"}, []string{"a one-off is already recorded on 2026-10-12"},
			"Confirm this write to Hewn (record_workout):\n- Adds Pull Up\n\nWorth checking first:\n- a one-off is already recorded on 2026-10-12"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, ConfirmMessage("record_workout", tt.effects, tt.warnings)); diff != "" {
				t.Errorf("ConfirmMessage (-want +got):\n%s", diff)
			}
		})
	}
}
