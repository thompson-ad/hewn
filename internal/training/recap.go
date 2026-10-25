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

// Bounds on a set's value (design §5.5).
const (
	MaxReps    = 1000
	MaxSeconds = 7200
)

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
	Reason     Reason    // "" when done
	Notes      string    // "" when none
	Sets       []SetOut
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
// paths, such as "performances[2].sets[0].side".
func PlanWorkout(r Recap, lib *Library, now time.Time) (WorkoutPlan, *Error) {
	in := r.In
	// 1. Session. A recap with none is a one-off; a correction keeps the
	// workout's kind.
	oneOff := in.Session == nil
	if w := r.Replacing; w != nil {
		switch {
		case w.Session == nil && !oneOff:
			return WorkoutPlan{}, Invalid("session", fmt.Sprintf("workout %s is a one-off, so it can't answer a session", w.ID)).
				WithHint("correct it as a one-off (no session), or record a new workout against the session")
		case w.Session != nil && oneOff:
			return WorkoutPlan{}, Invalid("session", fmt.Sprintf("workout %s answers %s: give its session", w.ID, SessionLabel(*w.Session))).
				WithHint("get_workout shows the workout with its session")
		}
	}
	var (
		s     SessionState // the zero session for a one-off
		label = "a one-off workout"
		slots []Slot
	)
	if !oneOff && r.Program == nil {
		return WorkoutPlan{}, NoActiveProgram("to record a workout against").WithHint("omit session to record a one-off, or import a program first")
	}
	if err := r.checkProgramID(oneOff); err != nil { // before the session, which another program may lack
		return WorkoutPlan{}, err
	}
	if !oneOff {
		var err *Error
		if s, err = FindSession(r.Program.Sessions, *in.Session); err != nil {
			return WorkoutPlan{}, err.Under("session")
		}
		label = SessionLabel(s.SessionOut)
		slots = r.Program.Slots[s.Ordinal]
	}
	replaced := 0 // the replaced workout's session
	if r.Replacing != nil && r.Replacing.Session != nil {
		replaced = r.Replacing.Session.Ordinal
	}

	// 2. Date. A correction keeps the workout's date unless it gives one (decision 0029).
	// A date the workout already has is never the future, even when the profile's
	// timezone has since moved west of where it was recorded.
	today := Today(now, r.Profile.Timezone)
	performedOn := in.PerformedOn
	switch {
	case performedOn != "":
	case r.Replacing != nil:
		performedOn = r.Replacing.PerformedOn
	default:
		performedOn = today
	}
	if d, perr := time.Parse(time.DateOnly, performedOn); perr != nil || d.Format(time.DateOnly) != performedOn {
		omitted := "for today"
		if r.Replacing != nil { // only a given date can be malformed; leaving it out keeps the stored one
			omitted = "to keep the workout's date (" + r.Replacing.PerformedOn + ")"
		}
		return WorkoutPlan{}, Invalid("performed_on", fmt.Sprintf("%s is not a date in the form YYYY-MM-DD", quoteShort(performedOn))).
			WithHint(fmt.Sprintf("write it as YYYY-MM-DD, such as today's %s, or leave it out %s", today, omitted))
	}
	if performedOn > today && (r.Replacing == nil || performedOn != r.Replacing.PerformedOn) {
		return WorkoutPlan{}, Invalid("performed_on", fmt.Sprintf("%s is in the future: today is %s in %s", performedOn, today, r.Profile.Timezone)).
			WithHint(fmt.Sprintf("give the date it was done; if that is today where the user is, the profile's timezone (%s) is behind, "+
				"and update_profile sets it", r.Profile.Timezone))
	}

	// 3. Gym.
	gym := strings.TrimSpace(in.Gym)
	if gym == "" {
		return WorkoutPlan{}, Invalid("gym", "the gym is required").WithHint("ask the user where they trained")
	}
	if n := utf8.RuneCountInString(gym); n > MaxGym {
		return WorkoutPlan{}, Invalid("gym", fmt.Sprintf("the gym is %d characters; the limit is %d", n, MaxGym)).
			WithHint(fmt.Sprintf("shorten it to %d characters or fewer", MaxGym))
	}

	// 7. Notes (checked here so every input error is found before the performances').
	notes, err := note(in.Notes)
	if err != nil {
		return WorkoutPlan{}, err.At("notes")
	}

	// 4 and 5. Performances and their sets.
	if n := len(in.Performances); n > MaxPerformances {
		return WorkoutPlan{}, Invalid("performances", fmt.Sprintf("the workout has %d performances; the limit is %d", n, MaxPerformances))
	}
	p := recapPlanner{ms: r.Movements, lib: lib, units: r.Profile.Units, slots: slots, oneOff: oneOff, seen: map[int]int{}}
	plan := WorkoutPlan{}
	for i, pin := range in.Performances {
		sp, target, err := p.performance(i, pin)
		if err != nil {
			return WorkoutPlan{}, err.Under(fmt.Sprintf("performances[%d]", i))
		}
		plan.Workout.Performances = append(plan.Workout.Performances, sp)
		plan.Targets = append(plan.Targets, target)
	}
	var missing []string
	for _, sl := range slots {
		if _, ok := p.seen[sl.Position]; !ok {
			missing = append(missing, fmt.Sprintf("slot %d %s", sl.Position, sl.DocumentName))
		}
	}
	if len(missing) > 0 {
		what := "a slot"
		if len(missing) > 1 {
			what = strconv.Itoa(len(missing)) + " slots"
		}
		return WorkoutPlan{}, Invalid("performances", fmt.Sprintf("%s has %s missing from the recap: %s", label, what, strings.Join(missing, ", "))).
			WithHint("give every slot a performance: done, swapped, or dropped with a reason")
	}
	if len(plan.Workout.Performances) == 0 { // a one-off: a session's recap names its slots above
		return WorkoutPlan{}, Invalid("performances", "a workout needs at least one performance").
			WithHint("with nothing done, there is nothing to record")
	}
	plan.Create = p.create

	// 6. Bodyweight.
	var bw *Bodyweight
	if b := in.Bodyweight; b != nil {
		if b.Value <= 0 {
			return WorkoutPlan{}, Invalid("bodyweight.value", fmt.Sprintf("must be more than 0, not %s", number(b.Value)))
		}
		unit := cmp.Or(b.Unit, r.Profile.Units, KG)
		if !slices.Contains(LoadUnits, unit) {
			return WorkoutPlan{}, Invalid("bodyweight.unit", fmt.Sprintf("%q is not kg or lb", unit))
		}
		bw = &Bodyweight{Value: b.Value, Unit: unit}
	}

	plan.Workout = StoredWorkout{PerformedOn: performedOn, Gym: gym, Notes: notes, Bodyweight: bw, Performances: plan.Workout.Performances}
	if !oneOff {
		plan.Workout.ProgramID, plan.Workout.Session = r.Program.ID, new(s.SessionOut)
	}

	var after ActiveProgram // the program afterwards; a one-off leaves it as it was
	if r.Program != nil {
		after = r.Program.recorded(s.Ordinal, performedOn, Timestamp(now), r.Replacing)
	}

	// 8. Warnings. In a rotation the status before is for the pass the
	// workout lands in, which a backdated one may make an earlier pass.
	var statusBefore SessionStatus
	landedIn := 0
	if oneOff {
		// Another one-off is a possible duplicate only if it shares a movement
		// with this one: two one-offs of different lifts on a day are just a day.
		mine := map[string]bool{}
		for _, p := range plan.Workout.Performances {
			if p.Movement != nil && p.Movement.ID != "" {
				mine[p.Movement.ID] = true
			}
		}
		var same []string
		for _, w := range r.OneOffs {
			if w.PerformedOn == performedOn && (r.Replacing == nil || w.ID != r.Replacing.ID) &&
				slices.ContainsFunc(w.MovementIDs, func(id string) bool { return mine[id] }) {
				same = append(same, w.ID)
			}
		}
		switch {
		case len(same) == 1:
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("there is already a one-off workout on %s (%s); this may be a duplicate", performedOn, same[0]))
		case len(same) > 1:
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("there are already %d one-off workouts on %s (the latest %s); this may be a duplicate",
				len(same), performedOn, same[len(same)-1]))
		}
	} else {
		var others []WorkoutRef
		for _, w := range r.Program.Workouts {
			if w.Ordinal == s.Ordinal && (r.Replacing == nil || w.ID != r.Replacing.ID) {
				others = append(others, w)
			}
		}
		statusBefore = r.Program.recorded(0, "", "", r.Replacing).Status(s.Ordinal)
		if r.Program.Repeats {
			id := plannedID
			if r.Replacing != nil {
				id = r.Replacing.ID
			}
			_, at := after.walk(id)
			statusBefore, landedIn = at.status, at.pass
		}
		switch {
		case statusBefore == StatusCompleted && r.Program.Repeats:
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s is already done in pass %d, so this one is a repeat", label, landedIn))
		case statusBefore == StatusCompleted:
			plan.Warnings = append(plan.Warnings, label+" already has a workout, so this one is a repeat")
		case statusBefore == StatusSkipped && r.Program.Repeats:
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s is skipped in pass %d; the workout is recorded against it all the same and the skip stays", label, landedIn))
		case statusBefore == StatusSkipped:
			plan.Warnings = append(plan.Warnings, label+" is marked skipped; the workout is recorded against it all the same and the skip stays")
		case statusBefore == StatusBeforeResume:
			plan.Warnings = append(plan.Warnings, label+" is before the resume point, so it already counted as complete; this workout is a repeat")
		}
		var same []string
		for _, w := range others {
			if w.PerformedOn == performedOn {
				same = append(same, w.ID)
			}
		}
		switch {
		case len(same) == 1:
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("there is already a workout for %s on %s (%s); this may be a duplicate", label, performedOn, same[0]))
		case len(same) > 1:
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("there are already %d workouts for %s on %s (the latest %s); this may be a duplicate",
				len(same), label, performedOn, same[len(same)-1]))
		}
	}
	// Unlikely values warn (decisions 0044, 0049); a date the workout already has doesn't.
	imported := "" // the local date the session's program was imported
	if !oneOff {
		imported = r.Program.importedOn(r.Profile.Timezone)
	}
	switch {
	case r.Replacing != nil && performedOn == r.Replacing.PerformedOn:
	case performedOn < Today(now.AddDate(-1, 0, 0), r.Profile.Timezone):
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("the workout is dated %s, more than a year before today (%s); the date may be a mistake", performedOn, today))
	case performedOn < imported:
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("the workout is dated %s, before this program was added to Hewn on %s", performedOn, imported))
	}
	plan.Warnings = append(plan.Warnings, p.warnings...)
	if bw != nil {
		if b := plausibleBodyweight[bw.Unit]; bw.Value < b[0] || bw.Value > b[1] {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("bodyweight %s %s is outside %s–%s %s; the value or its unit may be a mistake",
				number(bw.Value), bw.Unit, number(b[0]), number(b[1]), bw.Unit))
		}
	}

	// 9. Effects. An update in the same session, or of a one-off, says only what it changes (decision 0032).
	record := fmt.Sprintf("Records %s on %s at %s", label, performedOn, gym)
	if r.Replacing != nil {
		record = fmt.Sprintf("Updates workout %s: %s on %s at %s", r.Replacing.ID, label, performedOn, gym)
	}
	plan.Effects = append(plan.Effects, record)
	var effects []string
	if r.Replacing != nil {
		effects = workoutChanges(*r.Replacing, plan.Workout)
	}
	switch {
	case oneOff && r.Replacing == nil:
		effects = append(effects, p.effects...)
	case r.Replacing == nil || replaced != s.Ordinal:
		if r.Replacing != nil {
			old, ferr := FindSession(after.Sessions, SessionRef{Ordinal: replaced})
			if ferr == nil {
				effects = append(effects, fmt.Sprintf("Moves it from %s to %s", SessionLabel(old.SessionOut), label))
				if becomesIncomplete(r.Program.ActiveProgram, after, replaced) {
					effects = append(effects, SessionLabel(old.SessionOut)+" becomes incomplete again")
				}
			}
		}
		// A workout that lands in an earlier pass than the rotation is in says which.
		done := label
		if r.Program != nil && r.Program.Repeats && landedIn != r.Program.current().number {
			done = fmt.Sprintf("%s in pass %d", label, landedIn)
		}
		if statusBefore == StatusCompleted {
			effects = append(effects, "Repeats "+done)
		} else {
			effects = append(effects, "Completes "+done)
		}
		effects = append(effects, p.effects...)
	default:
		effects = append(effects, performanceChanges(r.Replacing.Performances, plan.Workout.Performances, slots)...)
	}
	for _, m := range plan.Create {
		if m.LibraryID != "" {
			effects = append(effects, fmt.Sprintf("Creates movement %s (linked to library %s)", m.Name, m.LibraryID)+familyNote(m, r.Movements, lib))
		} else {
			effects = append(effects, fmt.Sprintf("Creates movement %s (unlinked)", m.Name))
		}
	}
	var old *Bodyweight
	if r.Replacing != nil {
		old = r.Replacing.Bodyweight
	}
	var kept string
	switch {
	case bw != nil && old == nil:
		effects = append(effects, fmt.Sprintf("Records bodyweight %s %s", number(bw.Value), bw.Unit))
	case bw != nil && *bw == *old:
		kept = fmt.Sprintf("Keeps bodyweight %s %s", number(bw.Value), bw.Unit)
	case bw != nil:
		effects = append(effects, fmt.Sprintf("Changes bodyweight from %s %s to %s %s", number(old.Value), old.Unit, number(bw.Value), bw.Unit))
	case old != nil:
		effects = append(effects, fmt.Sprintf("Removes the bodyweight recorded with it (%s %s)", number(old.Value), old.Unit))
	}
	if r.Replacing != nil && len(effects) == 0 {
		effects = append(effects, "Changes nothing: the recap matches the stored workout")
	}
	if kept != "" {
		effects = append(effects, kept)
	}
	plan.Effects = append(plan.Effects, effects...)
	if r.Program == nil {
		return plan, nil
	}
	plan.Position = after.Position()
	if !oneOff && r.Program.Active {
		plan.Effects = append(plan.Effects, nextEffect(r.Program.Position(), plan.Position)...)
	}
	return plan, nil
}

