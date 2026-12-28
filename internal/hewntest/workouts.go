package hewntest

import (
	"encoding/json"
	"maps"
	"reflect"
	"strings"
	"testing"
)

// WorkoutBuilder composes record_workout's input (design §7.3 WorkoutIn):
//
//	Workout().Session(1, 1).Gym("Home").Done(1, Sets(3, 8, 80)).Dropped(5, "time").Build()
//
// A performance given for a slot that already has one replaces it, so a
// scenario can start from a whole session and change one slot.
type WorkoutBuilder struct {
	args  map[string]any
	perfs []map[string]any
}

// Workout starts a recap at the gym "Home" with no performances.
func Workout() *WorkoutBuilder {
	return &WorkoutBuilder{args: map[string]any{"gym": "Home"}}
}

// Week1Day1 is a recap of the reference program's Week 1 Day 1 with every
// slot done: three or two sets per slot, at plausible loads.
func Week1Day1() *WorkoutBuilder {
	return Workout().Session(1, 1).
		Done(1, Sets(3, 6, 0)).
		Done(2, Sets(3, 8, 60)).
		Done(3, Sets(3, 6, 80)).
		Done(4, Sets(3, 8, 40)).
		Done(5, Sets(2, 15, 20)).
		Done(6, Sets(2, 12, 25))
}

// Week1Day2 is a recap of the reference program's Week 1 Day 2 with every
// slot done; slot 3, the split squat, is unilateral and done per side.
func Week1Day2() *WorkoutBuilder {
	return Workout().Session(1, 2).
		Done(1, Sets(3, 5, 100)).
		Done(2, Sets(3, 10, 120)).
		Done(3, Sets(3, 8, 16).PerSide()).
		Done(4, Sets(3, 10, 80)).
		Done(5, Sets(2, 15, 40)).
		Done(6, Sets(2, 12, 10))
}

// Week1Day3 is a recap of the reference program's Week 1 Day 3 with every
// slot done. Every slot is unilateral, so every set has a side; slot 6, the
// side plank, is held for seconds.
func Week1Day3() *WorkoutBuilder {
	return Workout().Session(1, 3).
		Done(1, Sets(3, 8, 20).PerSide()).
		Done(2, Sets(3, 10, 16).PerSide()).
		Done(3, Sets(3, 10, 24).PerSide()).
		Done(4, Sets(3, 12, 10).PerSide()).
		Done(5, Sets(2, 12, 30).PerSide()).
		Done(6, Holds(2, 40).PerSide())
}

// Session names the session by week and day.
func (b *WorkoutBuilder) Session(week, day int) *WorkoutBuilder {
	b.args["session"] = map[string]any{"week": week, "day": day}
	return b
}

// Ordinal names the session by ordinal.
func (b *WorkoutBuilder) Ordinal(n int) *WorkoutBuilder {
	b.args["session"] = map[string]any{"ordinal": n}
	return b
}

// ProgramID names the program the recap's session belongs to, as a
// preview's record.program_id gives it.
func (b *WorkoutBuilder) ProgramID(id string) *WorkoutBuilder {
	b.args["program_id"] = id
	return b
}

// ExpectedUpdatedAt names the version of the workout a correction corrects,
// as get_workout's updated_at gives it.
func (b *WorkoutBuilder) ExpectedUpdatedAt(ts string) *WorkoutBuilder {
	b.args["expected_updated_at"] = ts
	return b
}

// IdempotencyKey sends the write with key, as a preview's idempotency_key
// gives it.
func (b *WorkoutBuilder) IdempotencyKey(key string) *WorkoutBuilder {
	b.args["idempotency_key"] = key
	return b
}

// On sets performed_on.
func (b *WorkoutBuilder) On(date string) *WorkoutBuilder {
	b.args["performed_on"] = date
	return b
}

// Gym sets the gym.
func (b *WorkoutBuilder) Gym(gym string) *WorkoutBuilder {
	b.args["gym"] = gym
	return b
}

// Notes sets the workout's notes.
func (b *WorkoutBuilder) Notes(notes string) *WorkoutBuilder {
	b.args["notes"] = notes
	return b
}

