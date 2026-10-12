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
// answers, the date it was done and, for the workout an update replaces, the
// bodyweight recorded with it.
type WorkoutRef struct {
	ID          string
	Ordinal     int
	PerformedOn string
	Bodyweight  *Bodyweight // set only on Recap.Replacing; nil when none
}

// ProgramSnapshot is a program as a recap needs it: its sessions with their
// states, every slot, and the user's workouts against it.
type ProgramSnapshot struct {
	ActiveProgram
	Active   bool           // it is the user's active program
	Slots    map[int][]Slot // by session ordinal, in position order
	Workouts []WorkoutRef   // the user's workouts against this program
}

// Recap is everything a workout is normalised from (design §5.5).
type Recap struct {
	In        WorkoutIn
	Program   *ProgramSnapshot // the active program (or, for an update, the workout's own); nil when there is none
	Movements Movements
	Profile   Profile
	Replacing *WorkoutRef // update_workout: the stored workout this recap replaces; nil for a new one
}

// StoredWorkout is a workout as stored: what a plan will store (no ids yet)
// or what was loaded. Out shapes it for outputs.
type StoredWorkout struct {
	ID           string // "" until stored
	ProgramID    string // "" for a workout that answers no session (roadmap step 3)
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

// WorkoutPlan is a normalised recap: what the preview shows and everything
// the commit writes.
type WorkoutPlan struct {
	Workout  StoredWorkout    // what will be stored, without ids
	Create   []Movement       // planned movements, created in this order
	Targets  []MovementTarget // per performance, the performed movement; {New: -1} with no ID when dropped
	Effects  []string
	Warnings []string
	Position Position // the program's position afterwards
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
	// 1. Session.
	if r.Program == nil {
		return WorkoutPlan{}, NoActiveProgram("to record a workout against")
	}
	s, err := FindSession(r.Program.Sessions, in.Session)
	if err != nil {
		return WorkoutPlan{}, err.Under("session")
	}
	label := SessionLabel(s.SessionOut)
	slots := r.Program.Slots[s.Ordinal]

	// 2. Date. A correction keeps the workout's date unless it gives one (decision 0029).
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
		return WorkoutPlan{}, Invalid("performed_on", fmt.Sprintf("%s is not a date in the form YYYY-MM-DD", quoteShort(performedOn)))
	}
	if performedOn > today {
		return WorkoutPlan{}, Invalid("performed_on", fmt.Sprintf("%s is in the future: today is %s in %s", performedOn, today, r.Profile.Timezone)).
			WithHint("use the date the workout was done, today or earlier")
	}

	// 3. Gym.
	gym := strings.TrimSpace(in.Gym)
	if gym == "" {
		return WorkoutPlan{}, Invalid("gym", "the gym is required").WithHint("ask the user where they trained")
	}
	if n := utf8.RuneCountInString(gym); n > MaxGym {
		return WorkoutPlan{}, Invalid("gym", fmt.Sprintf("the gym is %d characters; the limit is %d", n, MaxGym))
	}

	// 7. Notes (checked here so every input error is found before the performances').
	notes, err := note(in.Notes)
	if err != nil {
		return WorkoutPlan{}, err.At("notes")
	}

	// 4 and 5. Performances and their sets.
	p := recapPlanner{ms: r.Movements, lib: lib, units: r.Profile.Units, slots: slots, seen: map[int]int{}}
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

	plan.Workout = StoredWorkout{ProgramID: r.Program.ID, Session: new(s.SessionOut), PerformedOn: performedOn, Gym: gym,
		Notes: notes, Bodyweight: bw, Performances: plan.Workout.Performances}

	// 8. Warnings.
	var others []WorkoutRef
	for _, w := range r.Program.Workouts {
		if w.Ordinal == s.Ordinal && (r.Replacing == nil || w.ID != r.Replacing.ID) {
			others = append(others, w)
		}
	}
	before := s
	before.Workouts = len(others)
	statusBefore := StatusOf(before, r.Program.ResumeOrdinal)
	switch statusBefore {
	case StatusCompleted:
		plan.Warnings = append(plan.Warnings, label+" already has a workout, so this one is a repeat")
	case StatusSkipped:
		plan.Warnings = append(plan.Warnings, label+" is marked skipped; the workout is recorded against it all the same and the skip stays")
	case StatusBeforeResume:
		plan.Warnings = append(plan.Warnings, label+" is before the resume point, so it already counted as complete; this workout is a repeat")
	case StatusPending:
	}
	for _, w := range others {
		if w.PerformedOn == performedOn {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("there is already a workout for %s on %s (%s); this may be a duplicate", label, performedOn, w.ID))
		}
	}
	plan.Warnings = append(plan.Warnings, p.warnings...)

	// 9. Effects.
	record := fmt.Sprintf("Records %s on %s at %s", label, performedOn, gym)
	if r.Replacing != nil {
		record = fmt.Sprintf("Updates workout %s: %s on %s at %s", r.Replacing.ID, label, performedOn, gym)
	}
	plan.Effects = append(plan.Effects, record)
	if r.Replacing != nil && r.Replacing.PerformedOn != performedOn {
		plan.Effects = append(plan.Effects, fmt.Sprintf("Changes the date from %s to %s", r.Replacing.PerformedOn, performedOn))
	}
	after := slices.Clone(r.Program.Sessions)
	for i := range after {
		if after[i].Ordinal == s.Ordinal {
			after[i].Workouts++
		}
		if r.Replacing != nil && after[i].Ordinal == r.Replacing.Ordinal {
			after[i].Workouts--
		}
	}
	if r.Replacing == nil || r.Replacing.Ordinal != s.Ordinal {
		if r.Replacing != nil {
			old, ferr := FindSession(after, SessionRef{Ordinal: r.Replacing.Ordinal})
			if ferr == nil {
				plan.Effects = append(plan.Effects, fmt.Sprintf("Moves it from %s to %s", SessionLabel(old.SessionOut), label))
				if StatusOf(old, r.Program.ResumeOrdinal) == StatusPending {
					plan.Effects = append(plan.Effects, SessionLabel(old.SessionOut)+" becomes incomplete again")
				}
			}
		}
		if statusBefore == StatusCompleted {
			plan.Effects = append(plan.Effects, "Repeats "+label)
		} else {
			plan.Effects = append(plan.Effects, "Completes "+label)
		}
	}
	plan.Effects = append(plan.Effects, p.effects...)
	for _, m := range plan.Create {
		if m.LibraryID != "" {
			plan.Effects = append(plan.Effects, fmt.Sprintf("Creates movement %s (linked to library %s)", m.Name, m.LibraryID))
		} else {
			plan.Effects = append(plan.Effects, fmt.Sprintf("Creates movement %s (unlinked)", m.Name))
		}
	}
	if bw != nil {
		plan.Effects = append(plan.Effects, fmt.Sprintf("Records bodyweight %s %s", number(bw.Value), bw.Unit))
	} else if r.Replacing != nil && r.Replacing.Bodyweight != nil {
		old := r.Replacing.Bodyweight
		plan.Effects = append(plan.Effects, fmt.Sprintf("Removes the bodyweight recorded with it (%s %s)", number(old.Value), old.Unit))
	}
	plan.Position = ComputePosition(after, r.Program.ResumeOrdinal)
	if r.Program.Active {
		plan.Effects = append(plan.Effects, nextEffect(ComputePosition(r.Program.Sessions, r.Program.ResumeOrdinal), plan.Position)...)
	}
	return plan, nil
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
	after := slices.Clone(program.Sessions)
	for i := range after {
		if after[i].Ordinal == w.Session.Ordinal {
			after[i].Workouts--
			if StatusOf(after[i], program.ResumeOrdinal) == StatusPending {
				p.Effects = append(p.Effects, SessionLabel(after[i].SessionOut)+" becomes incomplete again")
			}
		}
	}
	p.Position = ComputePosition(after, program.ResumeOrdinal)
	if program.Active {
		p.Effects = append(p.Effects, nextEffect(ComputePosition(program.Sessions, program.ResumeOrdinal), p.Position)...)
	}
	return p
}

