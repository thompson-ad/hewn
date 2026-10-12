package training

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSessionRefCheck(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		ref  SessionRef
		want string // "" means valid
	}{
		{"ordinal", SessionRef{Ordinal: 7}, ""},
		{"week and day", SessionRef{Week: 3, Day: 1}, ""},
		{"both forms", SessionRef{Ordinal: 7, Week: 3, Day: 1}, "invalid_input: give ordinal, or week and day, not both"},
		{"ordinal and week", SessionRef{Ordinal: 7, Week: 3}, "invalid_input: give ordinal, or week and day, not both"},
		{"neither", SessionRef{}, "invalid_input: give ordinal, or week and day"},
		{"week alone", SessionRef{Week: 3}, "invalid_input: day: week and day go together"},
		{"day alone", SessionRef{Day: 2}, "invalid_input: week: week and day go together"},
		{"negative ordinal", SessionRef{Ordinal: -1}, "invalid_input: ordinal: must be at least 1"},
		{"negative week", SessionRef{Week: -1, Day: 2}, "invalid_input: week: must be at least 1"},
		{"negative day", SessionRef{Week: 1, Day: -2}, "invalid_input: day: must be at least 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.ref.Check()
			if tt.want == "" {
				if err != nil {
					t.Errorf("Check = %v", err)
				}
				return
			}
			if err == nil || err.Error() != tt.want {
				t.Errorf("Check = %v, want %s", err, tt.want)
			}
		})
	}
}

func TestSessionLabel(t *testing.T) {
	t.Parallel()
	if got := SessionLabel(Labelled(8, 3, 2, "")); got != "Week 3 Day 2" {
		t.Errorf("labelled = %q", got)
	}
	if got := SessionLabel(SessionOut{Ordinal: 8}); got != "Session 8" {
		t.Errorf("unlabelled = %q", got)
	}
}

func TestLabelled(t *testing.T) {
	t.Parallel()
	want := SessionOut{Ordinal: 8, Week: new(3), Day: new(2), Title: new("Legs")}
	if diff := cmp.Diff(want, Labelled(8, 3, 2, "Legs")); diff != "" {
		t.Errorf("Labelled (-want +got):\n%s", diff)
	}
	if got := Labelled(1, 1, 1, ""); got.Title != nil {
		t.Errorf("an empty title is %q, want null", *got.Title)
	}
}

// program is three weeks of two days: ordinals 1..6.
func program() []SessionState {
	var ss []SessionState
	for w := 1; w <= 3; w++ {
		for d := 1; d <= 2; d++ {
			ss = append(ss, SessionState{SessionOut: Labelled(len(ss)+1, w, d, "")})
		}
	}
	return ss
}

func TestFindSession(t *testing.T) {
	t.Parallel()
	ss := program()
	tests := []struct {
		name string
		ref  SessionRef
		want int // ordinal; 0 means an error
		err  string
	}{
		{"by ordinal", SessionRef{Ordinal: 3}, 3, ""},
		{"by week and day", SessionRef{Week: 2, Day: 1}, 3, ""},
		{"ordinal past the end", SessionRef{Ordinal: 7}, 0, "not_found: there is no session 7 in this program (it has 6) Next: get_program lists the sessions"},
		{"no such day", SessionRef{Week: 2, Day: 3}, 0, "not_found: there is no Week 2 Day 3 in this program Next: get_program lists the sessions"},
		{"bad form", SessionRef{}, 0, "invalid_input: give ordinal, or week and day"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := FindSession(ss, tt.ref)
			if tt.err != "" {
				if err == nil || err.Error() != tt.err {
					t.Fatalf("FindSession = %v, want %s", err, tt.err)
				}
				return
			}
			if err != nil || got.Ordinal != tt.want {
				t.Errorf("FindSession = %+v, %v, want ordinal %d", got, err, tt.want)
			}
		})
	}
}

func TestStatusOf(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		s      SessionState
		resume int
		want   SessionStatus
	}{
		{"pending", SessionState{Ordinal: 3}, 1, StatusPending},
		{"before the resume point", SessionState{Ordinal: 3}, 4, StatusBeforeResume},
		{"at the resume point", SessionState{Ordinal: 4}, 4, StatusPending},
		{"skipped", SessionState{Ordinal: 3, Skipped: true}, 1, StatusSkipped},
		{"a workout beats a skip", SessionState{Ordinal: 3, Skipped: true, Workouts: 1}, 1, StatusCompleted},
		{"a workout beats the resume point", SessionState{Ordinal: 3, Workouts: 2}, 5, StatusCompleted},
		{"a skip beats the resume point", SessionState{Ordinal: 3, Skipped: true}, 5, StatusSkipped},
	}
	for _, tt := range tests {
		if got := StatusOf(tt.s, tt.resume); got != tt.want {
			t.Errorf("%s: StatusOf = %s, want %s", tt.name, got, tt.want)
		}
	}
}

func TestComputePosition(t *testing.T) {
	t.Parallel()
	with := func(f func(ss []SessionState)) []SessionState {
		ss := program()
		f(ss)
		return ss
	}
	next := func(ordinal, week, day int) *SessionOut { return new(Labelled(ordinal, week, day, "")) }
	tests := []struct {
		name   string
		ss     []SessionState
		resume int
		want   Position
	}{
		{"fresh", program(), 1, Position{Next: next(1, 1, 1), CompletedSessions: 0, TotalSessions: 6}},
		{"resumed at week 2", program(), 3, Position{Next: next(3, 2, 1), CompletedSessions: 2, TotalSessions: 6}},
		{"out of order leaves the gap next", with(func(ss []SessionState) { ss[2].Workouts = 1 }), 1,
			Position{Next: next(1, 1, 1), CompletedSessions: 1, TotalSessions: 6}},
		{"day 3 before day 2", with(func(ss []SessionState) { ss[0].Workouts, ss[2].Workouts = 1, 1 }), 1,
			Position{Next: next(2, 1, 2), CompletedSessions: 2, TotalSessions: 6}},
		{"a skip completes", with(func(ss []SessionState) { ss[0].Skipped = true }), 1,
			Position{Next: next(2, 1, 2), CompletedSessions: 1, TotalSessions: 6}},
		{"repeats count once", with(func(ss []SessionState) { ss[0].Workouts = 3 }), 1,
			Position{Next: next(2, 1, 2), CompletedSessions: 1, TotalSessions: 6}},
		{"everything done", with(func(ss []SessionState) {
			for i := range ss {
				ss[i].Workouts = 1
			}
		}), 1, Position{CompletedSessions: 6, TotalSessions: 6, ProgramComplete: true}},
		{"resumed past a done session", with(func(ss []SessionState) { ss[4].Skipped = true; ss[5].Workouts = 1 }), 5,
			Position{CompletedSessions: 6, TotalSessions: 6, ProgramComplete: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, ComputePosition(tt.ss, tt.resume)); diff != "" {
				t.Errorf("ComputePosition (-want +got):\n%s", diff)
			}
		})
	}
}