// Bodyweight records a bodyweight with the workout; unit is optional.
func (b *WorkoutBuilder) Bodyweight(value float64, unit ...string) *WorkoutBuilder {
	bw := map[string]any{"value": value}
	if len(unit) > 0 {
		bw["unit"] = unit[0]
	}
	b.args["bodyweight"] = bw
	return b
}

// Done records slot as done with sets.
func (b *WorkoutBuilder) Done(slot int, sets SetList) *WorkoutBuilder {
	return b.Perf(map[string]any{"slot": slot, "status": "done", "sets": sets.build()})
}

// Swapped records slot as done with movement m instead, for reason; "" gives none.
func (b *WorkoutBuilder) Swapped(slot int, m *MovementBuilder, reason string, sets SetList) *WorkoutBuilder {
	return b.Perf(because(reason, map[string]any{"slot": slot, "status": "swapped", "movement": m.Ref(), "sets": sets.build()}))
}

// Dropped records slot as not done, for reason; "" gives none.
func (b *WorkoutBuilder) Dropped(slot int, reason string) *WorkoutBuilder {
	return b.Perf(because(reason, map[string]any{"slot": slot, "status": "dropped"}))
}

// because gives p its reason, or leaves the field out when there is none.
func because(reason string, p map[string]any) map[string]any {
	if reason != "" {
		p["reason"] = reason
	}
	return p
}

// Added records work with no slot.
func (b *WorkoutBuilder) Added(m *MovementBuilder, reason string, sets SetList) *WorkoutBuilder {
	return b.Perf(map[string]any{"status": "added", "movement": m.Ref(), "reason": reason, "sets": sets.build()})
}

// Did records work with no slot and no reason: a one-off's performances, or
// added work the user gave no reason for. Workout().Did(…) with no Session
// is a one-off.
func (b *WorkoutBuilder) Did(m *MovementBuilder, sets SetList) *WorkoutBuilder {
	return b.Perf(map[string]any{"status": "added", "movement": m.Ref(), "sets": sets.build()})
}

// Note sets the notes of the performance added last.
func (b *WorkoutBuilder) Note(notes string) *WorkoutBuilder {
	b.perfs[len(b.perfs)-1]["notes"] = notes
	return b
}

// Perf adds a performance as given, for the shapes the other methods
// refuse to build. One with the slot of an existing performance replaces it.
func (b *WorkoutBuilder) Perf(p map[string]any) *WorkoutBuilder {
	if slot, ok := p["slot"]; ok {
		for i, q := range b.perfs {
			if reflect.DeepEqual(q["slot"], slot) {
				b.perfs[i] = p
				return b
			}
		}
	}
	b.perfs = append(b.perfs, p)
	return b
}

// Without removes the performance for slot.
func (b *WorkoutBuilder) Without(slot int) *WorkoutBuilder {
	for i, q := range b.perfs {
		if q["slot"] == slot {
			b.perfs = append(b.perfs[:i], b.perfs[i+1:]...)
			break
		}
	}
	return b
}

// Build renders the input.
func (b *WorkoutBuilder) Build() map[string]any {
	out := maps.Clone(b.args)
	perfs := make([]any, len(b.perfs))
	for i, p := range b.perfs {
		perfs[i] = maps.Clone(p)
	}
	out["performances"] = perfs
	return out
}

// SetList is a performance's sets.
type SetList []map[string]any

// Sets is n sets of value at load (in the profile's units).
func Sets(n int, value, load float64) SetList {
	s := make(SetList, n)
	for i := range s {
		s[i] = map[string]any{"value": value, "load": load}
	}
	return s
}

// Reps is one set per value, all at load: Reps(80, 8, 8, 7) is "8, 8, 7 at 80".
func Reps(load float64, values ...float64) SetList {
	s := make(SetList, len(values))
	for i, v := range values {
		s[i] = map[string]any{"value": v, "load": load}
	}
	return s
}

// Holds is n sets of value with no load: timed holds, or unloaded reps.
func Holds(n int, value float64) SetList {
	s := make(SetList, n)
	for i := range s {
		s[i] = map[string]any{"value": value}
	}
	return s
}

// PerSide turns each set into a left set and a right set.
func (s SetList) PerSide() SetList {
	var out SetList
	for _, set := range s {
		for _, side := range []string{"left", "right"} {
			c := maps.Clone(set)
			c["side"] = side
			out = append(out, c)
		}
	}
	return out
}