// checkProgramID checks the program a recap names, if it names one
// (decision 0047). A new workout's must be the active program: one that
// isn't was replaced since the recap was previewed, which is a conflict. A
// correction's must be its workout's own, the only program it can answer
// (decision 0023). A one-off answers no session, so it names none.
func (r Recap) checkProgramID(oneOff bool) *Error {
	id := r.In.ProgramID
	if id == "" {
		return nil
	}
	if err := CheckID(KindProgram, id); err != nil {
		return err.At("program_id").WithHint("pass the preview's record.program_id, or omit program_id")
	}
	switch {
	case oneOff:
		return Invalid("program_id", "a one-off workout answers no session, so it has no program").
			WithHint("omit program_id, or give the session it answers")
	case r.Replacing != nil && r.Replacing.ProgramID != id:
		return Invalid("program_id", fmt.Sprintf("workout %s answers a session of %q (%s), not %s", r.Replacing.ID, r.Program.Title, r.Replacing.ProgramID, id)).
			WithHint("pass its own program_id, as get_workout shows it, or omit program_id")
	case r.Replacing == nil && r.Program.ID != id:
		return Conflict("program_id", fmt.Sprintf("the active program is now %q (%s), not %s", r.Program.Title, r.Program.ID, id)).
			WithHint("preview again")
	}
	return nil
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

// workoutChanges says how an update changes a workout's date, gym and note.
func workoutChanges(old, w StoredWorkout) []string {
	var out []string
	if old.PerformedOn != w.PerformedOn {
		out = append(out, fmt.Sprintf("Changes the date from %s to %s", old.PerformedOn, w.PerformedOn))
	}
	if old.Gym != w.Gym {
		out = append(out, fmt.Sprintf("Changes the gym from %s to %s", old.Gym, w.Gym))
	}
	switch {
	case old.Notes == w.Notes:
	case old.Notes == "":
		out = append(out, "Adds a note to the workout")
	case w.Notes == "":
		out = append(out, "Removes the workout's note")
	default:
		out = append(out, "Changes the workout's note")
	}
	return out
}

// performanceChanges says how an update in the same session changes each
// performance: one effect per slot or added performance that changes, in the
// recap's order, then each added performance it removes. An added
// performance is matched to a stored one of the same movement.
func performanceChanges(old, perfs []StoredPerformance, slots []Slot) []string {
	bySlot := map[int]StoredPerformance{}
	var added []StoredPerformance
	for _, o := range old {
		if o.Slot == 0 {
			added = append(added, o)
		} else {
			bySlot[o.Slot] = o
		}
	}
	var out []string
	for _, p := range perfs {
		if p.Slot != 0 {
			if c := performanceChange(bySlot[p.Slot], p); len(c) > 0 {
				out = append(out, fmt.Sprintf("Changes slot %d %s: %s", p.Slot, slots[p.Slot-1].DocumentName, strings.Join(c, ", ")))
			}
			continue
		}
		i := slices.IndexFunc(added, func(o StoredPerformance) bool { return sameMovement(o, p) })
		if i < 0 {
			out = append(out, reasoned("Adds "+p.Movement.Name, p.Reason))
			continue
		}
		if c := performanceChange(added[i], p); len(c) > 0 {
			out = append(out, fmt.Sprintf("Changes added %s: %s", p.Movement.Name, strings.Join(c, ", ")))
		}
		added = slices.Delete(added, i, i+1)
	}
	for _, o := range added {
		out = append(out, reasoned("Removes added "+o.Movement.Name, o.Reason))
	}
	return out
}

// performanceChange lists what differs between a stored performance and its
// replacement: what was done, then its sets (of the same movement), then its note.
func performanceChange(old, p StoredPerformance) []string {
	var out []string
	if a, b := performanceState(old), performanceState(p); a != b {
		out = append(out, a+" → "+b)
	}
	if sameMovement(old, p) {
		for i := range max(len(old.Sets), len(p.Sets)) {
			switch {
			case i >= len(p.Sets):
				out = append(out, fmt.Sprintf("removes set %d (%s)", i+1, setText(old.Sets[i])))
			case i >= len(old.Sets):
				out = append(out, fmt.Sprintf("adds set %d %s", i+1, setText(p.Sets[i])))
			default:
				out = append(out, setChange(i+1, old.Sets[i], p.Sets[i])...)
			}
		}
	}
	if c := noteChange(old.Notes, p.Notes); c != "" {
		out = append(out, c)
	}
	return out
}

// performanceState is what was done for a slot or as added work, in words.
func performanceState(p StoredPerformance) string {
	switch p.Status {
	case Done:
		return "done"
	case Swapped:
		return fmt.Sprintf("swapped for %s (%s)", p.Movement.Name, p.Reason)
	case Dropped:
		return fmt.Sprintf("dropped (%s)", p.Reason)
	case Added:
		return reasoned("added", p.Reason)
	}
	return "nothing recorded"
}

// sameMovement is true when both performances did the same stored movement.
func sameMovement(a, b StoredPerformance) bool {
	return a.Movement != nil && b.Movement != nil && a.Movement.ID != "" && a.Movement.ID == b.Movement.ID
}

// setChange says how set n changes: only its reps or seconds, only its load,
// or the whole set, then its note.
func setChange(n int, a, b SetOut) []string {
	var out []string
	sameLoad := loadText(a) == loadText(b)
	switch {
	case a.Side == b.Side && a.Value == b.Value && sameLoad:
	case a.Side == b.Side && sameLoad:
		out = append(out, fmt.Sprintf("set %d %s → %s", n, valueText(a), valueText(b)))
	case a.Side == b.Side && a.Value == b.Value:
		out = append(out, fmt.Sprintf("set %d %s → %s", n, loadText(a), loadText(b)))
	default:
		out = append(out, fmt.Sprintf("set %d %s → %s", n, setText(a), setText(b)))
	}
	if c := noteChange(deref(a.Notes), deref(b.Notes)); c != "" {
		out = append(out, fmt.Sprintf("set %d %s", n, c))
	}
	return out
}

// setText is a set as people say it: "8 at 80 kg", "left 40 s", "12".
func setText(s SetOut) string {
	text := valueText(s)
	if s.Side == Left || s.Side == Right {
		text = string(s.Side) + " " + text
	}
	if s.Load != nil {
		text += " at " + loadText(s)
	}
	return text
}

func valueText(s SetOut) string {
	if s.Unit == Seconds {
		return number(s.Value) + " s"
	}
	return number(s.Value)
}

func loadText(s SetOut) string {
	if s.Load == nil || s.LoadUnit == nil {
		return "no load"
	}
	return number(*s.Load) + " " + string(*s.LoadUnit)
}

// noteChange is "note added", "note removed" or "note changed"; "" when it is the same.
func noteChange(old, note string) string {
	switch {
	case old == note:
		return ""
	case old == "":
		return "note added"
	case note == "":
		return "note removed"
	}
	return "note changed"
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
	ms       Movements
	lib      *Library
	units    LoadUnit
	slots    []Slot
	oneOff   bool           // the recap answers no session
	seen     map[int]int    // slot position → performance index
	create   []Movement     // planned movements
	planned  map[string]int // Key(planned name) → index into create
	effects  []string
	warnings []string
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

	if in.Status == Done {
		if in.Reason != "" {
			return StoredPerformance{}, none, Invalid("reason", "a done performance has no reason").
				WithHint("omit reason, or use swapped if a different movement was done")
		}
	} else {
		switch {
		case in.Reason == "" && in.Status == Added: // added work has no slot to deviate from
		case in.Reason == "":
			return StoredPerformance{}, none, Invalid("reason", fmt.Sprintf("%s performance needs a reason: %s", article(in.Status), reasonList()))
		case !slices.Contains(Reasons, in.Reason):
			return StoredPerformance{}, none, Invalid("reason", fmt.Sprintf("%q is not a reason: use %s", in.Reason, reasonList())).
				WithHint("use other, with the details in notes")
		}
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
					WithHint("use swapped, with a reason, when a different movement was done")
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
		if len(in.Sets) == 0 {
			return StoredPerformance{}, none, Invalid("sets", fmt.Sprintf("%s performance needs at least one set", article(in.Status))).
				WithHint("use dropped, with a reason, if none of it was done")
		}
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
		p.effects = append(p.effects, fmt.Sprintf("Swaps slot %d %s for %s (%s)", slot.Position, slot.DocumentName, out.Movement.Name, in.Reason))
		if out.Movement.RepUnit != slot.Prescription.Unit {
			p.warnings = append(p.warnings, fmt.Sprintf("slot %d %s prescribes %s, but %s counts %s",
				slot.Position, slot.DocumentName, slot.Prescription.Unit, out.Movement.Name, out.Movement.RepUnit))
		}
	case Dropped:
		p.effects = append(p.effects, fmt.Sprintf("Drops slot %d %s (%s)", slot.Position, slot.DocumentName, in.Reason))
	case Added:
		p.effects = append(p.effects, reasoned("Adds "+out.Movement.Name, in.Reason))
	case Done:
	}
	return out, target, nil
}

// resolve resolves a performed movement (design §5.1). An unresolved name
// is an error in a recap; a planned movement is shared by every reference
// to its name. Error fields are relative to the performance.
func (p *recapPlanner) resolve(ref MovementRef) (Movement, MovementTarget, *Error) {
	res, err := Resolve(ref, p.ms, p.lib, CreateDefaults{})
	if err != nil {
		return Movement{}, MovementTarget{}, err.Under("movement")
	}
	switch res.Status {
	case ResolvedUnresolved:
		return Movement{}, MovementTarget{}, Invalid("movement.name", fmt.Sprintf("%q matches none of your movements and no library entry", ref.Name)).
			WithHint(unmatchedHint(ref.Name, p.ms, p.lib))
	case ResolvedLibraryNew, ResolvedUnlinkedNew:
		if p.planned == nil {
			p.planned = map[string]int{}
		}
		k := Key(res.Movement.Name)
		if owner, taken := p.ms.Aliases[k]; taken { // a {name} planned under its library entry's name ({create} checks its own)
			m, _ := p.ms.byID(owner)
			return Movement{}, MovementTarget{}, Conflict("movement", fmt.Sprintf("%q would create a movement named %s, which already names your movement %s (%s)",
				ref.Name, res.Movement.Name, m.Name, owner)).
				WithHint(fmt.Sprintf("pass {id: %q}, or {create: {name: …, library_id: %q}} with another name", owner, res.Movement.LibraryID))
		}
		if i, ok := p.planned[k]; ok {
			if p.create[i] != res.Movement {
				return Movement{}, MovementTarget{}, Conflict("movement", fmt.Sprintf("another performance creates a different movement named %s", res.Movement.Name)).
					WithHint("create it once and refer to it by the same name, or give one a different name")
			}
			return res.Movement, MovementTarget{New: i}, nil
		}
		p.planned[k] = len(p.create)
		p.create = append(p.create, res.Movement)
		return res.Movement, MovementTarget{New: len(p.create) - 1}, nil
	case ResolvedID, ResolvedAlias, ResolvedLibraryExisting, ResolvedAmbiguous:
	}
	return res.Movement, MovementTarget{ID: res.Movement.ID, New: -1}, nil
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

	notes, err := note(in.Notes)
	if err != nil {
		return SetOut{}, err.At("notes")
	}
	out.Notes = optional(notes)
	return out, nil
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

// reasoned is s with its reason in brackets, or s alone when it has none,
// as added work may not.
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
