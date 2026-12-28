package training

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSessionHistory(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   int
		want int
		err  string
	}{
		{0, 2, ""},
		{1, 1, ""},
		{5, 5, ""},
		{6, 0, "invalid_input: history: must be from 1 to 5, not 6 Next: give a number from 1 to 5, or 0 or leave it out for 2"},
		{-1, 0, "invalid_input: history: must be from 1 to 5, not -1 Next: give a number from 1 to 5, or 0 or leave it out for 2"},
	}
	for _, tt := range tests {
		got, err := SessionHistory(tt.in)
		if tt.err != "" {
			if err == nil || err.Error() != tt.err {
				t.Errorf("SessionHistory(%d) = %d, %v; want %s", tt.in, got, err, tt.err)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("SessionHistory(%d) = %d, %v; want %d", tt.in, got, err, tt.want)
		}
	}
}

// threeSessions is a program of Week 1 Days 1–3, resumed at ordinal 1.
func threeSessions(workouts, skipped [3]int) *ActiveProgram {
	p := &ActiveProgram{ID: "prg_1", Title: "P", ResumeOrdinal: 1}
	for i := range 3 {
		p.Sessions = append(p.Sessions, SessionState{SessionOut: Labelled(i+1, 1, i+1, ""), Workouts: workouts[i], Skipped: skipped[i] == 1})
	}
	return p
}

func TestChooseSession(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		active  *ActiveProgram
		ref     *SessionRef
		status  ReadStatus
		ordinal int // 0: no session
	}{
		{"no program", nil, nil, ReadNoActiveProgram, 0},
		{"no program, a session asked for", nil, &SessionRef{Ordinal: 1}, ReadNoActiveProgram, 0},
		{"the next session", threeSessions([3]int{}, [3]int{}), nil, ReadOK, 1},
		{"next skips done and skipped sessions", threeSessions([3]int{1, 0, 0}, [3]int{0, 1, 0}), nil, ReadOK, 3},
		{"out of order: Day 3 done leaves Day 2 next", threeSessions([3]int{1, 0, 1}, [3]int{}), nil, ReadOK, 2},
		{"every session done", threeSessions([3]int{1, 2, 1}, [3]int{}), nil, ReadProgramComplete, 0},
		{"a completed session by ordinal", threeSessions([3]int{2, 0, 0}, [3]int{}), &SessionRef{Ordinal: 1}, ReadOK, 1},
		{"a session by week and day", threeSessions([3]int{}, [3]int{}), &SessionRef{Week: 1, Day: 3}, ReadOK, 3},
		{"a session in a complete program", threeSessions([3]int{1, 1, 1}, [3]int{}), &SessionRef{Ordinal: 2}, ReadOK, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			status, s, err := ChooseSession(tt.active, tt.ref)
			if err != nil {
				t.Fatal(err)
			}
			ordinal := 0
			if s != nil {
				ordinal = s.Ordinal
			}
			if status != tt.status || ordinal != tt.ordinal {
				t.Errorf("ChooseSession = %s, session %d; want %s, %d", status, ordinal, tt.status, tt.ordinal)
			}
		})
	}
}

func TestChooseSessionErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		ref  SessionRef
		want string
	}{
		{"no such ordinal", SessionRef{Ordinal: 4}, "not_found: session: there is no session 4 in this program (it has 3) Next: get_program lists the sessions"},
		{"no such week", SessionRef{Week: 2, Day: 1}, "not_found: session: there is no Week 2 Day 1 in this program Next: get_program lists the sessions"},
		{"both forms", SessionRef{Ordinal: 1, Week: 1, Day: 1}, "invalid_input: session: give ordinal, or week and day, not both"},
		{"neither", SessionRef{}, "invalid_input: session: give ordinal, or week and day"},
		{"week alone", SessionRef{Week: 1}, "invalid_input: session.day: week and day go together Next: give both week and day, or the ordinal alone"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := ChooseSession(threeSessions([3]int{}, [3]int{}), &tt.ref)
			if err == nil || err.Error() != tt.want {
				t.Errorf("ChooseSession = %v, want %s", err, tt.want)
			}
		})
	}
}

