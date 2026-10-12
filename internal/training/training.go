// Package training is Hewn's functional core: the product's types and rules
// as pure functions. It imports only the standard library (enforced by
// internal/arch), does no I/O, and never reads the clock: callers pass now.
//
// The vocabulary here is the contract's shared vocabulary (design §7.3). It
// only grows: fields are added, never removed or renamed (roadmap §3 rule 3).
package training

import "time"

// LoadUnit is the unit of an external load or a bodyweight: "kg" or "lb".
type LoadUnit string

// The load units.
const (
	KG LoadUnit = "kg"
	LB LoadUnit = "lb"
)

// LoadUnits lists every LoadUnit, in the order schemas show them.
var LoadUnits = []LoadUnit{KG, LB}

// Profile is the user's standing information (UX §3): opaque markdown apart
// from units and timezone.
type Profile struct {
	Units     LoadUnit `json:"units" jsonschema:"the user's default unit for loads and bodyweight"`
	Timezone  string   `json:"timezone" jsonschema:"IANA time zone name; today is the current date here"`
	Body      string   `json:"body" jsonschema:"the user's standing information as markdown: gyms and their equipment, injuries and constraints, standing rules, agent preferences"`
	UpdatedAt string   `json:"updated_at" jsonschema:"when the profile last changed, UTC RFC 3339"`
}

// DefaultProfile is the profile a newly enabled user starts with.
func DefaultProfile(updatedAt string) Profile {
	return Profile{Units: KG, Timezone: "UTC", Body: "", UpdatedAt: updatedAt}
}

// Timestamp formats t the way every *_at column stores it: fixed-width UTC
// RFC 3339, e.g. 2026-10-01T06:12:00Z. Never bind a time.Time.
func Timestamp(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
