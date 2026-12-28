package training

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // profile timezones resolve the same on every host
	"unicode/utf8"
)

// Limits on a recap's free text, in characters.
const (
	MaxGym  = 200
	MaxNote = 2000
)

// Limits on a recap's size (design §5.5).
const (
	MaxPerformances = 50 // per workout
	MaxSets         = 50 // per performance
)

// Plausible values, per unit: outside them a recap warns but is stored
// (design §5.5 step 8). The lb bounds are the kg ones, rounded.
var (
	plausibleBodyweight = map[LoadUnit][2]float64{KG: {30, 300}, LB: {66, 660}}
	plausibleLoad       = map[LoadUnit]float64{KG: 500, LB: 1100}
)

// assisting is the library equipment that lets a movement take an assisted
// (negative) load: one linked to an entry with none of it warns (decision 0049).
var assisting = []Equipment{"bodyweight", "band", "machine", "pull_up_bar", "dip_station", "trx"}

// assistable is true when the library entry's equipment can assist it.
func assistable(e LibraryMovement) bool {
	return slices.ContainsFunc(e.Equipment, func(q Equipment) bool { return slices.Contains(assisting, q) })
}

// overHeaviest is how many times a movement's heaviest recorded load a new
// load may be before it warns (decision 0049).
const overHeaviest = 3

// kgPerLB converts pounds to kilograms.
const kgPerLB = 0.45359237

// Load is an external load in its unit.
type Load struct {
	Value float64
	Unit  LoadUnit
}

func (l Load) kg() float64 {
	if l.Unit == LB {
		return l.Value * kgPerLB
	}
	return l.Value
}

// Bounds on a set's value (design §5.5). MaxSeconds is the ceiling a
// prescription has too, programdoc.MaxSeconds: a test in mcpserver holds them
// equal.
const (
	MaxReps    = 1000
	MaxSeconds = 43_200 // 12 hours
)

// maxDistance is the longest distance a set may have, in each unit: 1,000 km,
// the mile bound rounded (design §5.5).
var maxDistance = map[DistanceUnit]float64{Metres: 1_000_000, Kilometres: 1000, Miles: 620}

// Slot is a prescribed movement in a session, with the user's movement it
// points at.
type Slot struct {
	Position     int
	DocumentName string
	Prescription Prescription
	Movement     Movement
}

// WorkoutRef is a stored workout as a recap needs to know it: the session it
// answers and the date it was done.
type WorkoutRef struct {
	ID          string
	Ordinal     int
	PerformedOn string
	MovementIDs []string // the movements it performed; loaded for one-offs only, for the duplicate warning
}

// ProgramSnapshot is a program as a recap needs it: its sessions with their
// states, every slot, and the user's workouts against it.
type ProgramSnapshot struct {
	ActiveProgram
	Active    bool           // it is the user's active program
	CreatedAt string         // when it was imported, UTC RFC 3339
	Slots     map[int][]Slot // by session ordinal, in position order
	Workouts  []WorkoutRef   // the user's workouts against this program
}

// Recap is everything a workout is normalised from (design §5.5).
type Recap struct {
	In        WorkoutIn
	Program   *ProgramSnapshot // the active program (or, for an update, the workout's own); nil when there is none, and may be nil for a one-off, which needs none
	Movements Movements
	Profile   Profile
	Replacing *StoredWorkout // update_workout: the stored workout this recap replaces, with its session; nil for a new one
	OneOffs   []WorkoutRef   // the user's one-off workouts, for a one-off's duplicate warning
}

// StoredWorkout is a workout as stored: what a plan will store (no ids yet)
// or what was loaded. Out shapes it for outputs.
type StoredWorkout struct {
	ID           string // "" until stored
	ProgramID    string // "" for a one-off, which answers no session
	Session      *SessionOut
	PerformedOn  string
	Gym          string
	Notes        string // "" when none
	Bodyweight   *Bodyweight
	Performances []StoredPerformance // in position order
	CreatedAt    string              // "" until stored
	UpdatedAt    string              // "" until stored
}

// StoredPerformance is one performance as stored.
type StoredPerformance struct {
	ID         string // "" until stored
	Slot       int    // 0 when added
	Status     PerformanceStatus
	Movement   *Movement // performed; nil when dropped; a planned movement has no ID
	Prescribed *Movement // the slot's movement; nil when added
	Reason     Reason    // "" when done, or when none was given
	Notes      string    // "" when none
	Sets       []SetOut  // none when dropped, or when the work was done and its numbers weren't recorded
}

// Out is the workout as outputs return it.
func (w StoredWorkout) Out(lib *Library) WorkoutOut {
	o := WorkoutOut{ID: w.ID, Session: w.Session, PerformedOn: w.PerformedOn, Gym: w.Gym, Notes: optional(w.Notes),
		Bodyweight: w.Bodyweight, Performances: []PerformanceOut{}, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt}
	if w.ProgramID != "" {
		o.ProgramID = new(w.ProgramID)
	}
	for i, p := range w.Performances {
		po := PerformanceOut{ID: p.ID, Position: i + 1, Status: p.Status, Notes: optional(p.Notes), Sets: nonNil(p.Sets)}
		if p.Slot != 0 {
			po.Slot = new(p.Slot)
		}
		if p.Movement != nil {
			po.Movement = new(p.Movement.Brief(lib))
		}
		if p.Prescribed != nil {
			po.Prescribed = new(p.Prescribed.Brief(lib))
		}
		if p.Reason != "" {
			po.Reason = new(p.Reason)
		}
		o.Performances = append(o.Performances, po)
	}
	return o
}

