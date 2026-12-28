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

// DistanceUnit is the unit of how far a set went: "m", "km" or "mi".
type DistanceUnit string

// The distance units.
const (
	Metres     DistanceUnit = "m"
	Kilometres DistanceUnit = "km"
	Miles      DistanceUnit = "mi"
)

// DistanceUnits lists every DistanceUnit, in the order schemas show them.
var DistanceUnits = []DistanceUnit{Metres, Kilometres, Miles}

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
	"air_bike", "back_extension_bench", "band", "barbell", "bench", "bicycle", "bodyweight",
	"box", "cable", "dip_station", "dumbbell", "elliptical", "ez_bar", "ghd", "jump_rope",
	"kettlebell", "machine", "pool", "preacher_bench", "pull_up_bar", "rack", "rower",
	"ski_erg", "smith_machine", "stair_climber", "stationary_bike", "trap_bar", "treadmill", "trx",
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
	DemoURL         string      `json:"demo_url" jsonschema:"demo video URL; empty when the entry has none"`
	LoadProgression string      `json:"load_progression" jsonschema:"how load advances: microloadable, fixed_increments, loadable_bodyweight or bodyweight_only"`
	CautionTags     []string    `json:"caution_tags" jsonschema:"screening flags such as axial_compression or deep_knee_flexion; empty when none"`
}

