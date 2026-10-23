package training

import (
	"fmt"
	"strconv"
)

// SessionRef names a session in an input: by ordinal, or by week and day
// (design §7.3). Outputs never return one; they return SessionOut.
type SessionRef struct {
	Ordinal int `json:"ordinal,omitzero" jsonschema:"the session's position in program order, from 1; give this, or week and day"`
	Week    int `json:"week,omitzero" jsonschema:"the session's week; give with day"`
	Day     int `json:"day,omitzero" jsonschema:"the session's day within its week; give with week"`
}

// Check validates the ref's form: an ordinal alone, or a week and a day
// together, each at least 1 (A44). Fields are relative to the ref.
func (r SessionRef) Check() *Error {
	byOrdinal, byLabel := r.Ordinal != 0, r.Week != 0 || r.Day != 0
	switch {
	case byOrdinal && byLabel:
		return Invalid("", "give ordinal, or week and day, not both")
	case !byOrdinal && !byLabel:
		return Invalid("", "give ordinal, or week and day")
	case byOrdinal && r.Ordinal < 1:
		return Invalid("ordinal", "must be at least 1")
	case byOrdinal:
		return nil
	case r.Day == 0:
		return Invalid("day", "week and day go together")
	case r.Week == 0:
		return Invalid("week", "week and day go together")
	case r.Week < 1:
		return Invalid("week", "must be at least 1")
	case r.Day < 1:
		return Invalid("day", "must be at least 1")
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

// SessionState is a session with what position needs to know about it.
type SessionState struct {
	SessionOut
	Workouts int  // workouts recorded against it
	Skipped  bool // a skip exists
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
	Next              *SessionOut `json:"next" jsonschema:"the first session in program order that is not completed; null when the program is complete"`
	CompletedSessions int         `json:"completed_sessions" jsonschema:"sessions with a workout, a skip, or before the resume point"`
	TotalSessions     int         `json:"total_sessions" jsonschema:"sessions in the program"`
	ProgramComplete   bool        `json:"program_complete" jsonschema:"every session is completed"`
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