// CheckUnchanged checks that w is still the version a correction or a delete
// (what) was made from (decision 0048). expected is the updated_at the agent
// read it with, in any offset; "" checks nothing. A workout changed since,
// on another device or by another correction, is a conflict, so the write
// can't overwrite or remove what the user hasn't seen.
func CheckUnchanged(w StoredWorkout, expected, what string) *Error {
	if expected == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, expected)
	if err != nil {
		return Invalid("expected_updated_at", fmt.Sprintf("%s is not a time in the form 2026-10-24T18:00:00Z", quoteShort(expected))).
			WithHint("pass the workout's updated_at as get_workout returns it")
	}
	if at := Timestamp(t); at != w.UpdatedAt {
		return Conflict("expected_updated_at", fmt.Sprintf("%s was last changed at %s, not %s", w.ID, w.UpdatedAt, at)).
			WithHint("get_workout shows it now; preview the " + what + " again")
	}
	return nil
}

// WorkoutPlan is a normalised recap: what the preview shows and everything
// the commit writes.
type WorkoutPlan struct {
	Workout  StoredWorkout    // what will be stored, without ids
	Create   []Movement       // planned movements, created in this order
	Targets  []MovementTarget // per performance, the performed movement; {New: -1} with no ID when dropped
	Effects  []string
	Warnings []string
	Position Position // the program's position afterwards; zero when the recap had no program
}

// Today is the current local date in timezone (design §5.7). An unknown
// timezone counts as UTC; update_profile never stores one.
func Today(now time.Time, timezone string) string {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	return now.In(loc).Format(time.DateOnly)
}

// PlanWorkout normalises a recap (design §5.5) against the user's program,
// movements and profile, at now. It is used by the preview and, again inside
// the write transaction, by the commit. Error fields are the tool's input
// paths, such as "performances[2].sets[0].side". A correction has rules of its
// own (correction.go). The steps both share take plain values, such as a date
// to keep or a workout to leave out, and don't ask which they are planning.
func PlanWorkout(r Recap, lib *Library, now time.Time) (WorkoutPlan, *Error) {
	if r.Replacing != nil {
		return planCorrection(r, *r.Replacing, lib, now)
	}
	return planNewWorkout(r, lib, now)
}

// planNewWorkout plans a workout that isn't stored yet: against a session of
// the active program, or a one-off.
func planNewWorkout(r Recap, lib *Library, now time.Time) (WorkoutPlan, *Error) {
	if err := r.checkProgram(); err != nil {
		return WorkoutPlan{}, err
	}
	// A program that isn't the active one was replaced since the recap was
	// previewed, which is a conflict (decision 0047).
	if id := r.In.ProgramID; id != "" && id != r.Program.ID {
		return WorkoutPlan{}, Conflict("program_id", fmt.Sprintf("the active program is now %q (%s), not %s", r.Program.Title, r.Program.ID, id)).
			WithHint("preview again")
	}
	a, err := r.answers()
	if err != nil {
		return WorkoutPlan{}, err
	}
	d, err := r.draft(a, "", "for today", lib, now)
	if err != nil {
		return WorkoutPlan{}, err
	}

	w := d.workout
	before := r.activeProgram()
	after := before.recorded(a.session.Ordinal, w.PerformedOn, Timestamp(now), nil)
	at := a.lands(before, after, plannedID)

	effects := []string{fmt.Sprintf("Records %s on %s at %s", a.label, w.PerformedOn, w.Gym)}
	if !a.oneOff {
		effects = append(effects, a.completes(before, at))
	}
	effects = append(effects, d.effects...)
	effects = append(effects, creationEffects(d.create, r.Movements, lib)...)
	if w.Bodyweight != nil {
		effects = append(effects, recordsBodyweight(*w.Bodyweight))
	}
	return r.plan(d, effects, r.warnings(d, at, plannedID, "", now), after), nil
}

// answer is what a recap answers: a session of a program with its slots, or
// nothing (a one-off).
type answer struct {
	oneOff  bool
	session SessionState // the zero session for a one-off
	label   string       // how effects and warnings name it
	slots   []Slot
}

// checkProgram checks that a recap with a session has a program to find it
// in, and the form of the program_id it names, if it names one (decision
// 0047). A one-off answers no session, so it names none. Which program it may
// name is for the caller to check, before the session: another program may
// lack it.
func (r Recap) checkProgram() *Error {
	oneOff := r.In.Session == nil
	if !oneOff && r.Program == nil {
		return NoActiveProgram("to record a workout against").WithHint("omit session to record a one-off, or import a program first")
	}
	if r.In.ProgramID == "" {
		return nil
	}
	if err := CheckID(KindProgram, r.In.ProgramID); err != nil {
		return err.At("program_id").WithHint("pass the preview's record.program_id, or omit program_id")
	}
	if oneOff {
		return Invalid("program_id", "a one-off workout answers no session, so it has no program").
			WithHint("omit program_id, or give the session it answers")
	}
	return nil
}

// answers finds the session the recap answers (design §5.5 step 1). A recap
// with none is a one-off.
func (r Recap) answers() (answer, *Error) {
	if r.In.Session == nil {
		return answer{oneOff: true, label: "a one-off workout"}, nil
	}
	s, err := FindSession(r.Program.Sessions, *r.In.Session)
	if err != nil {
		return answer{}, err.Under("session")
	}
	return answer{session: s, label: SessionLabel(s.SessionOut), slots: r.Program.Slots[s.Ordinal]}, nil
}

// activeProgram is the recap's program; the zero program when it has none.
func (r Recap) activeProgram() ActiveProgram {
	if r.Program == nil {
		return ActiveProgram{}
	}
	return r.Program.ActiveProgram
}

// recapDraft is a recap's input, normalised: the workout to store, and what
// planning its performances found.
type recapDraft struct {
	answer   answer
	workout  StoredWorkout
	create   []Movement
	targets  []MovementTarget
	effects  []string // what the performances swap, drop and add
	warnings []string // what planning them warns of: unlikely loads, units that differ
}