// With sets key to v on every set; a nil v removes the key.
func (s SetList) With(key string, v any) SetList {
	out := make(SetList, len(s))
	for i, set := range s {
		c := maps.Clone(set)
		if v == nil {
			delete(c, key)
		} else {
			c[key] = v
		}
		out[i] = c
	}
	return out
}

// Null sets key to JSON null on every set.
func (s SetList) Null(key string) SetList {
	out := make(SetList, len(s))
	for i, set := range s {
		c := maps.Clone(set)
		c[key] = nil
		out[i] = c
	}
	return out
}

func (s SetList) build() []any {
	out := make([]any, len(s))
	for i, set := range s {
		out[i] = maps.Clone(set)
	}
	return out
}

// MovementBuilder composes a MovementRef.
type MovementBuilder struct {
	ref map[string]any
}

// Movement starts a MovementRef.
func Movement() *MovementBuilder { return &MovementBuilder{ref: map[string]any{}} }

// ID refers to a movement by id.
func (b *MovementBuilder) ID(id string) *MovementBuilder {
	b.ref["id"] = id
	return b
}

// Name refers to a movement by name.
func (b *MovementBuilder) Name(name string) *MovementBuilder {
	b.ref["name"] = name
	return b
}

// Create makes a new movement called name ("" leaves the name to the library entry).
func (b *MovementBuilder) Create(name string) *MovementBuilder {
	c := b.create()
	if name != "" {
		c["name"] = name
	}
	return b
}

// Library links the created movement to a library entry.
func (b *MovementBuilder) Library(id string) *MovementBuilder {
	b.create()["library_id"] = id
	return b
}

// RepUnit sets the created movement's rep unit.
func (b *MovementBuilder) RepUnit(u string) *MovementBuilder {
	b.create()["rep_unit"] = u
	return b
}

// Laterality sets the created movement's laterality.
func (b *MovementBuilder) Laterality(l string) *MovementBuilder {
	b.create()["laterality"] = l
	return b
}

func (b *MovementBuilder) create() map[string]any {
	c, ok := b.ref["create"].(map[string]any)
	if !ok {
		c = map[string]any{}
		b.ref["create"] = c
	}
	return c
}

// Ref renders the MovementRef.
func (b *MovementBuilder) Ref() map[string]any {
	out := maps.Clone(b.ref)
	if c, ok := out["create"].(map[string]any); ok {
		out["create"] = maps.Clone(c)
	}
	return out
}

// Recorded is a committed workout.
type Recorded struct {
	ID     string
	Output json.RawMessage // record_workout's whole structured output
}

// RecordWorkout previews args for record_workout, commits them, and checks
// that the commit echoes what the preview showed (the same record apart from
// ids and timestamps, the same effects and warnings) and that get_workout
// returns exactly the echoed record. args is record_workout's input.
func (u *User) RecordWorkout(tb testing.TB, args map[string]any) Recorded {
	tb.Helper()
	return u.writeWorkout(tb, "record_workout", args)
}

// UpdateWorkout previews update_workout for workout id with args (a
// record_workout input), commits it, and checks it as RecordWorkout does.
func (u *User) UpdateWorkout(tb testing.TB, id string, args map[string]any) Recorded {
	tb.Helper()
	args = maps.Clone(args)
	args["workout_id"] = id
	rec := u.writeWorkout(tb, "update_workout", args)
	if rec.ID != id {
		tb.Fatalf("hewntest: update_workout echoed workout %s, want %s", rec.ID, id)
	}
	return rec
}

