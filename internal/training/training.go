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

// MeasureUnit is what a set or a prescription counts. Extensible (UX §9):
// only reps and seconds exist in step 1.
type MeasureUnit string

// The measure units.
const (
	Reps    MeasureUnit = "reps"
	Seconds MeasureUnit = "seconds"
)

// MeasureUnits lists every MeasureUnit, in the order schemas show them.
var MeasureUnits = []MeasureUnit{Reps, Seconds}

// Laterality says whether a movement is done one side at a time.
type Laterality string

// The lateralities.
const (
	Bilateral   Laterality = "bilateral"
	Unilateral  Laterality = "unilateral"
	Alternating Laterality = "alternating"
)

// Lateralities lists every Laterality, in the order schemas show them.
var Lateralities = []Laterality{Bilateral, Unilateral, Alternating}

// Equipment is one thing a library movement needs (design §5.8).
type Equipment string

// EquipmentValues is the library's equipment vocabulary.
var EquipmentValues = []Equipment{
	"back_extension_bench", "band", "barbell", "bodyweight", "box", "cable", "dip_station", "dumbbell", "ez_bar",
	"ghd", "kettlebell", "machine", "preacher_bench", "pull_up_bar", "smith_machine", "trap_bar", "trx",
}

// Prescription is a slot's dose: sets of a rep or seconds range.
type Prescription struct {
	Sets int         `json:"sets" jsonschema:"number of sets; for a unilateral movement, sets per side"`
	Min  int         `json:"min" jsonschema:"bottom of the rep or seconds range"`
	Max  int         `json:"max" jsonschema:"top of the rep or seconds range; equal to min for a single number"`
	Unit MeasureUnit `json:"unit" jsonschema:"what min and max count"`
}

// LibraryBrief is the part of a library entry a read returns with a movement.
type LibraryBrief struct {
	ID              string      `json:"id" jsonschema:"the library entry's id"`
	Name            string      `json:"name" jsonschema:"the library entry's name"`
	Family          string      `json:"family" jsonschema:"substitution group: movements in one family fill the same slot"`
	Equipment       []Equipment `json:"equipment" jsonschema:"everything the movement needs"`
	DemoURL         string      `json:"demo_url" jsonschema:"demo video"`
	LoadProgression string      `json:"load_progression" jsonschema:"how load advances: microloadable, fixed_increments, loadable_bodyweight or bodyweight_only"`
	CautionTags     []string    `json:"caution_tags" jsonschema:"screening flags such as axial_compression or deep_knee_flexion; empty when none"`
}

// MovementBrief is one of the user's movements as reads return it.
type MovementBrief struct {
	ID         string        `json:"id" jsonschema:"the movement's id"`
	Name       string        `json:"name" jsonschema:"the movement's name"`
	Laterality Laterality    `json:"laterality" jsonschema:"unilateral movements are recorded per side"`
	RepUnit    MeasureUnit   `json:"rep_unit" jsonschema:"what its sets count"`
	Library    *LibraryBrief `json:"library" jsonschema:"the library entry it links to; null when unlinked"`
}

// Committed is what every write tool returns (design §7.3): the stored
// record, what the write did, and anything worth telling the user. Write
// outputs embed it and may add tool-specific fields beside it.
type Committed[T any] struct {
	Mode     string   `json:"mode" jsonschema:"always committed: the write was stored"`
	Record   T        `json:"record" jsonschema:"what was stored"`
	Effects  []string `json:"effects" jsonschema:"what the write did, in words"`
	Warnings []string `json:"warnings" jsonschema:"things worth telling the user; none of them stopped the write"`
}

// Commit is a Committed with non-nil lists.
func Commit[T any](record T, effects, warnings []string) Committed[T] {
	return Committed[T]{Mode: "committed", Record: record, Effects: nonNil(effects), Warnings: nonNil(warnings)}
}