// MovementBrief is one of the user's movements as reads return it. In a
// preview, a movement the write would create has no id yet: ID is "", and
// stays a string rather than absent or null (decision 0033).
type MovementBrief struct {
	ID         string        `json:"id" jsonschema:"the movement's id; empty only in a preview, for a movement the write would create"`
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

// Warn adds a warning to c: a replayed result says it is one (decision 0056).
func (c *Committed[T]) Warn(w string) {
	c.Warnings = append(c.Warnings, w)
}

// Report sets everything in c but its record: the mode, and the effects and
// warnings of the plan the write ran, as non-nil lists. The write-tool module
// calls it on every commit, so no tool sets them (design §6).
func (c *Committed[T]) Report(effects, warnings []string) {
	c.Mode, c.Effects, c.Warnings = "committed", nonNil(effects), nonNil(warnings)
}

// PerformanceStatus says how a performance relates to its slot (UX §3,
// deviations): done as prescribed, swapped for another movement, dropped, or
// added with no slot.
type PerformanceStatus string

// The performance statuses.
const (
	Done    PerformanceStatus = "done"
	Swapped PerformanceStatus = "swapped"
	Dropped PerformanceStatus = "dropped"
	Added   PerformanceStatus = "added"
)

// PerformanceStatuses lists every PerformanceStatus, in the order schemas show them.
var PerformanceStatuses = []PerformanceStatus{Done, Swapped, Dropped, Added}

// Reason says why a performance deviates from its slot. Extensible (UX §9).
type Reason string

// The deviation reasons.
const (
	EquipmentBusy        Reason = "equipment_busy"
	EquipmentUnavailable Reason = "equipment_unavailable"
	Time                 Reason = "time"
	Pain                 Reason = "pain"
	Preference           Reason = "preference"
	Fatigue              Reason = "fatigue"
	Other                Reason = "other"
)

// Reasons lists every Reason, in the order schemas show them.
var Reasons = []Reason{EquipmentBusy, EquipmentUnavailable, Time, Pain, Preference, Fatigue, Other}

// Side is the side a set was done on: left or right for a unilateral
// movement, none otherwise.
type Side string

// The sides.
const (
	Left  Side = "left"
	Right Side = "right"
	None  Side = "none"
)

// Sides lists every Side, in the order schemas show them.
var Sides = []Side{Left, Right, None}

// SetIn is one set as a recap gives it.
type SetIn struct {
	Side         Side         `json:"side,omitzero" jsonschema:"left or right for a unilateral movement (required there); none or omitted otherwise"`
	Value        float64      `json:"value" jsonschema:"reps or seconds actually done: whole reps 0–1000, or seconds 0–43,200 (12 hours)"`
	Unit         MeasureUnit  `json:"unit,omitzero" jsonschema:"what value counts; defaults to the movement's rep_unit and must equal it"`
	Load         *float64     `json:"load,omitzero" jsonschema:"external load: the weight the working limb or limbs move (one dumbbell or kettlebell when each arm moves its own, as in a press or curl; every dumbbell or kettlebell together when the legs or hips move them, as in a lunge, squat or RDL; a barbell with its bar and plates; a plate-loaded machine's plates); omitted or null when not recorded, 0 unloaded, negative assisted"`
	LoadUnit     LoadUnit     `json:"load_unit,omitzero" jsonschema:"the load's unit; defaults to the profile's units; only with a load"`
	Distance     *float64     `json:"distance,omitzero" jsonschema:"how far the set went, in distance_unit: 0 or more, at most 1,000 km (1,000,000 m or 620 mi); stored as given, whatever the set counts; omitted or null when not recorded"`
	DistanceUnit DistanceUnit `json:"distance_unit,omitzero" jsonschema:"the distance's unit, which has no default: required with a distance, and only with one"`
	Notes        string       `json:"notes,omitzero" jsonschema:"anything about this set, such as why its load is unknown"`
}

// SetOut is one set as stored and echoed.
type SetOut struct {
	Position     int           `json:"position" jsonschema:"the set's place in the performance, from 1"`
	Side         Side          `json:"side" jsonschema:"left or right for a unilateral movement, none otherwise"`
	Value        float64       `json:"value" jsonschema:"reps or seconds actually done"`
	Unit         MeasureUnit   `json:"unit" jsonschema:"what value counts"`
	Load         *float64      `json:"load" jsonschema:"external load: the weight the working limb or limbs move (one dumbbell or kettlebell when each arm moves its own, as in a press or curl; every dumbbell or kettlebell together when the legs or hips move them, as in a lunge, squat or RDL; a barbell with its bar and plates; a plate-loaded machine's plates); null when not recorded, 0 unloaded, negative assisted"`
	LoadUnit     *LoadUnit     `json:"load_unit" jsonschema:"the load's unit; null when there is no load"`
	Distance     *float64      `json:"distance" jsonschema:"how far the set went, in distance_unit, as it was given; null when not recorded"`
	DistanceUnit *DistanceUnit `json:"distance_unit" jsonschema:"the distance's unit; null when there is no distance"`
	Notes        *string       `json:"notes" jsonschema:"the set's note; null when none"`
}

// PerformanceIn is one movement done, swapped, dropped or added in a recap.
type PerformanceIn struct {
	Slot     int               `json:"slot,omitzero" jsonschema:"the slot's position in the session, from 1; required unless added, absent when added"`
	Status   PerformanceStatus `json:"status,omitzero" jsonschema:"done as prescribed, swapped for another movement, dropped, or added with no slot; required against a session; in a one-off workout, omitted means added"`
	Movement *MovementRef      `json:"movement,omitzero" jsonschema:"the movement performed: optional when done (it is the slot's), required when swapped or added, absent when dropped"`
	Reason   Reason            `json:"reason,omitzero" jsonschema:"why it was swapped, dropped or added, as the user gave it; optional; absent when done"`
	Notes    string            `json:"notes,omitzero" jsonschema:"anything about this performance"`
	Sets     []SetIn           `json:"sets,omitzero" jsonschema:"the work sets in order, warm-ups excluded; none when dropped; omitted or empty for work that was done without its numbers recorded"`
}

// PerformanceOut is one performance as stored and echoed.
type PerformanceOut struct {
	ID         string            `json:"id,omitzero" jsonschema:"the performance's id; absent in a preview"`
	Position   int               `json:"position" jsonschema:"the performance's place in the workout, from 1"`
	Slot       *int              `json:"slot" jsonschema:"the slot's position in the session; null when added"`
	Status     PerformanceStatus `json:"status" jsonschema:"done, swapped, dropped or added"`
	Movement   *MovementBrief    `json:"movement" jsonschema:"the movement performed; null when dropped"`
	Prescribed *MovementBrief    `json:"prescribed" jsonschema:"the slot's movement when this was recorded; null when added"`
	Reason     *Reason           `json:"reason" jsonschema:"why it deviates; null when done or when none was given"`
	Notes      *string           `json:"notes" jsonschema:"the performance's note; null when none"`
	Sets       []SetOut          `json:"sets" jsonschema:"the sets in order; empty when dropped, or when the work was done and its numbers weren't recorded"`
}

// BodyweightIn is a bodyweight reading given with a recap.
type BodyweightIn struct {
	Value float64  `json:"value" jsonschema:"the user's bodyweight, more than 0"`
	Unit  LoadUnit `json:"unit,omitzero" jsonschema:"defaults to the profile's units"`
}

// Bodyweight is a stored bodyweight reading.
type Bodyweight struct {
	Value float64  `json:"value" jsonschema:"the user's bodyweight"`
	Unit  LoadUnit `json:"unit" jsonschema:"its unit"`
}

// WorkoutIn is a recap: what the user did against one session (design §7.3).
type WorkoutIn struct {
	Session      *SessionRef     `json:"session,omitzero" jsonschema:"the session of the active program this workout answers, by ordinal or by week and day; omit for a one-off workout that answers no session"`
	PerformedOn  string          `json:"performed_on,omitzero" jsonschema:"the local date it was done, YYYY-MM-DD; defaults to today in the profile's timezone (in update_workout, to the workout's own date); never in the future"`
	Gym          string          `json:"gym" jsonschema:"wherever the workout was done, in the user's words: a gym, a road, a park, home"`
	Notes        string          `json:"notes,omitzero" jsonschema:"anything about the workout as a whole"`
	Bodyweight   *BodyweightIn   `json:"bodyweight,omitzero" jsonschema:"the user's bodyweight, if they mentioned it"`
	Performances []PerformanceIn `json:"performances" jsonschema:"one per slot of the session, in any order, plus any added work"`
	ProgramID    string          `json:"program_id,omitzero" jsonschema:"the program the session belongs to (prg_…), as a preview's record.program_id shows it: the active program, or in update_workout the workout's own; a recap naming another is refused; absent for a one-off"`
}

// WorkoutOut is a workout as stored and echoed (design §7.3).
type WorkoutOut struct {
	ID           string           `json:"id,omitzero" jsonschema:"the workout's id; absent in a preview"`
	ProgramID    *string          `json:"program_id" jsonschema:"the program the session belongs to; null for a one-off workout"`
	Session      *SessionOut      `json:"session" jsonschema:"the session this workout answers; null for a one-off workout"`
	PerformedOn  string           `json:"performed_on" jsonschema:"the local date it was done"`
	Gym          string           `json:"gym" jsonschema:"wherever the workout was done, in the user's words: a gym, a road, a park, home"`
	Notes        *string          `json:"notes" jsonschema:"the workout's note; null when none"`
	Bodyweight   *Bodyweight      `json:"bodyweight" jsonschema:"the bodyweight recorded with it; null when none"`
	Performances []PerformanceOut `json:"performances" jsonschema:"what was done, in the order given"`
	CreatedAt    string           `json:"created_at,omitzero" jsonschema:"when it was first recorded, UTC RFC 3339; absent in a preview"`
	UpdatedAt    string           `json:"updated_at,omitzero" jsonschema:"when it last changed, UTC RFC 3339; update_workout and delete_workout take it as expected_updated_at; absent in a preview of record_workout or update_workout, which stores a new version"`
}

// MovementName names one of the user's movements in a past performance.
type MovementName struct {
	ID   string `json:"id" jsonschema:"the movement's id"`
	Name string `json:"name" jsonschema:"the movement's name"`
}

// PastPerformance is one earlier performance of a movement, as the session
// read and progression return it (design §7.3): its sets per side, the
// date and gym it was done at, the session it answered and, for a swap,
// what it replaced and why (decision 0031).
type PastPerformance struct {
	WorkoutID   string            `json:"workout_id" jsonschema:"the workout it belongs to"`
	PerformedOn string            `json:"performed_on" jsonschema:"the local date it was done"`
	Gym         string            `json:"gym" jsonschema:"wherever the workout was done, in the user's words: a gym, a road, a park, home; machine loads differ between gyms"`
	ProgramID   *string           `json:"program_id" jsonschema:"the program of the session the workout answered; null for a one-off workout"`
	Session     *SessionOut       `json:"session" jsonschema:"the session the workout answered; null for a one-off workout"`
	Status      PerformanceStatus `json:"status" jsonschema:"done as prescribed, swapped in for another slot's movement, or added"`
	Movement    MovementName      `json:"movement" jsonschema:"the movement performed"`
	Prescribed  *MovementName     `json:"prescribed" jsonschema:"the slot's movement it was done in place of, when swapped; null otherwise"`
	Reason      *Reason           `json:"reason" jsonschema:"why it was swapped or added; null when done as prescribed or when none was given"`
	Sets        []SetOut          `json:"sets" jsonschema:"the sets in order, each with its side; empty when the work was done and its numbers weren't recorded"`
	Notes       *string           `json:"notes" jsonschema:"the performance's note; null when none"`
}

// BodyweightEntry is a stored bodyweight reading with the date it was measured.
type BodyweightEntry struct {
	Value      float64  `json:"value" jsonschema:"the user's bodyweight"`
	Unit       LoadUnit `json:"unit" jsonschema:"its unit"`
	MeasuredOn string   `json:"measured_on" jsonschema:"the local date it was measured"`
}