// nextEffect says how the next session changes, if it does.
func nextEffect(before, after Position) []string {
	switch {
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
	seen     map[int]int    // slot position → performance index
	create   []Movement     // planned movements
	planned  map[string]int // Key(planned name) → index into create
	effects  []string
	warnings []string
}

// performance normalises one performance. Error fields are relative to it.
func (p *recapPlanner) performance(i int, in PerformanceIn) (StoredPerformance, MovementTarget, *Error) {
	none := MovementTarget{New: -1}
	var slot *Slot
	switch in.Status {
	case Done, Swapped, Dropped:
		if in.Slot == 0 {
			return StoredPerformance{}, none, Invalid("slot", fmt.Sprintf("%s performance needs the slot it answers", article(in.Status))).
				WithHint("give slot: the slot's position in the session")
		}
		if in.Slot < 1 || in.Slot > len(p.slots) {
			return StoredPerformance{}, none, Invalid("slot", fmt.Sprintf("there is no slot %d: the session has slots 1–%d", in.Slot, len(p.slots)))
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
		if in.Reason == "" {
			return StoredPerformance{}, none, Invalid("reason", fmt.Sprintf("%s performance needs a reason: %s", article(in.Status), reasonList()))
		}
		if !slices.Contains(Reasons, in.Reason) {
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
		var otherUnit LoadUnit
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
		}
		if otherUnit != "" {
			p.warnings = append(p.warnings, fmt.Sprintf("%s has loads in %s, but the profile's units are %s", out.Movement.Name, otherUnit, p.units))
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
		p.effects = append(p.effects, fmt.Sprintf("Adds %s (%s)", out.Movement.Name, in.Reason))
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
			WithHint("use {create: …} or a movement id")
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
			return SetOut{}, Invalid("value", fmt.Sprintf("seconds run from 0 to %d, not %s", MaxSeconds, number(in.Value)))
		}
	case Reps:
		if in.Value < 0 || in.Value > MaxReps || in.Value != math.Trunc(in.Value) {
			return SetOut{}, Invalid("value", fmt.Sprintf("reps are whole numbers from 0 to %d, not %s", MaxReps, number(in.Value)))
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
		return "", Invalid("", fmt.Sprintf("the note is %d characters; the limit is %d", n, MaxNote))
	}
	return s, nil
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
