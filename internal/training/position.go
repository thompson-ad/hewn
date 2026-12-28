package training

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// SessionRef names a session in an input: by ordinal, or by week and day
// (design §7.3). Outputs never return one; they return SessionOut.
type SessionRef struct {
	Ordinal int `json:"ordinal,omitzero" jsonschema:"the session's position in program order, from 1; give this, or week and day"`
	Week    int `json:"week,omitzero" jsonschema:"the session's week, from 1; give with day"`
	Day     int `json:"day,omitzero" jsonschema:"the session's day within its week, from 1; give with week"`
}

// Check validates the ref's form: an ordinal alone, or a week and a day
// together, each at least 1 (A44). Fields are relative to the ref.
func (r SessionRef) Check() *Error {
	const (
		fromOne  = "sessions are numbered from 1, as get_program lists them"
		together = "give both week and day, or the ordinal alone"
	)
	byOrdinal, byLabel := r.Ordinal != 0, r.Week != 0 || r.Day != 0
	switch {
	case byOrdinal && byLabel:
		return Invalid("", "give ordinal, or week and day, not both")
	case !byOrdinal && !byLabel:
		return Invalid("", "give ordinal, or week and day")
	case byOrdinal && r.Ordinal < 1:
		return Invalid("ordinal", "must be at least 1").WithHint(fromOne)
	case byOrdinal:
		return nil
	case r.Day == 0:
		return Invalid("day", "week and day go together").WithHint(together)
	case r.Week == 0:
		return Invalid("week", "week and day go together").WithHint(together)
	case r.Week < 1:
		return Invalid("week", "must be at least 1").WithHint(fromOne)
	case r.Day < 1:
		return Invalid("day", "must be at least 1").WithHint(fromOne)
	}
	return nil
}

// SessionOut is a session as every output returns it: the ordinal is its
// identity, week and day its labels (null for programs without weeks).
type SessionOut struct {
	Ordinal int     `json:"ordinal" jsonschema:"the session's position in program order, from 1"`
	Week    *int    `json:"week" jsonschema:"the session's week; null when the program has no weeks"`
	Day     *int    `json:"day" jsonschema:"the session's day within its week; null when the program has no weeks"`
	Title   *string `json:"title" jsonschema:"the day's title from the program; null when it has none"`
}

// Labelled is a session with a week and day; an empty title is null.
func Labelled(ordinal, week, day int, title string) SessionOut {
	s := SessionOut{Ordinal: ordinal, Week: new(week), Day: new(day)}
	if title != "" {
		s.Title = new(title)
	}
	return s
}

// Unlabelled is a rotation's session, which has no week or day; an empty
// title is null.
func Unlabelled(ordinal int, title string) SessionOut {
	s := SessionOut{Ordinal: ordinal}
	if title != "" {
		s.Title = new(title)
	}
	return s
}

// SessionLabel renders a session for people: "Week 3 Day 2", or "Session 8"
// when it has no week and day.
func SessionLabel(s SessionOut) string {
	if s.Week != nil && s.Day != nil {
		return fmt.Sprintf("Week %d Day %d", *s.Week, *s.Day)
	}
	return "Session " + strconv.Itoa(s.Ordinal)
}

// SessionStatus is where a session stands (design §5.4).
type SessionStatus string

// The session statuses, in order of precedence.
const (
	StatusCompleted    SessionStatus = "completed"     // a workout references it
	StatusSkipped      SessionStatus = "skipped"       // marked skipped
	StatusBeforeResume SessionStatus = "before_resume" // before the resume point given at import
	StatusPending      SessionStatus = "pending"       // none of the above
)

// SessionStatuses lists every SessionStatus, in the order schemas show them.
var SessionStatuses = []SessionStatus{StatusCompleted, StatusSkipped, StatusBeforeResume, StatusPending}

// SessionState is a session with what position needs to know about it, and
// the notes a read of the session shows. Only a session loaded from storage
// has its notes: a state built to work out position leaves them out.
type SessionState struct {
	SessionOut
	Workouts int    // workouts recorded against it
	Skipped  bool   // a skip exists
	Notes    string // the program's text for it; "" if none, or not loaded
}

// StatusOf is the session's status in a program resumed at resumeOrdinal.
func StatusOf(s SessionState, resumeOrdinal int) SessionStatus {
	switch {
	case s.Workouts > 0:
		return StatusCompleted
	case s.Skipped:
		return StatusSkipped
	case s.Ordinal < resumeOrdinal:
		return StatusBeforeResume
	}
	return StatusPending
}

// Position is where the user is in the active program (UX §6).
type Position struct {
	Next              *SessionOut `json:"next" jsonschema:"the first session in program order that is not completed (in a rotation, in the current pass); null when the program is complete, which a rotation never is"`
	CompletedSessions int         `json:"completed_sessions" jsonschema:"sessions with a workout, a skip, or before the resume point; in a rotation, in the current pass"`
	TotalSessions     int         `json:"total_sessions" jsonschema:"sessions in the program"`
	ProgramComplete   bool        `json:"program_complete" jsonschema:"every session is completed; never true for a rotation"`
	Pass              *int        `json:"pass" jsonschema:"the current pass through a rotation, from 1; null for a program that doesn't repeat"`
}