// DeleteWorkout previews deleting workout id, commits it, and checks that
// the commit echoes the record and effects the preview showed and that
// get_workout no longer finds it. An expected updated_at, if given, is
// passed as expected_updated_at.
func (u *User) DeleteWorkout(tb testing.TB, id string, expectedUpdatedAt ...string) Recorded {
	tb.Helper()
	args := map[string]any{"workout_id": id}
	if len(expectedUpdatedAt) > 0 {
		args["expected_updated_at"] = expectedUpdatedAt[0]
	}
	pre := u.Preview(tb, "delete_workout", args)
	if pre.IsError {
		tb.Fatalf("hewntest: preview delete_workout: %s", pre.Text)
	}
	res := u.Call(tb, "delete_workout", args)
	if res.IsError {
		tb.Fatalf("hewntest: delete_workout: %s", res.Text)
	}
	var preview, committed struct {
		Mode     string          `json:"mode"`
		Record   json.RawMessage `json:"record"`
		Effects  []string        `json:"effects"`
		Warnings []string        `json:"warnings"`
	}
	if err := json.Unmarshal(pre.Structured, &preview); err != nil || preview.Mode != "preview" {
		tb.Fatalf("hewntest: preview output %s: %v", pre.Structured, err)
	}
	if err := json.Unmarshal(res.Structured, &committed); err != nil || committed.Mode != "committed" {
		tb.Fatalf("hewntest: delete_workout output %s: %v", res.Structured, err)
	}
	if string(preview.Record) != string(committed.Record) || mustJSON(tb, preview.Effects) != mustJSON(tb, committed.Effects) {
		tb.Fatalf("hewntest: delete_workout echoed %s %q, but the preview showed %s %q", committed.Record, committed.Effects, preview.Record, preview.Effects)
	}
	if r := u.Call(tb, "get_workout", map[string]any{"workout_id": id}); !r.IsError || !strings.HasPrefix(r.Text, "not_found:") {
		tb.Fatalf("hewntest: after delete_workout, get_workout(%s) = %+v", id, r)
	}
	return Recorded{ID: id, Output: res.Structured}
}

func (u *User) writeWorkout(tb testing.TB, tool string, args map[string]any) Recorded {
	tb.Helper()
	pre := u.Preview(tb, tool, args)
	if pre.IsError {
		tb.Fatalf("hewntest: preview %s: %s", tool, pre.Text)
	}
	var preview, committed struct {
		Mode     string         `json:"mode"`
		Record   map[string]any `json:"record"`
		Effects  []string       `json:"effects"`
		Warnings []string       `json:"warnings"`
	}
	if err := json.Unmarshal(pre.Structured, &preview); err != nil || preview.Mode != "preview" {
		tb.Fatalf("hewntest: preview output %s: %v", pre.Structured, err)
	}
	res := u.Call(tb, tool, args)
	if res.IsError {
		tb.Fatalf("hewntest: %s: %s", tool, res.Text)
	}
	if err := json.Unmarshal(res.Structured, &committed); err != nil || committed.Mode != "committed" {
		tb.Fatalf("hewntest: %s output %s: %v", tool, res.Structured, err)
	}
	if got, want := mustJSON(tb, withoutIDs(committed.Record)), mustJSON(tb, withoutIDs(preview.Record)); got != want {
		tb.Fatalf("hewntest: %s stored a different record than the preview showed\npreview %s\nstored  %s", tool, want, got)
	}
	if got, want := mustJSON(tb, committed.Effects), mustJSON(tb, preview.Effects); got != want {
		tb.Fatalf("hewntest: %s effects %s, but the preview showed %s", tool, got, want)
	}
	if got, want := mustJSON(tb, committed.Warnings), mustJSON(tb, preview.Warnings); got != want {
		tb.Fatalf("hewntest: %s warnings %s, but the preview showed %s", tool, got, want)
	}
	id, _ := committed.Record["id"].(string)
	if id == "" {
		tb.Fatalf("hewntest: %s echoed no workout id: %s", tool, res.Structured)
	}
	var stored map[string]any
	if r := u.Decode(tb, "get_workout", map[string]any{"workout_id": id}, &stored); r.IsError {
		tb.Fatal(r.Text)
	}
	if got, want := mustJSON(tb, stored), mustJSON(tb, committed.Record); got != want {
		tb.Fatalf("hewntest: get_workout returned\n%s\nbut %s echoed\n%s", got, tool, want)
	}
	return Recorded{ID: id, Output: res.Structured}
}

// withoutIDs drops the keys a preview cannot know: ids and the stored
// timestamps, at every depth.
func withoutIDs(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range v {
			if k != "id" && k != "created_at" && k != "updated_at" {
				out[k] = withoutIDs(e)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = withoutIDs(e)
		}
		return out
	}
	return v
}
