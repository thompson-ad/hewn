package training

import (
	"fmt"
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
		{"week alone", SessionRef{Week: 3}, "invalid_input: day: week and day go together Next: give both week and day, or the ordinal alone"},
		{"day alone", SessionRef{Day: 2}, "invalid_input: week: week and day go together Next: give both week and day, or the ordinal alone"},
		{"negative ordinal", SessionRef{Ordinal: -1}, "invalid_input: ordinal: must be at least 1 Next: sessions are numbered from 1, as get_program lists them"},
		{"negative week", SessionRef{Week: -1, Day: 2}, "invalid_input: week: must be at least 1 Next: sessions are numbered from 1, as get_program lists them"},
		{"negative day", SessionRef{Week: 1, Day: -2}, "invalid_input: day: must be at least 1 Next: sessions are numbered from 1, as get_program lists them"},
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

// A rotation's position walks its workouts and skips in order of date,
// created_at and id (design §5.4): each marks its session done in the
// current pass, a pass ends when every session is done, and sessions before
// the resume point count in the first pass only.
func TestRotationPosition(t *testing.T) {
	t.Parallel()
	rotation := []SessionState{{SessionOut: Unlabelled(1, "Push")}, {SessionOut: Unlabelled(2, "Pull")}, {SessionOut: Unlabelled(3, "Legs")}}
	n := 0
	workout := func(ordinal int, date string) RotationEvent {
		n++
		return RotationEvent{Ordinal: ordinal, Date: date, CreatedAt: "2026-10-12T18:00:00Z", ID: fmt.Sprintf("wo_%02d", n)}
	}
	skip := func(ordinal int, date string) RotationEvent {
		e := workout(ordinal, date)
		e.Skip = true
		return e
	}
	const day = "2026-10-12"
	tests := []struct {
		name      string
		resume    int
		events    []RotationEvent
		next      int
		pass      int
		completed int
		statuses  []SessionStatus
	}{
		{"no events", 1, nil, 1, 1, 0, []SessionStatus{StatusPending, StatusPending, StatusPending}},
		{"Push", 1, []RotationEvent{workout(1, day)}, 2, 1, 1, []SessionStatus{StatusCompleted, StatusPending, StatusPending}},
		{"Push, then Legs out of order", 1, []RotationEvent{workout(1, day), workout(3, day)},
			2, 1, 2, []SessionStatus{StatusCompleted, StatusPending, StatusCompleted}},
		{"a skip finishes the pass", 1, []RotationEvent{workout(1, day), workout(3, day), skip(2, day)},
			1, 2, 0, []SessionStatus{StatusPending, StatusPending, StatusPending}},
		{"Pull in pass 2", 1, []RotationEvent{workout(1, day), workout(3, day), skip(2, day), workout(2, day)},
			1, 2, 1, []SessionStatus{StatusPending, StatusCompleted, StatusPending}},
		{"a skip this pass", 1, []RotationEvent{skip(2, day)}, 1, 1, 1, []SessionStatus{StatusPending, StatusSkipped, StatusPending}},
		{"a repeat in a pass counts once", 1, []RotationEvent{workout(1, day), workout(1, day)},
			2, 1, 1, []SessionStatus{StatusCompleted, StatusPending, StatusPending}},
		{"events walk in date order, given in any", 1, []RotationEvent{workout(1, "2026-10-12"), workout(1, "2026-10-11"), workout(3, "2026-10-10"), workout(2, "2026-10-09")},
			2, 2, 1, []SessionStatus{StatusCompleted, StatusPending, StatusPending}},
		// By id these would walk 1, 3, 2, 1 and leave pass 2 with Push done.
		{"on one date, created_at orders them", 1, []RotationEvent{
			{Ordinal: 1, Date: day, CreatedAt: "2026-10-12T17:00:00Z", ID: "wo_z"},
			{Ordinal: 1, Date: day, CreatedAt: "2026-10-12T18:00:00Z", ID: "wo_a"},
			{Ordinal: 2, Date: day, CreatedAt: "2026-10-12T19:00:00Z", ID: "wo_m"},
			{Ordinal: 3, Date: day, CreatedAt: "2026-10-12T20:00:00Z", ID: "wo_b"}},
			1, 2, 0, []SessionStatus{StatusPending, StatusPending, StatusPending}},
		// As given these would walk 1, 1, 2, 3 and leave pass 2 empty.
		{"on one created_at, id orders them", 1, []RotationEvent{
			{Ordinal: 1, Date: day, CreatedAt: "2026-10-12T18:00:00Z", ID: "wo_d"},
			{Ordinal: 1, Date: day, CreatedAt: "2026-10-12T18:00:00Z", ID: "wo_a"},
			{Ordinal: 2, Date: day, CreatedAt: "2026-10-12T18:00:00Z", ID: "wo_b"},
			{Ordinal: 3, Date: day, CreatedAt: "2026-10-12T18:00:00Z", ID: "wo_c"}},
			2, 2, 1, []SessionStatus{StatusCompleted, StatusPending, StatusPending}},
		{"before the resume point in pass 1", 3, nil, 3, 1, 2, []SessionStatus{StatusBeforeResume, StatusBeforeResume, StatusPending}},
		{"not in pass 2", 3, []RotationEvent{workout(3, day)}, 1, 2, 0, []SessionStatus{StatusPending, StatusPending, StatusPending}},
		{"an event for no session is ignored", 1, []RotationEvent{workout(9, day)}, 1, 1, 0, []SessionStatus{StatusPending, StatusPending, StatusPending}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := ActiveProgram{Sessions: rotation, ResumeOrdinal: tt.resume, Repeats: true, Events: tt.events}
			want := Position{Next: new(rotation[tt.next-1].SessionOut), CompletedSessions: tt.completed, TotalSessions: 3, Pass: new(tt.pass)}
			if diff := cmp.Diff(want, a.Position()); diff != "" {
				t.Errorf("Position (-want +got):\n%s", diff)
			}
			var got []SessionStatus
			for _, s := range rotation {
				got = append(got, a.Status(s.Ordinal))
			}
			if diff := cmp.Diff(tt.statuses, got); diff != "" {
				t.Errorf("statuses (-want +got):\n%s", diff)
			}
		})
	}

	// A weekly program's position is the fixed-list rule, with no pass.
	weekly := ActiveProgram{Sessions: []SessionState{{SessionOut: Labelled(1, 1, 1, ""), Workouts: 1}, {SessionOut: Labelled(2, 1, 2, "")}}, ResumeOrdinal: 1}
	if diff := cmp.Diff(ComputePosition(weekly.Sessions, 1), weekly.Position()); diff != "" || weekly.Position().Pass != nil {
		t.Errorf("weekly Position (-ComputePosition +got):\n%s", diff)
	}
	if weekly.Status(1) != StatusCompleted || weekly.Status(2) != StatusPending {
		t.Errorf("weekly statuses %s, %s", weekly.Status(1), weekly.Status(2))
	}
}
