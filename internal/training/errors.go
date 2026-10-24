package training

import (
	"strconv"
	"strings"
)

// Code classifies an Error. The set is design §7.2's: a code is added there
// first, and never removed. invalid_input, not_found, conflict,
// no_active_program and forbidden are about the call, which needs changing
// before it is sent again; declined says the user said no to it in the host
// (decision 0057); busy and rate_limited say only to wait and send it again
// unchanged (decisions 0050, 0051); internal names a request id.
type Code string

// The error codes an agent can see.
const (
	CodeInvalidInput    Code = "invalid_input"
	CodeNotFound        Code = "not_found"
	CodeConflict        Code = "conflict"
	CodeNoActiveProgram Code = "no_active_program"
	CodeForbidden       Code = "forbidden"
	CodeDeclined        Code = "declined"
	CodeBusy            Code = "busy"
	CodeRateLimited     Code = "rate_limited"
	CodeInternal        Code = "internal"
)

// Retryable reports whether a call that failed with c may be sent again
// unchanged: busy and rate_limited once the account has waited, internal
// once (decisions 0050, 0051). The others say the call must change first.
func (c Code) Retryable() bool {
	return c == CodeBusy || c == CodeRateLimited || c == CodeInternal
}

// Error is the one error type (design §3). It is translated at the storage
// edge (sql.ErrNoRows → not_found) and rendered at the MCP edge as
// "<code>: <field>: <message> Next: <hint>".
type Error struct {
	Code    Code
	Field   string // the input path the error is about, e.g. "performances[2].sets[0].side"; may be empty
	Message string
	Hint    string // what the agent can do next; may be empty
}

// Error renders the error the way an agent reads it.
func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString(string(e.Code))
	b.WriteString(": ")
	if e.Field != "" {
		b.WriteString(e.Field)
		b.WriteString(": ")
	}
	b.WriteString(e.Message)
	if e.Hint != "" {
		b.WriteString(" Next: ")
		b.WriteString(e.Hint)
	}
	return b.String()
}

// At returns a copy of e about field.
func (e *Error) At(field string) *Error {
	c := *e
	c.Field = field
	return &c
}

// WithHint returns a copy of e with a next-step hint.
func (e *Error) WithHint(hint string) *Error {
	c := *e
	c.Hint = hint
	return &c
}

// Invalid is an invalid_input error about field.
func Invalid(field, message string) *Error {
	return &Error{Code: CodeInvalidInput, Field: field, Message: message}
}

// NotFound is a not_found error about field.
func NotFound(field, message string) *Error {
	return &Error{Code: CodeNotFound, Field: field, Message: message}
}

// Conflict is a conflict error about field.
func Conflict(field, message string) *Error {
	return &Error{Code: CodeConflict, Field: field, Message: message}
}

// Forbidden is a forbidden error.
func Forbidden(message string) *Error {
	return &Error{Code: CodeForbidden, Message: message}
}

// Declined is the error of a write the user declined, dismissed or left
// unticked when the host asked them to confirm it (decision 0057). It never
// ran.
func Declined() *Error {
	return &Error{Code: CodeDeclined, Message: "the user declined this write in the host",
		Hint: "ask the user what to change, then preview it again"}
}

// Busy is the error of a write that couldn't have the writer, which takes
// one write at a time, within the wait (decision 0050). Nothing ran, so the
// same call can be sent again unchanged.
func Busy() *Error {
	return &Error{Code: CodeBusy, Message: "the server is busy with other writes", Hint: "retry in a few seconds"}
}

// RateLimited is the error of a tool call over its account's rate: burst
// calls at once, regaining perSecond each second (decision 0051). Either may
// be what ran out, so it names both. The call never ran, so it can be sent
// again unchanged once the account has waited.
func RateLimited(burst int, perSecond float64) *Error {
	return &Error{Code: CodeRateLimited,
		Message: "too many calls from this account (more than " + strconv.Itoa(burst) + " at once, or " + number(perSecond) + " a second)",
		Hint:    "wait a few seconds, then retry"}
}

// Internal is an internal error carrying the request id that is also logged.
func Internal(requestID string) *Error {
	return &Error{Code: CodeInternal, Message: "something went wrong on the server (request " + requestID + ")",
		Hint: "retry once; if it fails again, tell the user and quote the request id"}
}

// Under returns a copy of e whose field sits under prefix: "id" under
// "resolutions[2].movement" is "resolutions[2].movement.id".
func (e *Error) Under(prefix string) *Error {
	c := *e
	switch {
	case c.Field == "":
		c.Field = prefix
	case prefix != "":
		c.Field = prefix + "." + c.Field
	}
	return &c
}