// draft normalises everything the recap gives (design §5.5 steps 2 to 7).
// keep and leftOut are workoutDate's.
func (r Recap) draft(a answer, keep, leftOut string, lib *Library, now time.Time) (recapDraft, *Error) {
	performedOn, err := workoutDate(r.In.PerformedOn, keep, leftOut, r.Profile.Timezone, now)
	if err != nil {
		return recapDraft{}, err
	}
	gym, err := workoutGym(r.In.Gym)
	if err != nil {
		return recapDraft{}, err
	}
	// The workout's own note is checked before the performances.
	notes, err := note(r.In.Notes)
	if err != nil {
		return recapDraft{}, err.At("notes")
	}
	d, err := r.performances(a, lib)
	if err != nil {
		return recapDraft{}, err
	}
	bw, err := workoutBodyweight(r.In.Bodyweight, r.Profile.Units)
	if err != nil {
		return recapDraft{}, err
	}
	d.workout.PerformedOn, d.workout.Gym, d.workout.Notes, d.workout.Bodyweight = performedOn, gym, notes, bw
	if !a.oneOff {
		d.workout.ProgramID, d.workout.Session = r.Program.ID, new(a.session.SessionOut)
	}
	return d, nil
}

// workoutDate is the date a workout was done: the one given, or else keep,
// or else today in timezone. keep is a date already stored ("" for none):
// it is never the future, even when the profile's timezone has since moved
// west of where it was recorded. leftOut says what leaving the date out does.
func workoutDate(given, keep, leftOut, timezone string, now time.Time) (string, *Error) {
	today := Today(now, timezone)
	date := cmp.Or(given, keep, today)
	if d, err := time.Parse(time.DateOnly, date); err != nil || d.Format(time.DateOnly) != date {
		return "", Invalid("performed_on", fmt.Sprintf("%s is not a date in the form YYYY-MM-DD", quoteShort(date))).
			WithHint(fmt.Sprintf("write it as YYYY-MM-DD, such as today's %s, or leave it out %s", today, leftOut))
	}
	if date > today && date != keep {
		return "", Invalid("performed_on", fmt.Sprintf("%s is in the future: today is %s in %s", date, today, timezone)).
			WithHint(fmt.Sprintf("give the date it was done; if that is today where the user is, the profile's timezone (%s) is behind, "+
				"and update_profile sets it", timezone))
	}
	return date, nil
}

// workoutGym trims the gym, which is required, and checks its length.
func workoutGym(s string) (string, *Error) {
	gym := strings.TrimSpace(s)
	if gym == "" {
		return "", Invalid("gym", "the gym is required").WithHint("ask the user where they trained")
	}
	if n := utf8.RuneCountInString(gym); n > MaxGym {
		return "", Invalid("gym", fmt.Sprintf("the gym is %d characters; the limit is %d", n, MaxGym)).
			WithHint(fmt.Sprintf("shorten it to %d characters or fewer", MaxGym))
	}
	return gym, nil
}

// performances normalises the recap's performances and their sets (design
// §5.5 steps 4 and 5) and checks that every slot has one.
func (r Recap) performances(a answer, lib *Library) (recapDraft, *Error) {
	in := r.In.Performances
	if n := len(in); n > MaxPerformances {
		return recapDraft{}, Invalid("performances", fmt.Sprintf("the workout has %d performances; the limit is %d", n, MaxPerformances))
	}
	var refs []writeRef
	for _, pin := range in {
		if pin.Movement != nil {
			refs = append(refs, writeRef{ref: *pin.Movement})
		}
	}
	p := recapPlanner{ms: r.Movements, lib: lib, movements: planMovements(refs, r.Movements, lib),
		units: r.Profile.Units, slots: a.slots, oneOff: a.oneOff, seen: map[int]int{}}
	d := recapDraft{answer: a}
	for i, pin := range in {
		sp, target, err := p.performance(i, pin)
		if err != nil {
			return recapDraft{}, err.Under(fmt.Sprintf("performances[%d]", i))
		}
		d.workout.Performances = append(d.workout.Performances, sp)
		d.targets = append(d.targets, target)
	}
	var missing []string
	for _, sl := range a.slots {
		if _, ok := p.seen[sl.Position]; !ok {
			missing = append(missing, fmt.Sprintf("slot %d %s", sl.Position, sl.DocumentName))
		}
	}
	if len(missing) > 0 {
		what := "a slot"
		if len(missing) > 1 {
			what = strconv.Itoa(len(missing)) + " slots"
		}
		return recapDraft{}, Invalid("performances", fmt.Sprintf("%s has %s missing from the recap: %s", a.label, what, strings.Join(missing, ", "))).
			WithHint("give every slot a performance: done, swapped or dropped")
	}
	if len(in) == 0 { // a one-off: a session's recap names its slots above
		return recapDraft{}, Invalid("performances", "a workout needs at least one performance").
			WithHint("with nothing done, there is nothing to record")
	}
	d.create, d.effects, d.warnings = p.movements.create, p.effects, p.warnings
	return d, nil
}

// workoutBodyweight checks a bodyweight and fills its unit (design §5.5 step
// 6); nil when none is given.
func workoutBodyweight(b *BodyweightIn, units LoadUnit) (*Bodyweight, *Error) {
	if b == nil {
		return nil, nil
	}
	if b.Value <= 0 {
		return nil, Invalid("bodyweight.value", fmt.Sprintf("must be more than 0, not %s", number(b.Value)))
	}
	unit := cmp.Or(b.Unit, units, KG)
	if !slices.Contains(LoadUnits, unit) {
		return nil, Invalid("bodyweight.unit", fmt.Sprintf("%q is not kg or lb", unit))
	}
	return &Bodyweight{Value: b.Value, Unit: unit}, nil
}

