package training

// The bounds of a session read's history (design §7.4).
const (
	DefaultHistory = 2
	MaxHistory     = 5
)

// SessionHistory checks how many last performances per slot a session read
// returns: 1–5, and 2 when n is 0 (absent).
func SessionHistory(n int) (int, *Error) {
	return Limit("history", n, DefaultHistory, MaxHistory)
}

// ReadStatus says what a session read found.
type ReadStatus string

// The session read statuses.
const (
	ReadOK              ReadStatus = "ok"                // a session is returned
	ReadNoActiveProgram ReadStatus = "no_active_program" // nothing has been imported
	ReadProgramComplete ReadStatus = "program_complete"  // every session is complete and none was asked for
)

// ReadStatuses lists every ReadStatus, in the order schemas show them.
var ReadStatuses = []ReadStatus{ReadOK, ReadNoActiveProgram, ReadProgramComplete}

// ChooseSession decides which session a session read returns (UX §5.2,
// §6): the one ref names, or the next one. Without an active program there
// is none to return, asked for or not; a complete program has no next
// session, but any of its sessions can still be asked for. Error fields are
// the tool's input paths.
func ChooseSession(active *ActiveProgram, ref *SessionRef) (ReadStatus, *SessionState, *Error) {
	if active == nil {
		return ReadNoActiveProgram, nil, nil
	}
	if ref != nil {
		s, err := FindSession(active.Sessions, *ref)
		if err != nil {
			return "", nil, err.Under("session")
		}
		return ReadOK, &s, nil
	}
	next := active.Position().Next
	if next == nil {
		return ReadProgramComplete, nil, nil
	}
	s, err := FindSession(active.Sessions, SessionRef{Ordinal: next.Ordinal})
	if err != nil {
		return "", nil, err.Under("session")
	}
	return ReadOK, &s, nil
}

// SessionDetail is a session as the session read returns it (design §7.4).
type SessionDetail struct {
	SessionOut
	Notes          *string    `json:"notes" jsonschema:"the session's notes from the program; null when none"`
	WeekTitle      *string    `json:"week_title" jsonschema:"the week's title; null when the session has no week"`
	WeekNotes      *string    `json:"week_notes" jsonschema:"the week's notes from the program; null when none"`
	Completed      bool       `json:"completed" jsonschema:"the session is completed: it has a workout, is skipped, or is before the resume point; in a rotation, in the current pass"`
	TimesCompleted int        `json:"times_completed" jsonschema:"workouts recorded against the session"`
	Slots          []SlotRead `json:"slots" jsonschema:"the session's slots in order"`
}

// SlotRead is one slot of a session read: what is prescribed and what the
// user last did with its movement.
type SlotRead struct {
	Position         int               `json:"position" jsonschema:"the slot's place in the session, from 1"`
	DocumentName     string            `json:"document_name" jsonschema:"the exercise name as the program wrote it"`
	Movement         MovementBrief     `json:"movement" jsonschema:"the user's movement the slot prescribes, with its library metadata"`
	Prescription     Prescription      `json:"prescription" jsonschema:"sets and the rep or seconds range"`
	LastPerformances []PastPerformance `json:"last_performances" jsonschema:"the movement's latest performances with recorded sets, in any program, newest first; empty when it has none"`
}

// ReadSession assembles a session for the session read: its labels and
// notes, its week's title and notes (week is nil for a session without one),
// whether it is completed (status, which in a rotation is the current
// pass's) and how often, and each slot with its movement's history. history
// holds each movement's last performances by movement id, newest first,
// already cut to the length asked for. It returns no target and no
// suggestion: the user decides what to lift (UX §2).
func ReadSession(s SessionState, status SessionStatus, week *DraftWeek, slots []Slot, history map[string][]PastPerformance, lib *Library) SessionDetail {
	d := SessionDetail{
		SessionOut:     s.SessionOut,
		Notes:          optional(s.Notes),
		Completed:      status != StatusPending,
		TimesCompleted: s.Workouts,
		Slots:          []SlotRead{},
	}
	if week != nil {
		d.WeekTitle, d.WeekNotes = optional(week.Title), optional(week.Notes)
	}
	for _, sl := range slots {
		d.Slots = append(d.Slots, SlotRead{Position: sl.Position, DocumentName: sl.DocumentName, Movement: sl.Movement.Brief(lib),
			Prescription: sl.Prescription, LastPerformances: nonNil(history[sl.Movement.ID])})
	}
	return d
}
