package training

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// The rules that apply only when a workout is corrected (update_workout,
// design §5.5). The steps a correction shares with a new workout are in
// recap.go.

// planCorrection plans the recap r as a replacement for the stored workout w.
// It keeps w's kind, its program, its date unless the recap gives one, and its
// id and created_at, which order a rotation's events on one date.
func planCorrection(r Recap, w StoredWorkout, lib *Library, now time.Time) (WorkoutPlan, *Error) {
	if err := checkKind(w, r.In.Session); err != nil {
		return WorkoutPlan{}, err
	}
	if err := r.checkProgram(); err != nil {
		return WorkoutPlan{}, err
	}
	// w's own program is the only one it can answer (decision 0023).
	if id := r.In.ProgramID; id != "" && id != w.ProgramID {
		return WorkoutPlan{}, Invalid("program_id", fmt.Sprintf("workout %s answers a session of %q (%s), not %s", w.ID, r.Program.Title, w.ProgramID, id)).
			WithHint("pass its own program_id, as get_workout shows it, or omit program_id")
	}
	a, err := r.answers()
	if err != nil {
		return WorkoutPlan{}, err
	}
	// Leaving the date out keeps the stored one (decision 0029).
	d, err := r.draft(a, w.PerformedOn, "to keep the workout's date ("+w.PerformedOn+")", lib, now)
	if err != nil {
		return WorkoutPlan{}, err
	}

	stored := r.activeProgram()
	after := stored.recorded(a.session.Ordinal, d.workout.PerformedOn, Timestamp(now), &w)
	at := a.lands(stored.recorded(0, "", "", &w), after, w.ID) // w hasn't already done its own session

	effects := []string{fmt.Sprintf("Updates workout %s: %s on %s at %s", w.ID, a.label, d.workout.PerformedOn, d.workout.Gym)}
	effects = append(effects, correctionEffects(w, d, stored, after, at, creationEffects(d.create, r.Movements, lib))...)
	return r.plan(d, effects, r.warnings(d, at, w.ID, w.PerformedOn, now), after), nil
}

// checkKind checks that a correction of w keeps its kind: a one-off stays a
// one-off, and a workout against a session keeps answering one.
func checkKind(w StoredWorkout, session *SessionRef) *Error {
	switch {
	case w.Session == nil && session != nil:
		return Invalid("session", fmt.Sprintf("workout %s is a one-off, so it can't answer a session", w.ID)).
			WithHint("correct it as a one-off (no session), or record a new workout against the session")
	case w.Session != nil && session == nil:
		return Invalid("session", fmt.Sprintf("workout %s answers %s: give its session", w.ID, SessionLabel(*w.Session))).
			WithHint("get_workout shows the workout with its session")
	}
	return nil
}

// correctionEffects says only what replacing w with the draft changes, or
// that nothing does (decision 0032). A workout moved to another session has
// nothing to compare its performances with, so they are said as a new one's.
// creations are the effects of the movements it creates.
func correctionEffects(w StoredWorkout, d recapDraft, stored, after ActiveProgram, at landing, creations []string) []string {
	out := workoutChanges(w, d.workout)
	if w.Session != nil && w.Session.Ordinal != d.answer.session.Ordinal {
		out = append(out, moveEffects(w.Session.Ordinal, d.answer, stored, after)...)
		out = append(out, d.answer.completes(stored, at))
		out = append(out, d.effects...)
	} else {
		out = append(out, performanceChanges(w.Performances, d.workout.Performances, d.answer.slots)...)
	}
	out = append(out, creations...)
	changed, kept := bodyweightChange(w.Bodyweight, d.workout.Bodyweight)
	out = append(out, changed...)
	if len(out) == 0 {
		out = append(out, "Changes nothing: the recap matches the stored workout")
	}
	return append(out, kept...)
}

// moveEffects says that a correction moves the workout from session ordinal
// from to the one it answers now, and whether that undoes the old one.
func moveEffects(from int, to answer, stored, after ActiveProgram) []string {
	old, err := FindSession(after.Sessions, SessionRef{Ordinal: from})
	if err != nil {
		return nil
	}
	label := SessionLabel(old.SessionOut)
	out := []string{fmt.Sprintf("Moves it from %s to %s", label, to.label)}
	if becomesIncomplete(stored, after, from) {
		out = append(out, label+" becomes incomplete again")
	}
	return out
}

// bodyweightChange says how a correction changes the bodyweight recorded with
// the workout, or that it keeps it, which is no change.
func bodyweightChange(old, bw *Bodyweight) (changed, kept []string) {
	switch {
	case old == nil && bw == nil:
	case old == nil:
		changed = []string{recordsBodyweight(*bw)}
	case bw == nil:
		changed = []string{fmt.Sprintf("Removes the bodyweight recorded with it (%s %s)", number(old.Value), old.Unit)}
	case *bw == *old:
		kept = []string{fmt.Sprintf("Keeps bodyweight %s %s", number(bw.Value), bw.Unit)}
	default:
		changed = []string{fmt.Sprintf("Changes bodyweight from %s %s to %s %s", number(old.Value), old.Unit, number(bw.Value), bw.Unit)}
	}
	return changed, kept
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
			out = append(out, adds(p))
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
// replacement: what was done, then its sets (of the same movement), or that a
// different one's aren't recorded, then its note.
func performanceChange(old, p StoredPerformance) []string {
	var out []string
	if a, b := performanceState(old), performanceState(p); a != b {
		out = append(out, a+" → "+b)
	}
	if !sameMovement(old, p) && p.unrecorded() {
		out = append(out, setsNotRecorded)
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
		return reasoned("swapped for "+p.Movement.Name, p.Reason)
	case Dropped:
		return reasoned("dropped", p.Reason)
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
// only its distance, or the whole set, then its note.
func setChange(n int, a, b SetOut) []string {
	var out []string
	var parts [][2]string // each of the value, load and distance that differs, before and after
	for _, text := range []func(SetOut) string{valueText, loadText, distanceText} {
		if before, after := text(a), text(b); before != after {
			parts = append(parts, [2]string{before, after})
		}
	}
	switch {
	case a.Side == b.Side && len(parts) == 0:
	case a.Side == b.Side && len(parts) == 1:
		out = append(out, fmt.Sprintf("set %d %s → %s", n, parts[0][0], parts[0][1]))
	default:
		out = append(out, fmt.Sprintf("set %d %s → %s", n, setText(a), setText(b)))
	}
	if c := noteChange(deref(a.Notes), deref(b.Notes)); c != "" {
		out = append(out, fmt.Sprintf("set %d %s", n, c))
	}
	return out
}

// setText is a set as people say it: "8 at 80 kg", "left 40 s", "12",
// "2700 s over 18.4 km".
func setText(s SetOut) string {
	text := valueText(s)
	if s.Side == Left || s.Side == Right {
		text = string(s.Side) + " " + text
	}
	if s.Load != nil {
		text += " at " + loadText(s)
	}
	if s.Distance != nil {
		text += " over " + distanceText(s)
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

func distanceText(s SetOut) string {
	if s.Distance == nil || s.DistanceUnit == nil {
		return "no distance"
	}
	return number(*s.Distance) + " " + string(*s.DistanceUnit)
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