// lands is where the workout falls in its program: its session's status just
// before it and, in a rotation, the pass, which a backdated workout may make
// an earlier one. before is the program without the workout, after the
// program with it, and id its id in after's events. A one-off lands nowhere.
func (a answer) lands(before, after ActiveProgram, id string) landing {
	switch {
	case a.oneOff:
		return landing{}
	case after.Repeats:
		_, at := after.walk(id)
		return at
	}
	return landing{status: before.Status(a.session.Ordinal)}
}

// completes is the effect of a workout that lands at at on its session. One
// that lands in another pass than the rotation is in, in stored, says which.
func (a answer) completes(stored ActiveProgram, at landing) string {
	done := a.label
	if stored.Repeats && at.pass != stored.current().number {
		done = fmt.Sprintf("%s in pass %d", a.label, at.pass)
	}
	if at.status == StatusCompleted {
		return "Repeats " + done
	}
	return "Completes " + done
}

// warnings are the draft's (design §5.5 step 8), for a workout that lands at
// at. id is the workout's own, which is no duplicate of itself; keep is a date
// already stored ("" for none), which is never unlikely.
func (r Recap) warnings(d recapDraft, at landing, id, keep string, now time.Time) []string {
	var out []string
	if s := d.answer.statusWarning(at); s != "" {
		out = append(out, s)
	}
	if s := r.duplicateWarning(d, id); s != "" {
		out = append(out, s)
	}
	if s := r.dateWarning(d, keep, now); s != "" {
		out = append(out, s)
	}
	out = append(out, d.warnings...)
	if bw := d.workout.Bodyweight; bw != nil {
		if b := plausibleBodyweight[bw.Unit]; bw.Value < b[0] || bw.Value > b[1] {
			out = append(out, fmt.Sprintf("bodyweight %s %s is outside %s–%s %s; the value or its unit may be a mistake",
				number(bw.Value), bw.Unit, number(b[0]), number(b[1]), bw.Unit))
		}
	}
	return out
}

// statusWarning warns when the session was already done, skipped or before
// the resume point; "" when it wasn't.
func (a answer) statusWarning(at landing) string {
	rotation := at.pass > 0
	switch {
	case at.status == StatusCompleted && rotation:
		return fmt.Sprintf("%s is already done in pass %d, so this one is a repeat", a.label, at.pass)
	case at.status == StatusCompleted:
		return a.label + " already has a workout, so this one is a repeat"
	case at.status == StatusSkipped && rotation:
		return fmt.Sprintf("%s is skipped in pass %d; the workout is recorded against it all the same and the skip stays", a.label, at.pass)
	case at.status == StatusSkipped:
		return a.label + " is marked skipped; the workout is recorded against it all the same and the skip stays"
	case at.status == StatusBeforeResume:
		return a.label + " is before the resume point, so it already counted as complete; this workout is a repeat"
	}
	return ""
}

// duplicateWarning warns when another workout than id, on the same date,
// answers the same session. A one-off is a possible duplicate only of one it
// shares a movement with: two one-offs of different lifts on a day are just a
// day.
func (r Recap) duplicateWarning(d recapDraft, id string) string {
	var (
		others    []WorkoutRef
		alike     func(WorkoutRef) bool
		one, many string
		date      = d.workout.PerformedOn
	)
	if d.answer.oneOff {
		mine := d.workout.MovementIDs()
		others, one, many = r.OneOffs, "a one-off workout", "one-off workouts"
		alike = func(w WorkoutRef) bool {
			return slices.ContainsFunc(w.MovementIDs, func(id string) bool { return slices.Contains(mine, id) })
		}
	} else {
		others, one, many = r.Program.Workouts, "a workout for "+d.answer.label, "workouts for "+d.answer.label
		alike = func(w WorkoutRef) bool { return w.Ordinal == d.answer.session.Ordinal }
	}
	var same []string
	for _, w := range others {
		if w.PerformedOn == date && w.ID != id && alike(w) {
			same = append(same, w.ID)
		}
	}
	switch len(same) {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("there is already %s on %s (%s); this may be a duplicate", one, date, same[0])
	}
	return fmt.Sprintf("there are already %d %s on %s (the latest %s); this may be a duplicate", len(same), many, date, same[len(same)-1])
}

// dateWarning warns about an unlikely date (decisions 0044, 0049): over a
// year ago, or before the session's program was imported. keep never is.
func (r Recap) dateWarning(d recapDraft, keep string, now time.Time) string {
	date, timezone := d.workout.PerformedOn, r.Profile.Timezone
	imported := "" // the local date the session's program was imported
	if !d.answer.oneOff {
		imported = r.Program.importedOn(timezone)
	}
	switch {
	case date == keep:
	case date < Today(now.AddDate(-1, 0, 0), timezone):
		return fmt.Sprintf("the workout is dated %s, more than a year before today (%s); the date may be a mistake", date, Today(now, timezone))
	case date < imported:
		return fmt.Sprintf("the workout is dated %s, before this program was added to Hewn on %s", date, imported)
	}
	return ""
}

// creationEffects says which movements the write creates.
func creationEffects(create []Movement, ms Movements, lib *Library) []string {
	var out []string
	for _, m := range create {
		if m.LibraryID != "" {
			out = append(out, fmt.Sprintf("Creates movement %s (linked to library %s)", m.Name, m.LibraryID)+familyNote(m, ms, lib))
		} else {
			out = append(out, fmt.Sprintf("Creates movement %s (unlinked)", m.Name))
		}
	}
	return out
}

// recordsBodyweight is the effect of a bodyweight where there was none.
func recordsBodyweight(b Bodyweight) string {
	return fmt.Sprintf("Records bodyweight %s %s", number(b.Value), b.Unit)
}

