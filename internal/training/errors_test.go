package training

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrorRendering(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  *Error
		want string
	}{
		{"code and message", NotFound("", "no workout with that id"), "not_found: no workout with that id"},
		{"with field", Invalid("performances[2].sets[0].side", "record left and right sets separately"),
			"invalid_input: performances[2].sets[0].side: record left and right sets separately"},
		{"with hint", Conflict("session", "Week 1 Day 2 has a workout").WithHint("delete the workout first"),
			"conflict: session: Week 1 Day 2 has a workout Next: delete the workout first"},
		{"forbidden", Forbidden("this account isn't enabled"), "forbidden: this account isn't enabled"},
		{"internal names the request", Internal("req-123"),
			"internal: something went wrong on the server (request req-123) Next: retry once; if it fails again, tell the user and quote the request id"},
		{"declined says what to do instead", Declined(),
			"declined: the user declined this write in the host Next: ask the user what to change, then preview it again"},
		{"busy says to retry", Busy(), "busy: the server is busy with other writes Next: retry in a few seconds"},
		{"rate limited names the burst and the rate", RateLimited(60, 10),
			"rate_limited: too many calls from this account (more than 60 at once, or 10 a second) Next: wait a few seconds, then retry"},
		{"a rate below one a second", RateLimited(3, 0.5),
			"rate_limited: too many calls from this account (more than 3 at once, or 0.5 a second) Next: wait a few seconds, then retry"},
		{"at sets the field", CheckID(KindWorkout, "mov_x").At("workout_id"),
			`invalid_input: workout_id: expected a workout id (wo_…), got mov_… Next: list_recent_workouts shows your workouts and their ids`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.err.Error(); got != tt.want {
				t.Errorf("Error()\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestErrorCopiesDoNotAlias(t *testing.T) {
	t.Parallel()
	base := Invalid("a", "bad")
	_ = base.At("b").WithHint("h")
	if base.Field != "a" || base.Hint != "" {
		t.Errorf("At/WithHint mutated the original: %+v", base)
	}
}

func TestErrorUnwrapsThroughWrapping(t *testing.T) {
	t.Parallel()
	wrapped := fmt.Errorf("loading: %w", NotFound("workout_id", "no such workout"))
	e, ok := errors.AsType[*Error](wrapped)
	if !ok || e.Code != CodeNotFound {
		t.Errorf("errors.AsType found %v, %v", e, ok)
	}
}

// busy, rate_limited and internal say the same call may be sent again; every
// other code says the call must change first (decisions 0050, 0051, 0055).
func TestCodeRetryable(t *testing.T) {
	t.Parallel()
	want := map[Code]bool{
		CodeInvalidInput: false, CodeNotFound: false, CodeConflict: false, CodeNoActiveProgram: false, CodeForbidden: false,
		CodeDeclined: false, CodeBusy: true, CodeRateLimited: true, CodeInternal: true,
	}
	for code, retryable := range want {
		if got := code.Retryable(); got != retryable {
			t.Errorf("%s.Retryable() = %v, want %v", code, got, retryable)
		}
	}
}