func TestReadSession(t *testing.T) {
	t.Parallel()
	lib, _ := LoadLibrary()
	pullUp := Movement{ID: "mov_1", Name: "Pull Up", LibraryID: "pull-up", RepUnit: Reps, Laterality: Bilateral}
	hold := Movement{ID: "mov_2", Name: "Odd Hold", RepUnit: Seconds, Laterality: Bilateral}
	slots := []Slot{
		{Position: 1, DocumentName: "Pull Ups", Prescription: Prescription{Sets: 3, Min: 5, Max: 8, Unit: Reps}, Movement: pullUp},
		{Position: 2, DocumentName: "Odd Hold", Prescription: Prescription{Sets: 2, Min: 30, Max: 45, Unit: Seconds}, Movement: hold},
	}
	past := PastPerformance{WorkoutID: "wo_1", PerformedOn: "2026-10-01", Gym: "Home", Status: Done,
		Movement: MovementName{ID: "mov_1", Name: "Pull Up"}, Sets: []SetOut{{Position: 1, Side: None, Value: 8, Unit: Reps}}}
	history := map[string][]PastPerformance{"mov_1": {past}}
	week := &DraftWeek{Number: 1, Title: "Week 1", Notes: "Rest well."}

	tests := []struct {
		name   string
		state  SessionState
		resume int
		status SessionStatus // "" means StatusOf(state, resume)
		week   *DraftWeek
		want   SessionDetail
	}{
		{
			name:  "pending, with history on one slot",
			state: SessionState{SessionOut: Labelled(2, 1, 2, "Pull"), Notes: "Slow lowering."},
			week:  week, resume: 1,
			want: SessionDetail{SessionOut: Labelled(2, 1, 2, "Pull"), Notes: new("Slow lowering."), WeekTitle: new("Week 1"), WeekNotes: new("Rest well."),
				Slots: []SlotRead{
					{Position: 1, DocumentName: "Pull Ups", Prescription: slots[0].Prescription, Movement: pullUp.Brief(lib), LastPerformances: []PastPerformance{past}},
					{Position: 2, DocumentName: "Odd Hold", Prescription: slots[1].Prescription, Movement: hold.Brief(lib), LastPerformances: []PastPerformance{}},
				}},
		},
		{
			name:  "done twice",
			state: SessionState{SessionOut: Labelled(2, 1, 2, ""), Workouts: 2},
			week:  &DraftWeek{Number: 1, Title: "Week 1"}, resume: 1,
			want: SessionDetail{SessionOut: Labelled(2, 1, 2, ""), WeekTitle: new("Week 1"), Completed: true, TimesCompleted: 2},
		},
		{
			name:  "skipped counts as completed, never done",
			state: SessionState{SessionOut: Labelled(2, 1, 2, ""), Skipped: true},
			week:  week, resume: 1,
			want: SessionDetail{SessionOut: Labelled(2, 1, 2, ""), WeekTitle: new("Week 1"), WeekNotes: new("Rest well."), Completed: true},
		},
		{
			name:  "before the resume point",
			state: SessionState{SessionOut: Labelled(2, 1, 2, "")},
			week:  week, resume: 3,
			want: SessionDetail{SessionOut: Labelled(2, 1, 2, ""), WeekTitle: new("Week 1"), WeekNotes: new("Rest well."), Completed: true},
		},
		{
			name:   "a rotation's session done in an earlier pass, not this one",
			state:  SessionState{SessionOut: Unlabelled(2, "Pull"), Workouts: 1, Notes: "Slow lowering."},
			status: StatusPending,
			want:   SessionDetail{SessionOut: Unlabelled(2, "Pull"), Notes: new("Slow lowering."), TimesCompleted: 1},
		},
		{
			name:   "a session without a week",
			state:  SessionState{SessionOut: SessionOut{Ordinal: 2}},
			resume: 1,
			want:   SessionDetail{SessionOut: SessionOut{Ordinal: 2}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			status := tt.status
			if status == "" {
				status = StatusOf(tt.state, tt.resume)
			}
			got := ReadSession(tt.state, status, tt.week, slots, history, lib)
			if tt.want.Slots == nil {
				got.Slots = nil // the slot table is the first case's business
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("ReadSession (-want +got):\n%s", diff)
			}
		})
	}
}