// plan is the finished plan: the draft with its effects and warnings, and
// the position in after, the program with the workout in it. A one-off
// leaves the position as it was.
func (r Recap) plan(d recapDraft, effects, warnings []string, after ActiveProgram) WorkoutPlan {
	p := WorkoutPlan{Workout: d.workout, Create: d.create, Targets: d.targets, Effects: effects, Warnings: warnings}
	if r.Program == nil {
		return p
	}
	p.Position = after.Position()
	if !d.answer.oneOff && r.Program.Active {
		p.Effects = append(p.Effects, nextEffect(r.Program.Position(), p.Position)...)
	}
	return p
}

// importedOn is the local date in timezone the program was imported; "" when unknown.
func (p *ProgramSnapshot) importedOn(timezone string) string {
	t, err := time.Parse(time.RFC3339, p.CreatedAt)
	if err != nil {
		return ""
	}
	return Today(t, timezone)
}

// MovementIDs lists, once each and in order, the stored movements w's
// performances did: not a dropped slot, and not one the write creates.
func (w StoredWorkout) MovementIDs() []string {
	var ids []string
	for _, p := range w.Performances {
		if p.Movement != nil && p.Movement.ID != "" && !slices.Contains(ids, p.Movement.ID) {
			ids = append(ids, p.Movement.ID)
		}
	}
	return ids
}

// OverHeaviest warns about each performance of w with a load over 3× its
// movement's heaviest recorded load, compared in kg (decision 0049).
// heaviest holds, by movement id, the heaviest load above 0 recorded in each
// unit, leaving out the workout a correction replaces. It is a step after
// PlanWorkout because which movements a recap does is known only once it is
// planned. A load already over the plausible limit has warned for that.
func OverHeaviest(w StoredWorkout, heaviest map[string][]Load) []string {
	var out []string
	for _, p := range w.Performances {
		if p.Movement == nil || p.Movement.ID == "" {
			continue
		}
		var best Load
		for _, l := range heaviest[p.Movement.ID] {
			if l.kg() > best.kg() {
				best = l
			}
		}
		if best.Value <= 0 {
			continue
		}
		for _, s := range p.Sets {
			if s.Load == nil || *s.Load <= 0 {
				continue
			}
			l := Load{Value: *s.Load, Unit: *s.LoadUnit}
			if l.Value <= plausibleLoad[l.Unit] && l.kg() > overHeaviest*best.kg() {
				out = append(out, fmt.Sprintf("%s has a load of %s %s, over %d× your heaviest recorded (%s %s); check the unit",
					p.Movement.Name, number(l.Value), l.Unit, overHeaviest, number(best.Value), best.Unit))
				break
			}
		}
	}
	return out
}

// DeletePlan is a planned delete_workout: what it does, and the program's
// position afterwards.
type DeletePlan struct {
	Effects  []string
	Position Position
}

// PlanDelete decides the effects of deleting w (design §5.5): its
// performances, sets and bodyweight go with it, and the session it answered
// becomes incomplete again if nothing else completes it. program is the
// workout's program, or nil when it has none.
func PlanDelete(w StoredWorkout, program *ProgramSnapshot) DeletePlan {
	var p DeletePlan
	if w.Session != nil {
		p.Effects = append(p.Effects, fmt.Sprintf("Deletes workout %s: %s on %s at %s", w.ID, SessionLabel(*w.Session), w.PerformedOn, w.Gym))
	} else {
		p.Effects = append(p.Effects, fmt.Sprintf("Deletes workout %s on %s at %s", w.ID, w.PerformedOn, w.Gym))
	}
	if b := w.Bodyweight; b != nil {
		p.Effects = append(p.Effects, fmt.Sprintf("Deletes the bodyweight recorded with it (%s %s)", number(b.Value), b.Unit))
	}
	if program == nil || w.Session == nil {
		return p
	}
	after := program.recorded(0, "", "", &w)
	if o := w.Session.Ordinal; becomesIncomplete(program.ActiveProgram, after, o) {
		p.Effects = append(p.Effects, SessionLabel(*w.Session)+" becomes incomplete again")
	}
	p.Position = after.Position()
	if program.Active {
		p.Effects = append(p.Effects, nextEffect(program.Position(), p.Position)...)
	}
	return p
}

// recorded is the program after a workout against ordinal, done on date and
// first recorded at createdAt, replaces the stored workout replacing (nil
// for a new workout). Ordinal 0 records nothing: the program without
// replacing.
func (a ActiveProgram) recorded(ordinal int, date, createdAt string, replacing *StoredWorkout) ActiveProgram {
	a.Sessions = slices.Clone(a.Sessions)
	for i := range a.Sessions {
		if a.Sessions[i].Ordinal == ordinal {
			a.Sessions[i].Workouts++
		}
		if replacing != nil && replacing.Session != nil && a.Sessions[i].Ordinal == replacing.Session.Ordinal {
			a.Sessions[i].Workouts--
		}
	}
	if !a.Repeats {
		return a
	}
	id := plannedID
	var events []RotationEvent
	for _, e := range a.Events {
		if replacing == nil || e.Skip || e.ID != replacing.ID {
			events = append(events, e)
		}
	}
	if replacing != nil {
		id, createdAt = replacing.ID, replacing.CreatedAt
	}
	if ordinal != 0 {
		events = append(events, RotationEvent{Ordinal: ordinal, Date: date, CreatedAt: createdAt, ID: id})
	}
	a.Events = events
	return a
}

// becomesIncomplete is true when session ordinal was done in before's
// current pass and isn't in after's, the same pass: a rotation that moves to
// another pass hasn't undone the session, it has changed passes.
func becomesIncomplete(before, after ActiveProgram, ordinal int) bool {
	return before.current().number == after.current().number &&
		before.Status(ordinal) != StatusPending && after.Status(ordinal) == StatusPending
}