// ComputePosition finds the next session: the uncompleted one with the
// lowest ordinal. sessions are in program order. Nothing about dates or
// elapsed time affects it.
func ComputePosition(sessions []SessionState, resumeOrdinal int) Position {
	p := Position{TotalSessions: len(sessions)}
	for _, s := range sessions {
		if StatusOf(s, resumeOrdinal) != StatusPending {
			p.CompletedSessions++
		} else if p.Next == nil {
			p.Next = new(s.SessionOut)
		}
	}
	p.ProgramComplete = p.Next == nil
	return p
}

// FindSession finds the session ref names. Error fields are relative to the
// ref.
func FindSession(sessions []SessionState, ref SessionRef) (SessionState, *Error) {
	if err := ref.Check(); err != nil {
		return SessionState{}, err
	}
	for _, s := range sessions {
		if ref.Ordinal != 0 && s.Ordinal == ref.Ordinal ||
			ref.Ordinal == 0 && s.Week != nil && s.Day != nil && *s.Week == ref.Week && *s.Day == ref.Day {
			return s, nil
		}
	}
	const hint = "get_program lists the sessions"
	if ref.Ordinal != 0 {
		return SessionState{}, NotFound("", fmt.Sprintf("there is no session %d in this program (it has %d)", ref.Ordinal, len(sessions))).WithHint(hint)
	}
	return SessionState{}, NotFound("", fmt.Sprintf("there is no Week %d Day %d in this program", ref.Week, ref.Day)).WithHint(hint)
}

// RotationEvent is a workout or a skip against one of a rotation's
// sessions: what its passes are walked from (design §5.4).
type RotationEvent struct {
	Ordinal   int
	Date      string // a workout's performed_on, or a skip's skipped_on
	CreatedAt string
	ID        string
	Skip      bool
}

// plannedID is the id a planned workout or skip walks with: it sorts after
// any stored id with the same created_at, as the id it will get does.
const plannedID = "~"

// pass is a program as position sees it: a weekly program's sessions and
// resume ordinal as they are; a rotation's sessions as they stand in its
// current pass, the resume ordinal that applies in it (1 after the first),
// the pass, the skips in it, and the event that finished the previous pass
// while nothing has happened in this one.
type pass struct {
	sessions []SessionState
	resume   int
	number   int                     // from 1; 0 for a weekly program
	skips    map[int][]RotationEvent // by ordinal
	rolledBy *RotationEvent
}

// landing is where one event falls in a rotation's walk: the pass, and its
// session's status in that pass just before it. In a weekly program, which
// has no passes, pass is 0 and status is the session's before the workout.
type landing struct {
	pass   int
	status SessionStatus
}

// current is the program's pass.
func (a ActiveProgram) current() pass {
	p, _ := a.walk("")
	return p
}

// walk walks a rotation's events in order of date, created_at and id (its
// time-ordered part, not its kind prefix): each
// marks its session done in the pass, and when every session is done the
// next pass starts empty. It returns the current pass and where the event
// with id lands (zero when id is "" or none has it). A weekly program's
// pass is its sessions as they are.
func (a ActiveProgram) walk(id string) (pass, landing) {
	if !a.Repeats {
		return pass{sessions: a.Sessions, resume: a.ResumeOrdinal}, landing{}
	}
	events := slices.Clone(a.Events)
	// Ties on created_at go by the id without its kind prefix: that part is a
	// UUIDv7, so it orders a workout and a skip by when each was made.
	body := func(id string) string {
		_, b, ok := strings.Cut(id, "_")
		if !ok {
			return id
		}
		return b
	}
	slices.SortFunc(events, func(x, y RotationEvent) int {
		return cmp.Or(cmp.Compare(x.Date, y.Date), cmp.Compare(x.CreatedAt, y.CreatedAt), cmp.Compare(body(x.ID), body(y.ID)))
	})
	empty := func() []SessionState {
		out := make([]SessionState, len(a.Sessions))
		for i, s := range a.Sessions {
			out[i] = SessionState{SessionOut: s.SessionOut}
		}
		return out
	}
	p := pass{sessions: empty(), resume: a.ResumeOrdinal, number: 1, skips: map[int][]RotationEvent{}}
	var at landing
	for _, e := range events {
		i := slices.IndexFunc(p.sessions, func(s SessionState) bool { return s.Ordinal == e.Ordinal })
		if i < 0 {
			continue
		}
		if id != "" && e.ID == id {
			at = landing{pass: p.number, status: StatusOf(p.sessions[i], p.resume)}
		}
		p.rolledBy = nil
		if e.Skip {
			p.sessions[i].Skipped = true
			p.skips[e.Ordinal] = append(p.skips[e.Ordinal], e)
		} else {
			p.sessions[i].Workouts++
		}
		if !slices.ContainsFunc(p.sessions, func(s SessionState) bool { return StatusOf(s, p.resume) == StatusPending }) {
			p = pass{sessions: empty(), resume: 1, number: p.number + 1, skips: map[int][]RotationEvent{}, rolledBy: &e}
		}
	}
	return p, at
}

// Position is where the user is in the program: the fixed-list rule, in a
// rotation applied to its current pass (design §5.4).
func (a ActiveProgram) Position() Position {
	c := a.current()
	p := ComputePosition(c.sessions, c.resume)
	if a.Repeats {
		p.Pass = new(c.number)
	}
	return p
}

// Status is a session's status; in a rotation, in its current pass.
func (a ActiveProgram) Status(ordinal int) SessionStatus {
	c := a.current()
	for _, s := range c.sessions {
		if s.Ordinal == ordinal {
			return StatusOf(s, c.resume)
		}
	}
	return StatusPending
}