// nextEffect says how the next session changes, if it does, and in a
// rotation whether the pass does.
func nextEffect(before, after Position) []string {
	switch {
	case before.Pass != nil && after.Pass != nil && *after.Pass > *before.Pass:
		return []string{fmt.Sprintf("Starts pass %d: next session becomes %s", *after.Pass, SessionLabel(*after.Next))}
	case before.Pass != nil && after.Pass != nil && *after.Pass < *before.Pass:
		return []string{fmt.Sprintf("Returns to pass %d: next session becomes %s", *after.Pass, SessionLabel(*after.Next))}
	case after.Next == nil && before.Next == nil:
		return nil
	case after.Next == nil:
		return []string{"The program becomes complete"}
	case before.Next == nil || before.Next.Ordinal != after.Next.Ordinal:
		return []string{"Next session becomes " + SessionLabel(*after.Next)}
	}
	return nil
}

// recapPlanner normalises a recap's performances in order.
type recapPlanner struct {
	ms        Movements
	lib       *Library
	movements *plannedMovements // what the recap's references mean
	units     LoadUnit
	slots     []Slot
	oneOff    bool        // the recap answers no session
	seen      map[int]int // slot position → performance index
	effects   []string
	warnings  []string
}

// performance normalises one performance. Error fields are relative to it.
func (p *recapPlanner) performance(i int, in PerformanceIn) (StoredPerformance, MovementTarget, *Error) {
	none := MovementTarget{New: -1}
	if in.Status == "" { // a one-off's work is all added, so it may leave its status out (decision 0065)
		if !p.oneOff {
			return StoredPerformance{}, none, Invalid("status", "a performance against a session needs its status").
				WithHint("give done, swapped or dropped for a slot's work, or added for work with no slot")
		}
		in.Status = Added
	}
	if p.oneOff && (in.Status == Done || in.Status == Swapped || in.Status == Dropped) {
		return StoredPerformance{}, none, Invalid("status", "a one-off workout has no slots, so every performance is added").
			WithHint("give a session to record against its slots, or record the work as added")
	}
	var slot *Slot
	switch in.Status {
	case Done, Swapped, Dropped:
		if in.Slot == 0 {
			return StoredPerformance{}, none, Invalid("slot", fmt.Sprintf("%s performance needs the slot it answers", article(in.Status))).
				WithHint("give slot: the slot's position in the session")
		}
		if in.Slot < 1 || in.Slot > len(p.slots) {
			return StoredPerformance{}, none, Invalid("slot", fmt.Sprintf("there is no slot %d: the session has slots 1–%d", in.Slot, len(p.slots))).
				WithHint("give the slot's position as get_next_session lists it; an added performance has no slot")
		}
		if j, dup := p.seen[in.Slot]; dup {
			return StoredPerformance{}, none, Invalid("slot", fmt.Sprintf("slot %d already has a performance (performances[%d])", in.Slot, j)).
				WithHint("give each slot one performance; extra work is an added performance")
		}
		p.seen[in.Slot] = i
		slot = &p.slots[in.Slot-1]
	case Added:
		if in.Slot != 0 {
			return StoredPerformance{}, none, Invalid("slot", "an added performance has no slot").
				WithHint("omit slot, or use done or swapped for a slot's work")
		}
	default:
		return StoredPerformance{}, none, Invalid("status", fmt.Sprintf("%q is not done, swapped, dropped or added", in.Status))
	}

	switch {
	case in.Reason == "": // never required: the user may not have said (decision 0073)
	case in.Status == Done:
		return StoredPerformance{}, none, Invalid("reason", "a done performance has no reason").
			WithHint("omit reason, or use swapped if a different movement was done")
	case !slices.Contains(Reasons, in.Reason):
		return StoredPerformance{}, none, Invalid("reason", fmt.Sprintf("%q is not a reason: use %s", in.Reason, reasonList())).
			WithHint("use other, with the details in notes")
	}

	out := StoredPerformance{Slot: in.Slot, Status: in.Status, Reason: in.Reason}
	if slot != nil {
		out.Prescribed = new(slot.Movement)
	}
	target := none
	switch in.Status {
	case Dropped:
		if in.Movement != nil {
			return StoredPerformance{}, none, Invalid("movement", "a dropped performance has no movement").
				WithHint("use swapped if another movement was done instead")
		}
	case Done:
		target = MovementTarget{ID: slot.Movement.ID, New: -1}
		out.Movement = new(slot.Movement)
		if in.Movement != nil {
			m, t, err := p.resolve(*in.Movement)
			if err != nil {
				return StoredPerformance{}, none, err
			}
			if t != target {
				return StoredPerformance{}, none, Invalid("movement", fmt.Sprintf("%s is not slot %d's movement (%s)", m.Name, slot.Position, slot.Movement.Name)).
					WithHint("use swapped when a different movement was done")
			}
		}
	case Swapped, Added:
		if in.Movement == nil {
			if in.Status == Swapped {
				return StoredPerformance{}, none, Invalid("movement", "a swapped performance needs the movement done instead")
			}
			return StoredPerformance{}, none, Invalid("movement", "an added performance needs its movement")
		}
		m, t, err := p.resolve(*in.Movement)
		if err != nil {
			return StoredPerformance{}, none, err
		}
		if in.Status == Swapped && t.New < 0 && t.ID == slot.Movement.ID {
			return StoredPerformance{}, none, Invalid("movement", fmt.Sprintf("%s is slot %d's own movement", m.Name, slot.Position)).
				WithHint("use done when the slot's movement was done")
		}
		target = t
		out.Movement = new(m)
	}

	notes, err := note(in.Notes)
	if err != nil {
		return StoredPerformance{}, none, err.At("notes")
	}
	out.Notes = notes

	if in.Status == Dropped {
		if len(in.Sets) > 0 {
			return StoredPerformance{}, none, Invalid("sets", "a dropped performance has no sets").
				WithHint("use done or swapped if any of it was done")
		}
	} else {
		if n := len(in.Sets); n > MaxSets {
			return StoredPerformance{}, none, Invalid("sets", fmt.Sprintf("the performance has %d sets; the limit is %d", n, MaxSets))
		}
		var otherUnit, heavy LoadUnit // the unit of the first set in another unit, and of the first heavy set
		assisted := false
		for j, sin := range in.Sets {
			so, err := normaliseSet(sin, *out.Movement, p.units)
			if err != nil {
				return StoredPerformance{}, none, err.Under(fmt.Sprintf("sets[%d]", j))
			}
			so.Position = j + 1
			out.Sets = append(out.Sets, so)
			if so.LoadUnit != nil && *so.LoadUnit != p.units && otherUnit == "" {
				otherUnit = *so.LoadUnit
			}
			if so.Load != nil && *so.Load > plausibleLoad[*so.LoadUnit] && heavy == "" {
				heavy = *so.LoadUnit
			}
			assisted = assisted || so.Load != nil && *so.Load < 0
		}
		if otherUnit != "" {
			p.warnings = append(p.warnings, fmt.Sprintf("%s has loads in %s, but the profile's units are %s", out.Movement.Name, otherUnit, p.units))
		}
		if heavy != "" {
			p.warnings = append(p.warnings, fmt.Sprintf("%s has a load over %s %s; the value or its unit may be a mistake", out.Movement.Name, number(plausibleLoad[heavy]), heavy))
		}
		if e, linked := p.lib.ByID(out.Movement.LibraryID); assisted && linked && !assistable(e) {
			p.warnings = append(p.warnings, out.Movement.Name+" has an assisted (negative) load, but it isn't a bodyweight or machine movement")
		}
	}

	switch in.Status {
	case Swapped:
		p.effects = append(p.effects, noting(reasoned(fmt.Sprintf("Swaps slot %d %s for %s", slot.Position, slot.DocumentName, out.Movement.Name), in.Reason), out))
		if out.Movement.RepUnit != slot.Prescription.Unit {
			p.warnings = append(p.warnings, fmt.Sprintf("slot %d %s prescribes %s, but %s counts %s",
				slot.Position, slot.DocumentName, slot.Prescription.Unit, out.Movement.Name, out.Movement.RepUnit))
		}
	case Dropped:
		p.effects = append(p.effects, reasoned(fmt.Sprintf("Drops slot %d %s", slot.Position, slot.DocumentName), in.Reason))
	case Added:
		p.effects = append(p.effects, adds(out))
	case Done:
		if out.unrecorded() {
			p.effects = append(p.effects, noting(fmt.Sprintf("Records slot %d %s as done", slot.Position, slot.DocumentName), out))
		}
	}
	return out, target, nil
}

// resolve settles a performed movement (design §5.1). An unresolved name is
// an error in a recap. Error fields are relative to the performance.
func (p *recapPlanner) resolve(ref MovementRef) (Movement, MovementTarget, *Error) {
	res, err := p.movements.settle(writeRef{ref: ref})
	if err != nil {
		return Movement{}, MovementTarget{}, err.Under("movement")
	}
	switch res.Status {
	case ResolvedUnresolved:
		return Movement{}, MovementTarget{}, Invalid("movement.name", fmt.Sprintf("%q matches none of your movements and no library entry", ref.Name)).
			WithHint(unmatchedHint(ref.Name, p.ms, p.lib))
	case ResolvedNameUsed:
		return Movement{}, MovementTarget{}, Conflict("movement", fmt.Sprintf("%q would create a movement named %s, which already names your movement %s (%s)",
			ref.Name, res.Movement.Name, res.Owner.Name, res.Owner.ID)).
			WithHint(fmt.Sprintf("pass {id: %q}, or {create: {name: …, library_id: %q}} with another name", res.Owner.ID, res.Movement.LibraryID))
	case ResolvedClash:
		return Movement{}, MovementTarget{}, Conflict("movement", fmt.Sprintf("another performance creates a different movement named %s", res.Movement.Name)).
			WithHint("create it once and refer to it by the same name, or give one a different name")
	case ResolvedID, ResolvedAlias, ResolvedLibraryExisting, ResolvedLibraryNew, ResolvedUnlinkedNew, ResolvedAmbiguous:
	}
	return res.Movement, res.Target, nil
}

// normaliseSet checks one set of movement m and fills its defaults (design
// §5.5 step 5). Error fields are relative to the set.
func normaliseSet(in SetIn, m Movement, units LoadUnit) (SetOut, *Error) {
	unit := cmp.Or(in.Unit, m.RepUnit)
	if !slices.Contains(MeasureUnits, unit) {
		return SetOut{}, Invalid("unit", fmt.Sprintf("%q is not reps or seconds", unit))
	}
	if unit != m.RepUnit {
		return SetOut{}, Invalid("unit", fmt.Sprintf("%s counts %s, not %s", m.Name, m.RepUnit, unit)).
			WithHint("omit unit to use the movement's")
	}
	switch unit {
	case Seconds:
		if in.Value < 0 || in.Value > MaxSeconds {
			return SetOut{}, Invalid("value", fmt.Sprintf("seconds run from 0 to %d, not %s", MaxSeconds, number(in.Value))).
				WithHint(fmt.Sprintf("give the seconds the set lasted, at most %d", MaxSeconds))
		}
	case Reps:
		if in.Value < 0 || in.Value > MaxReps || in.Value != math.Trunc(in.Value) {
			return SetOut{}, Invalid("value", fmt.Sprintf("reps are whole numbers from 0 to %d, not %s", MaxReps, number(in.Value))).
				WithHint("give the reps done in the set, a whole number; a part rep goes in the set's notes")
		}
	}

	side := in.Side
	if side != "" && !slices.Contains(Sides, side) {
		return SetOut{}, Invalid("side", fmt.Sprintf("%q is not left, right or none", side))
	}
	if m.Laterality == Unilateral {
		if side != Left && side != Right {
			return SetOut{}, Invalid("side", m.Name+" is unilateral: record left and right sets separately").
				WithHint("give each set side: left or right")
		}
	} else if side == Left || side == Right {
		return SetOut{}, Invalid("side", fmt.Sprintf("%s is %s, so its sets have no side", m.Name, m.Laterality)).
			WithHint("omit side")
	}
	out := SetOut{Side: cmp.Or(side, None), Value: in.Value, Unit: unit}

	if in.Load == nil {
		if in.LoadUnit != "" {
			return SetOut{}, Invalid("load_unit", "a load_unit needs a load").
				WithHint("omit load_unit when the load isn't known, or give the load")
		}
	} else {
		lu := cmp.Or(in.LoadUnit, units, KG)
		if !slices.Contains(LoadUnits, lu) {
			return SetOut{}, Invalid("load_unit", fmt.Sprintf("%q is not kg or lb", lu))
		}
		out.Load, out.LoadUnit = new(*in.Load), new(lu)
	}
	if err := checkDistance(in.Distance, in.DistanceUnit); err != nil {
		return SetOut{}, err
	}
	if in.Distance != nil {
		out.Distance, out.DistanceUnit = new(*in.Distance), new(in.DistanceUnit)
	}

	notes, err := note(in.Notes)
	if err != nil {
		return SetOut{}, err.At("notes")
	}
	out.Notes = optional(notes)
	return out, nil
}

// checkDistance checks how far a set went (design §5.5 step 5): a distance
// and its unit come together or not at all, since no unit can be assumed. A
// nil distance is one not recorded.
func checkDistance(distance *float64, unit DistanceUnit) *Error {
	if distance == nil {
		if unit != "" {
			return Invalid("distance_unit", "a distance_unit needs a distance").
				WithHint("omit distance_unit when the distance isn't known, or give the distance")
		}
		return nil
	}
	if unit == "" {
		return Invalid("distance_unit", "a distance needs its unit").
			WithHint("give distance_unit as m, km or mi; there is no default")
	}
	limit, ok := maxDistance[unit]
	if !ok {
		return Invalid("distance_unit", fmt.Sprintf("%s is not m, km or mi", quoteShort(string(unit)))).
			WithHint("give the distance in m, km or mi")
	}
	if *distance < 0 || *distance > limit {
		return Invalid("distance", fmt.Sprintf("a distance in %s runs from 0 to %s, not %s", unit, number(limit), number(*distance))).
			WithHint(fmt.Sprintf("give how far this one set went, at most %s %s, and check its unit", number(limit), unit))
	}
	return nil
}

// note trims a note and checks its length; "" means none. The caller sets
// the field.
func note(s string) (string, *Error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n > MaxNote {
		return "", Invalid("", fmt.Sprintf("the note is %d characters; the limit is %d", n, MaxNote)).
			WithHint(fmt.Sprintf("keep each note to %d characters; the workout, each performance and each set have a note of their own", MaxNote))
	}
	return s, nil
}

// setsNotRecorded says that work was done and its numbers weren't recorded.
const setsNotRecorded = "sets not recorded"

// unrecorded is true when the work was done and its numbers weren't recorded
// (decision 0073).
func (p StoredPerformance) unrecorded() bool {
	return p.Status != Dropped && len(p.Sets) == 0
}

// noting is the effect s of p, which says so when p's sets aren't recorded.
func noting(s string, p StoredPerformance) string {
	if p.unrecorded() {
		return s + ", " + setsNotRecorded
	}
	return s
}

// adds is the effect of an added performance.
func adds(p StoredPerformance) string {
	return noting(reasoned("Adds "+p.Movement.Name, p.Reason), p)
}

// reasoned is s with its reason in brackets, or s alone when it has none.
func reasoned(s string, r Reason) string {
	if r == "" {
		return s
	}
	return fmt.Sprintf("%s (%s)", s, r)
}

// article is "a done", "a swapped", "a dropped" or "an added".
func article(s PerformanceStatus) string {
	if s == Added {
		return "an " + string(s)
	}
	return "a " + string(s)
}

func reasonList() string {
	parts := make([]string, len(Reasons))
	for i, r := range Reasons {
		parts[i] = string(r)
	}
	return strings.Join(parts, ", ")
}

// number renders a value the way people write it: 82, 82.5, -20.
func number(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// optional is nil for "".
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return new(s)
}

// deref is "" for nil.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// familyNote says, after a created movement's effect, which of the user's
// movements share its library family (decision 0063): a novice's word for a
// lift they already log, such as "reverse lunges" for their Reverse Lunge
// Off Step, would otherwise split its history. It is a fact in the effect,
// not a warning, because a program of many movements covers most families
// and a warning would come with nearly every new movement. Up to three are
// named, with their ids; an unlinked movement has no family.
func familyNote(created Movement, ms Movements, lib *Library) string {
	entry, ok := lib.ByID(created.LibraryID)
	if created.LibraryID == "" || !ok {
		return ""
	}
	var siblings []Movement
	for _, m := range ms.List {
		if e, ok := lib.ByID(m.LibraryID); ok && m.LibraryID != "" && e.Family == entry.Family {
			siblings = append(siblings, m)
		}
	}
	if len(siblings) == 0 {
		return ""
	}
	slices.SortFunc(siblings, func(a, b Movement) int { return strings.Compare(Key(a.Name), Key(b.Name)) })
	named := make([]string, min(3, len(siblings)))
	for i := range named {
		named[i] = fmt.Sprintf("%s (%s)", siblings[i].Name, siblings[i].ID)
	}
	return fmt.Sprintf(", in the %s family with your %s", entry.Family, andList(named))
}

// andList joins items as "A", "A and B", or "A, B and C".
func andList(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}
