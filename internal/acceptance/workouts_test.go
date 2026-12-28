package acceptance

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/hewntest"
)

type setOut struct {
	Position     int      `json:"position"`
	Side         string   `json:"side"`
	Value        float64  `json:"value"`
	Unit         string   `json:"unit"`
	Load         *float64 `json:"load"`
	LoadUnit     *string  `json:"load_unit"`
	Distance     *float64 `json:"distance"`
	DistanceUnit *string  `json:"distance_unit"`
	Notes        *string  `json:"notes"`
}

type performanceOut struct {
	ID         string         `json:"id"`
	Position   int            `json:"position"`
	Slot       *int           `json:"slot"`
	Status     string         `json:"status"`
	Movement   *movementBrief `json:"movement"`
	Prescribed *movementBrief `json:"prescribed"`
	Reason     *string        `json:"reason"`
	Notes      *string        `json:"notes"`
	Sets       []setOut       `json:"sets"`
}

type workoutOut struct {
	ID          string   `json:"id"`
	ProgramID   *string  `json:"program_id"`
	Session     *session `json:"session"`
	PerformedOn string   `json:"performed_on"`
	Gym         string   `json:"gym"`
	Notes       *string  `json:"notes"`
	Bodyweight  *struct {
		Value float64 `json:"value"`
		Unit  string  `json:"unit"`
	} `json:"bodyweight"`
	Performances []performanceOut `json:"performances"`
	CreatedAt    string           `json:"created_at"`
	UpdatedAt    string           `json:"updated_at"`
}

type workoutCommitted struct {
	Mode     string     `json:"mode"`
	Record   workoutOut `json:"record"`
	Effects  []string   `json:"effects"`
	Warnings []string   `json:"warnings"`
	Position position   `json:"position"`
}

type workoutPreview struct {
	Mode     string     `json:"mode"`
	Tool     string     `json:"tool"`
	Record   workoutOut `json:"record"`
	Effects  []string   `json:"effects"`
	Warnings []string   `json:"warnings"`
}

func committedWorkout(t *testing.T, r hewntest.Recorded) workoutCommitted {
	t.Helper()
	var c workoutCommitted
	if err := json.Unmarshal(r.Output, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func getWorkout(t *testing.T, u *hewntest.User, id string) workoutOut {
	t.Helper()
	var w workoutOut
	u.Decode(t, "get_workout", map[string]any{"workout_id": id}, &w)
	return w
}

func values(sets []setOut) []float64 {
	out := []float64{}
	for _, s := range sets {
		out = append(out, s.Value)
	}
	return out
}

func sides(sets []setOut) []string {
	out := []string{}
	for _, s := range sets {
		out = append(out, s.Side)
	}
	return out
}

// sessionStatus is the status get_program shows for an ordinal of Week 1.
func sessionStatus(t *testing.T, u *hewntest.User, ordinal int) (status string, workouts int) {
	t.Helper()
	var view programView
	u.Decode(t, "get_program", nil, &view)
	for _, w := range view.Weeks {
		for _, s := range w.Sessions {
			if s.Ordinal == ordinal {
				return s.Status, s.WorkoutCount
			}
		}
	}
	t.Fatalf("no session %d", ordinal)
	return "", 0
}

func TestA15_ActualRepsAreStoredPerSet(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)

	// When they record Week 1 Day 1 with the bench press as "8, 8, 7 at 80 kg"
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Done(3, hewntest.Reps(80, 8, 8, 7)).Build())

	// Then the bench press has three sets with the actual reps, each at 80 kg
	bench := getWorkout(t, aaron, rec.ID).Performances[2]
	if bench.Movement.Name != "Flat BB Bench Press" || bench.Status != "done" {
		t.Fatalf("performance 3 = %+v", bench)
	}
	kg := "kg"
	want := []setOut{
		{Position: 1, Side: "none", Value: 8, Unit: "reps", Load: new(80.0), LoadUnit: &kg},
		{Position: 2, Side: "none", Value: 8, Unit: "reps", Load: new(80.0), LoadUnit: &kg},
		{Position: 3, Side: "none", Value: 7, Unit: "reps", Load: new(80.0), LoadUnit: &kg},
	}
	if diff := cmp.Diff(want, bench.Sets); diff != "" {
		t.Errorf("sets (-want +got):\n%s", diff)
	}
}

func TestA16_UnilateralSetsAreRecordedPerSide(t *testing.T) {
	t.Parallel()
	// Given a user whose next-but-two session, Week 1 Day 3, is all unilateral
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	day3 := func(rdl hewntest.SetList) *hewntest.WorkoutBuilder { return hewntest.Week1Day3().Done(1, rdl) }

	// When the single-leg RDL's sets have no side
	res := aaron.Call(t, "record_workout", day3(hewntest.Sets(3, 8, 20)).Build())

	// Then it is invalid: unilateral sets are recorded left and right
	if !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: performances[0].sets[0].side: Single Leg Dumbbell RDL is unilateral: record left and right sets separately") {
		t.Errorf("record = %+v", res)
	}

	// When "8 each side at 20 kg" is a left set and a right set, three times
	rec := aaron.RecordWorkout(t, day3(hewntest.Sets(3, 8, 20).PerSide()).Build())

	// Then the six sets are stored and read back with their sides
	rdl := getWorkout(t, aaron, rec.ID).Performances[0]
	if diff := cmp.Diff([]string{"left", "right", "left", "right", "left", "right"}, sides(rdl.Sets)); diff != "" {
		t.Errorf("sides (-want +got):\n%s", diff)
	}
	if rdl.Movement.Laterality != "unilateral" {
		t.Errorf("movement = %+v", rdl.Movement)
	}
}

func TestA17_SwappedDroppedAndAddedFollowTheirRules(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)

	// When they record Week 1 Day 1 with the pull-up swapped for chin-ups (bar busy; a later week's
	// movement, so it already exists), face pulls dropped (time), and planks added (new to the user)
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().
		Swapped(1, hewntest.Movement().Name("Chin Up"), "equipment_busy", hewntest.Sets(3, 8, 0)).
		Dropped(5, "time").
		Added(hewntest.Movement().Name("Plank"), "preference", hewntest.Holds(2, 60)).Note("felt good").
		Build())
	c := committedWorkout(t, rec)

	// Then each performance carries its status, slot, movements and reason
	type row struct {
		Slot       *int
		Status     string
		Movement   string
		Prescribed string
		Reason     string
		Sets       int
	}
	var got []row
	for _, p := range c.Record.Performances {
		r := row{Slot: p.Slot, Status: p.Status, Sets: len(p.Sets)}
		if p.Movement != nil {
			r.Movement = p.Movement.Name
		}
		if p.Prescribed != nil {
			r.Prescribed = p.Prescribed.Name
		}
		if p.Reason != nil {
			r.Reason = *p.Reason
		}
		got = append(got, r)
	}
	want := []row{
		{new(1), "swapped", "Chin Up", "Pull Up", "equipment_busy", 3},
		{new(2), "done", "BB Bent Over Row", "BB Bent Over Row", "", 3},
		{new(3), "done", "Flat BB Bench Press", "Flat BB Bench Press", "", 3},
		{new(4), "done", "Standing BB Shoulder Press", "Standing BB Shoulder Press", "", 3},
		{new(5), "dropped", "", "Cable Face Pulls", "time", 0},
		{new(6), "done", "EZ Bar Preacher Curl", "EZ Bar Preacher Curl", "", 2},
		{nil, "added", "Plank", "", "preference", 2},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("performances (-want +got):\n%s", diff)
	}
	if n := c.Record.Performances[6].Notes; n == nil || *n != "felt good" {
		t.Errorf("added performance notes = %v", n)
	}
	wantEffects := []string{
		"Records Week 1 Day 1 on " + c.Record.PerformedOn + " at Home",
		"Completes Week 1 Day 1",
		"Swaps slot 1 Pull Up for Chin Up (equipment_busy)",
		"Drops slot 5 Cable Face Pulls (time)",
		"Adds Plank (preference)",
		"Creates movement Plank (linked to library plank), in the plank family with your Plank - Long Lever (" +
			movementNamed(t, aaron, "Plank - Long Lever").ID + ") and Plank - With Shoulder Tap (" + movementNamed(t, aaron, "Plank - With Shoulder Tap").ID + ")",
		"Next session becomes Week 1 Day 2",
	}
	if diff := cmp.Diff(wantEffects, c.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}

	// And a recap that breaks a rule is refused, naming the field, and stores nothing
	before := srv.RowCounts(t)
	for name, tc := range map[string]struct {
		w    *hewntest.WorkoutBuilder
		want string
	}{
		"done with a reason": {hewntest.Week1Day1().Perf(map[string]any{"slot": 1, "status": "done", "reason": "time", "sets": []any{map[string]any{"value": 8}}}),
			"invalid_input: performances[0].reason: a done performance has no reason"},
		"swapped for the slot's own movement": {hewntest.Week1Day1().Swapped(1, hewntest.Movement().Name("Pull Up"), "other", hewntest.Sets(3, 8, 0)),
			"invalid_input: performances[0].movement: Pull Up is slot 1's own movement"},
		"dropped with sets": {hewntest.Week1Day1().Perf(map[string]any{"slot": 5, "status": "dropped", "reason": "time", "sets": []any{map[string]any{"value": 8}}}),
			"invalid_input: performances[4].sets: a dropped performance has no sets"},
		"added with a slot": {hewntest.Week1Day1().Perf(map[string]any{"slot": 7, "status": "added", "movement": map[string]any{"name": "Plank"}, "reason": "other", "sets": []any{map[string]any{"value": 30}}}),
			"invalid_input: performances[6].slot: an added performance has no slot"},
		"done as another movement": {hewntest.Week1Day1().Perf(map[string]any{"slot": 2, "status": "done", "movement": map[string]any{"name": "Chin Up"}, "sets": []any{map[string]any{"value": 8}}}),
			"invalid_input: performances[1].movement: Chin Up is not slot 2's movement (BB Bent Over Row)"},
		"an unknown movement": {hewntest.Week1Day1().Added(hewntest.Movement().Name("Mystery Lift"), "other", hewntest.Sets(1, 5, 5)),
			`invalid_input: performances[6].movement.name: "Mystery Lift" matches none of your movements and no library entry. Nothing was changed. Next: search_library may know it by another name; or use {create: …} or a movement id`},
		"a created movement's name over 200 characters": {hewntest.Week1Day1().Added(hewntest.Movement().Create(strings.Repeat("x", 201)).RepUnit("reps").Laterality("bilateral"), "other", hewntest.Sets(1, 5, 5)),
			"invalid_input: performances[6].movement.create.name: the name is 201 characters; the limit is 200"},
	} {
		if res := aaron.Call(t, "record_workout", tc.w.Build()); !res.IsError || !strings.HasPrefix(res.Text, tc.want) {
			t.Errorf("%s: %+v, want %s", name, res, tc.want)
		}
	}
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("refused recaps changed row counts (-before +after):\n%s", diff)
	}
}

func TestA17_AddedWorkAgainstASessionNeedsNoReason(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)

	// When their recap of Week 1 Day 1 says only that they also threw in some calf raises
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().
		Did(hewntest.Movement().Name("Seated Calf Raise"), hewntest.Sets(3, 15, 40)).Build())
	c := committedWorkout(t, rec)

	// Then the added work is stored with no reason, as a one-off's is, and the effects give none
	if p := c.Record.Performances[6]; p.Status != "added" || p.Slot != nil || p.Reason != nil || p.Movement == nil || p.Movement.Name != "Seated Calf Raise" {
		t.Errorf("added performance = %+v", p)
	}
	wantEffects := []string{
		"Records Week 1 Day 1 on " + c.Record.PerformedOn + " at Home",
		"Completes Week 1 Day 1",
		"Adds Seated Calf Raise",
		"Creates movement Seated Calf Raise (linked to library seated-calf-raise)",
		"Next session becomes Week 1 Day 2",
	}
	if diff := cmp.Diff(wantEffects, c.Effects); diff != "" || len(c.Warnings) != 0 {
		t.Errorf("effects (-want +got):\n%s\nwarnings %q", diff, c.Warnings)
	}
}

func TestA18_AMissingSlotIsInvalidAndNamed(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)

	// When their recap of Week 1 Day 1 leaves out the preacher curl
	args := hewntest.Week1Day1().Without(6).Build()
	for _, res := range []hewntest.Result{aaron.Preview(t, "record_workout", args), aaron.Call(t, "record_workout", args)} {
		// Then preview and commit refuse it, naming the slot by position and name
		want := "invalid_input: performances: Week 1 Day 1 has a slot missing from the recap: slot 6 EZ Bar Preacher Curl. Nothing was changed. Next: give every slot a performance"
		if !res.IsError || !strings.HasPrefix(res.Text, want) {
			t.Errorf("result = %+v", res)
		}
	}
}

func TestA19_AnUnrememberedSetHasNoLoadAndANote(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)

	// When the last row set's load is null with a note
	rows := append(hewntest.Sets(2, 8, 60), hewntest.Holds(1, 8).Null("load").With("notes", "can't remember the weight")...)
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Done(2, rows).Build())

	// Then the set is stored with no load, no load unit, and the note
	last := getWorkout(t, aaron, rec.ID).Performances[1].Sets[2]
	if last.Load != nil || last.LoadUnit != nil || last.Notes == nil || *last.Notes != "can't remember the weight" || last.Value != 8 {
		t.Errorf("set = %+v", last)
	}
}

func TestA20_RecapBodyweightIsRecorded(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)

	// When their recap mentions they weighed 82.4 kg
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Bodyweight(82.4).Build())

	// Then the workout carries the bodyweight in the profile's units, and an entry exists
	c := committedWorkout(t, rec)
	if b := c.Record.Bodyweight; b == nil || b.Value != 82.4 || b.Unit != "kg" {
		t.Errorf("bodyweight = %+v", b)
	}
	if !containsAll(strings.Join(c.Effects, "\n"), "Records bodyweight 82.4 kg") {
		t.Errorf("effects = %q", c.Effects)
	}
	if n := srv.RowCounts(t)["bodyweight_entries"]; n != 1 {
		t.Errorf("bodyweight entries = %d, want 1", n)
	}
}

func TestA21_PerformedOnDefaultsToTodayAndCannotBeInTheFuture(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program, at 23:30 UTC on 12 October (profile timezone UTC)
	clock := time.Date(2026, 10, 12, 23, 30, 0, 0, time.UTC)
	aaron := hewntest.Start(t, hewntest.WithClock(func() time.Time { return clock })).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)

	// When they record a workout without a date
	today := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Week1Day1().Build()))
	// Then it is dated today in their timezone
	if today.Record.PerformedOn != "2026-10-12" {
		t.Errorf("performed_on = %s, want 2026-10-12", today.Record.PerformedOn)
	}

	// When they backdate one
	back := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Week1Day2().
		On("2026-10-01").Build()))
	// Then the date is kept
	if back.Record.PerformedOn != "2026-10-01" {
		t.Errorf("performed_on = %s, want 2026-10-01", back.Record.PerformedOn)
	}

	// When they date one tomorrow
	res := aaron.Call(t, "record_workout", hewntest.Week1Day1().On("2026-10-13").Build())
	// Then it is invalid
	if !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: performed_on: 2026-10-13 is in the future: today is 2026-10-12 in UTC") {
		t.Errorf("future date = %+v", res)
	}
}

func TestA22_DroppedSlotsStillCompleteTheSessionAndARepeatWarns(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program, imported on 1 October
	clk := &clock{t: time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)

	// When they did three of Week 1 Day 1's six slots that day
	first := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Week1Day1().
		Dropped(4, "time").Dropped(5, "time").Dropped(6, "fatigue").On("2026-10-01").Build()))

	// Then the session is complete and Week 1 Day 2 is next
	if status, n := sessionStatus(t, aaron, 1); status != "completed" || n != 1 {
		t.Errorf("Week 1 Day 1 = %s with %d workouts", status, n)
	}
	if n := first.Position.Next; n == nil || n.Ordinal != 2 {
		t.Errorf("position = %+v", first.Position)
	}

	// When they record Week 1 Day 1 again on another day
	clk.advance(48 * time.Hour)
	var preview workoutPreview
	args := hewntest.Week1Day1().On("2026-10-03").Build()
	decode(t, aaron.Preview(t, "record_workout", args), &preview)
	again := committedWorkout(t, aaron.RecordWorkout(t, args))

	// Then it is allowed, with a warning, and the session has two workouts
	wantWarnings := []string{"Week 1 Day 1 already has a workout, so this one is a repeat"}
	if diff := cmp.Diff(wantWarnings, preview.Warnings); diff != "" {
		t.Errorf("preview warnings (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"Records Week 1 Day 1 on 2026-10-03 at Home", "Repeats Week 1 Day 1"}, again.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
	if status, n := sessionStatus(t, aaron, 1); status != "completed" || n != 2 {
		t.Errorf("Week 1 Day 1 = %s with %d workouts", status, n)
	}
}

func TestA23_AnInlineCreateExistsOnlyAfterTheCommit(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	args := hewntest.Week1Day1().
		Added(hewntest.Movement().Create("Sled Push").RepUnit("reps").Laterality("bilateral"), "preference", hewntest.Sets(3, 20, 100)).Build()
	before := srv.RowCounts(t)

	// When they preview a recap that creates a movement inline
	var preview workoutPreview
	res := aaron.Preview(t, "record_workout", args)
	decode(t, res, &preview)

	// Then the preview describes the movement, and nothing exists yet
	if m := preview.Record.Performances[6].Movement; m == nil || m.Name != "Sled Push" || m.ID != "" || m.Library != nil {
		t.Errorf("previewed movement = %+v", m)
	}
	// And its id is there and empty, as MovementBrief's id always is a string (decision 0033)
	var raw struct {
		Record struct {
			Performances []struct {
				Movement map[string]json.RawMessage `json:"movement"`
			} `json:"performances"`
		} `json:"record"`
	}
	if err := json.Unmarshal(res.Structured, &raw); err != nil || string(raw.Record.Performances[6].Movement["id"]) != `""` {
		t.Errorf("previewed movement's id = %s (%v)", raw.Record.Performances[6].Movement["id"], err)
	}
	if !containsAll(strings.Join(preview.Effects, "\n"), "Creates movement Sled Push (unlinked)") {
		t.Errorf("effects = %q", preview.Effects)
	}
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("preview changed row counts (-before +after):\n%s", diff)
	}

	// When they commit it
	created := committedWorkout(t, aaron.RecordWorkout(t, args)).Record.Performances[6].Movement

	// Then the movement exists, with its own name as an alias
	if created == nil || !strings.HasPrefix(created.ID, "mov_") {
		t.Fatalf("created movement = %+v", created)
	}
	if got := srv.RowCounts(t)["movements"]; got != before["movements"]+1 {
		t.Errorf("movements = %d, want %d", got, before["movements"]+1)
	}
	again := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Week1Day2().
		Added(hewntest.Movement().Name("sled push"), "preference", hewntest.Sets(2, 20, 120)).Build()))
	if m := again.Record.Performances[6].Movement; m == nil || m.ID != created.ID {
		t.Errorf("by name it resolves to %+v, want %s", m, created.ID)
	}
}

func TestA23_ALibraryNameThatWouldCreateATakenNameIsAConflict(t *testing.T) {
	t.Parallel()
	// Given a user whose Machine Lat Pulldown came from their program and was then unlinked,
	// and who has recorded the session once
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Week(1).Day(1, "").
		Slot("Machine Lat Pulldown", "3 × 8–10").Slot("Pull Up", "3 × 5").Markdown()})
	pulldown := movementNamed(t, aaron, "Machine Lat Pulldown")
	aaron.LinkMovement(t, pulldown.ID, nil)
	rec := aaron.RecordWorkout(t, hewntest.Workout().Session(1, 1).Done(1, hewntest.Sets(3, 8, 50)).Done(2, hewntest.Sets(3, 5, 0)).Build())
	before := srv.RowCounts(t)

	// When a recap swaps the pull-up for the library entry's source name, which would create
	// a movement named Machine Lat Pulldown
	args := hewntest.Workout().Session(1, 1).Done(1, hewntest.Sets(3, 8, 50)).
		Swapped(2, hewntest.Movement().Name("Nautilus Nitro Lat Pulldown"), "equipment_busy", hewntest.Sets(3, 8, 50)).Build()
	update := maps.Clone(args)
	update["workout_id"] = rec.ID

	// Then the preview and the commit, of a record and of an update, are a conflict that names
	// the movement that already has the name, and nothing is stored
	want := `conflict: performances[1].movement: "Nautilus Nitro Lat Pulldown" would create a movement named Machine Lat Pulldown, ` +
		`which already names your movement Machine Lat Pulldown (` + pulldown.ID + `). Nothing was changed. Next: pass {id: "` + pulldown.ID + `"}`
	for name, res := range map[string]hewntest.Result{
		"preview record": aaron.Preview(t, "record_workout", args),
		"record":         aaron.Call(t, "record_workout", args),
		"preview update": aaron.Preview(t, "update_workout", update),
		"update":         aaron.Call(t, "update_workout", update),
	} {
		if !res.IsError || !strings.HasPrefix(res.Text, want) {
			t.Errorf("%s = %+v, want %s", name, res, want)
		}
	}
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("refused recaps changed row counts (-before +after):\n%s", diff)
	}
}

func TestA24_PreviewingAWorkoutWritesNothing(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	before := srv.RowCounts(t)

	// When they preview a recap with a swap to a new movement, a drop, an addition and a bodyweight
	res := aaron.Preview(t, "record_workout", hewntest.Week1Day1().
		Swapped(3, hewntest.Movement().Name("Push Up"), "equipment_busy", hewntest.Sets(3, 20, 0)).
		Dropped(5, "time").
		Added(hewntest.Movement().Create("").Library("plank"), "preference", hewntest.Holds(2, 45)).
		Bodyweight(81).Build())
	var preview workoutPreview
	decode(t, res, &preview)

	// Then the preview shows a full record without ids
	if preview.Mode != "preview" || preview.Tool != "record_workout" || preview.Record.ID != "" || len(preview.Record.Performances) != 7 {
		t.Errorf("preview = %+v", preview)
	}
	// And no row anywhere changed
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("preview_write changed row counts (-before +after):\n%s", diff)
	}
}

func TestA25_TheCommitEchoesTheStoredRecord(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	program := aaron.ImportFixtureProgram(t)

	// When they record Week 1 Day 1
	res := aaron.Call(t, "record_workout", hewntest.Week1Day1().Notes("  good session  ").Build())
	var c workoutCommitted
	decode(t, res, &c)

	// Then the echo is the stored record, with ids
	w := c.Record
	if c.Mode != "committed" || !strings.HasPrefix(w.ID, "wo_") || w.ProgramID == nil || *w.ProgramID != program.ProgramID ||
		w.Session == nil || w.Session.Ordinal != 1 || w.Notes == nil || *w.Notes != "good session" || w.CreatedAt == "" || w.UpdatedAt != w.CreatedAt {
		t.Errorf("record = %+v", w)
	}
	for _, p := range w.Performances {
		if !strings.HasPrefix(p.ID, "prf_") || !strings.HasPrefix(p.Movement.ID, "mov_") {
			t.Errorf("performance %d = %+v", p.Position, p)
		}
	}
	// And get_workout returns it identically
	stored := aaron.Call(t, "get_workout", map[string]any{"workout_id": w.ID})
	var echoed struct {
		Record json.RawMessage `json:"record"`
	}
	if err := json.Unmarshal(res.Structured, &echoed); err != nil {
		t.Fatal(err)
	}
	if string(stored.Structured) != string(echoed.Record) {
		t.Errorf("get_workout\n%s\nwant\n%s", stored.Structured, echoed.Record)
	}

	// And another user cannot see it
	bea := srv.User(t, "Bea")
	if r := bea.Call(t, "get_workout", map[string]any{"workout_id": w.ID}); !r.IsError || !strings.HasPrefix(r.Text, "not_found: workout_id:") {
		t.Errorf("another user's get_workout = %+v", r)
	}
	// And a malformed id is invalid
	if r := aaron.Call(t, "get_workout", map[string]any{"workout_id": program.ProgramID}); !r.IsError ||
		!strings.HasPrefix(r.Text, "invalid_input: workout_id: expected a workout id (wo_…), got prg_…") {
		t.Errorf("get_workout with a program id = %+v", r)
	}
}

func TestA30_RecentWorkoutsAreNewestFirst(t *testing.T) {
	t.Parallel()
	// Given a user who recorded Week 1 Day 1 on the 1st and the 3rd, and Day 2 on the 2nd
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	first := aaron.RecordWorkout(t, hewntest.Week1Day1().Dropped(6, "time").On("2026-10-01").Build())
	day2 := aaron.RecordWorkout(t, hewntest.Week1Day2().On("2026-10-02").Build())
	third := aaron.RecordWorkout(t, hewntest.Week1Day1().On("2026-10-03").Build())

	// When they list recent workouts with a limit of 2
	var list struct {
		Total    int `json:"total"`
		Workouts []struct {
			ID           string   `json:"id"`
			PerformedOn  string   `json:"performed_on"`
			Gym          string   `json:"gym"`
			ProgramID    *string  `json:"program_id"`
			Session      *session `json:"session"`
			Notes        *string  `json:"notes"`
			Performances []struct {
				Slot         *int   `json:"slot"`
				Status       string `json:"status"`
				MovementName string `json:"movement_name"`
				SetCount     int    `json:"set_count"`
			} `json:"performances"`
		} `json:"workouts"`
	}
	aaron.Decode(t, "list_recent_workouts", map[string]any{"limit": 2}, &list)

	// Then they get the newest two, with the total
	if list.Total != 3 || len(list.Workouts) != 2 || list.Workouts[0].ID != third.ID || list.Workouts[1].ID != day2.ID {
		t.Fatalf("list = %+v", list)
	}
	if s := list.Workouts[1].Session; s == nil || s.Ordinal != 2 || list.Workouts[1].Gym != "Home" {
		t.Errorf("second = %+v", list.Workouts[1])
	}
	// And by default five, which here is all three, each summarised per performance
	aaron.Decode(t, "list_recent_workouts", nil, &list)
	if len(list.Workouts) != 3 || list.Workouts[2].ID != first.ID {
		t.Fatalf("default list = %+v", list)
	}
	last := list.Workouts[2].Performances[5]
	if last.Status != "dropped" || last.MovementName != "EZ Bar Preacher Curl" || last.SetCount != 0 || last.Slot == nil || *last.Slot != 6 {
		t.Errorf("dropped summary = %+v", last)
	}
	// And a limit outside 1–20 is invalid
	if r := aaron.Call(t, "list_recent_workouts", map[string]any{"limit": 21}); !r.IsError || !strings.HasPrefix(r.Text, "invalid_input: limit:") {
		t.Errorf("limit 21 = %+v", r)
	}
}

func TestA33_RecordingDay3BeforeDay2LeavesDay2Next(t *testing.T) {
	t.Parallel()
	// Given a user who has done Week 1 Day 1
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	aaron.RecordWorkout(t, hewntest.Week1Day1().Build())

	// When they record Week 1 Day 3, by ordinal
	c := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Week1Day3().Ordinal(3).Build()))

	// Then Week 1 Day 2 is still next, and the effects don't claim otherwise
	if n := c.Position.Next; n == nil || n.Ordinal != 2 || c.Position.CompletedSessions != 2 {
		t.Errorf("position = %+v", c.Position)
	}
	if diff := cmp.Diff([]string{"Records Week 1 Day 3 on " + c.Record.PerformedOn + " at Home", "Completes Week 1 Day 3"}, c.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
	if status, _ := sessionStatus(t, aaron, 2); status != "pending" {
		t.Errorf("Week 1 Day 2 = %s", status)
	}
}

func TestA35_ZeroAndNegativeLoadsAreStoredAndTheUnitDefaults(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)

	// When their pull-ups are bodyweight, then assisted by 20 kg, and their rows are in pounds
	pullUps := append(hewntest.Sets(1, 8, 0), hewntest.Sets(2, 6, -20)...)
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Done(1, pullUps).Done(2, hewntest.Sets(3, 8, 135).With("load_unit", "lb")).Build())

	// Then the loads are stored as given, the unit defaulted to the profile's kg where not given
	w := getWorkout(t, aaron, rec.ID)
	var loads []string
	for _, s := range append(w.Performances[0].Sets, w.Performances[1].Sets[0]) {
		loads = append(loads, itoaf(*s.Load)+" "+*s.LoadUnit)
	}
	if diff := cmp.Diff([]string{"0 kg", "-20 kg", "-20 kg", "135 lb"}, loads); diff != "" {
		t.Errorf("loads (-want +got):\n%s", diff)
	}
	// And a load in another unit than the profile's warns
	if c := committedWorkout(t, rec); !containsAll(strings.Join(c.Warnings, "\n"), "BB Bent Over Row has loads in lb, but the profile's units are kg") {
		t.Errorf("warnings = %q", c.Warnings)
	}

	// When a set has a load unit but no load
	res := aaron.Call(t, "record_workout", hewntest.Week1Day1().Done(1, hewntest.Holds(1, 8).With("load_unit", "kg")).Build())
	// Then it is invalid
	if !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: performances[0].sets[0].load_unit: a load_unit needs a load") {
		t.Errorf("unit without load = %+v", res)
	}
}

func TestA36_ATimedHoldStoresSeconds(t *testing.T) {
	t.Parallel()
	// Given a user at Week 1 Day 3, whose last slot is a side plank held for seconds
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	day3 := func(plank hewntest.SetList) map[string]any { return hewntest.Week1Day3().Done(6, plank).Build() }

	// When they say they held it 40 and 35 seconds a side
	rec := aaron.RecordWorkout(t, day3(append(hewntest.Holds(1, 40).PerSide(), hewntest.Holds(1, 35).PerSide()...)))

	// Then the sets are stored in seconds
	plank := getWorkout(t, aaron, rec.ID).Performances[5]
	if diff := cmp.Diff([]float64{40, 40, 35, 35}, values(plank.Sets)); diff != "" || plank.Sets[0].Unit != "seconds" || plank.Movement.RepUnit != "seconds" {
		t.Errorf("plank = %+v (values -want +got:\n%s)", plank, diff)
	}

	// When a set of it says reps
	res := aaron.Call(t, "record_workout", day3(hewntest.Holds(1, 40).PerSide().With("unit", "reps")))
	// Then it is invalid
	if !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: performances[5].sets[0].unit: Side Plank counts seconds, not reps") {
		t.Errorf("reps on a hold = %+v", res)
	}
}

func TestA43_NullEnumsPassOutputValidation(t *testing.T) {
	t.Parallel()
	// Given a workout with a drop (no movement), done slots (no reason) and a set with no load (no load unit)
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Dropped(5, "time").Done(6, hewntest.Holds(2, 12)).Build())

	// When it is read back by get_workout and list_recent_workouts (a protocol error would fail the call)
	got := aaron.Call(t, "get_workout", map[string]any{"workout_id": rec.ID})
	list := aaron.Call(t, "list_recent_workouts", nil)

	// Then both succeed, and the nulls are explicit
	if got.IsError || list.IsError {
		t.Fatalf("get_workout %+v, list_recent_workouts %+v", got, list)
	}
	for _, want := range []string{`"reason":null`, `"load":null`, `"load_unit":null`, `"movement":null`, `"bodyweight":null`, `"notes":null`} {
		if !strings.Contains(string(got.Structured), want) {
			t.Errorf("get_workout has no %s: %s", want, got.Structured)
		}
	}
}

func itoaf(f float64) string {
	b, _ := json.Marshal(f)
	return string(b)
}

// clock is a time source a scenario can move forward.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func TestA26_UpdateReplacesTheWorkoutByID(t *testing.T) {
	t.Parallel()
	// Given a user who recorded Week 1 Day 1 with the bench press at "8, 8, 8"
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now))
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Done(3, hewntest.Reps(80, 8, 8, 8)).Bodyweight(82).Build())
	before := getWorkout(t, aaron, rec.ID)

	// When, the next morning, they correct the last bench set to 7 and the bodyweight to 81.5
	clk.advance(14 * time.Hour)
	updated := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID,
		hewntest.Week1Day1().Done(3, hewntest.Reps(80, 8, 8, 7)).Bodyweight(81.5).On("2026-10-12").Build()))

	// Then the workout keeps its id and created_at, and updated_at moves on
	w := getWorkout(t, aaron, rec.ID)
	if w.ID != rec.ID || w.CreatedAt != before.CreatedAt || w.CreatedAt != "2026-10-12T18:00:00Z" || w.UpdatedAt != "2026-10-13T08:00:00Z" {
		t.Errorf("id %s created %s updated %s; before created %s", w.ID, w.CreatedAt, w.UpdatedAt, before.CreatedAt)
	}
	// And its performances, sets and bodyweight are the corrected ones
	if diff := cmp.Diff([]float64{8, 8, 7}, values(w.Performances[2].Sets)); diff != "" {
		t.Errorf("bench (-want +got):\n%s", diff)
	}
	if w.Bodyweight == nil || w.Bodyweight.Value != 81.5 || srv.RowCounts(t)["bodyweight_entries"] != 1 {
		t.Errorf("bodyweight = %+v, entries %d", w.Bodyweight, srv.RowCounts(t)["bodyweight_entries"])
	}
	// And the effects say what changed, without claiming a new completion
	want := []string{
		"Updates workout " + rec.ID + ": Week 1 Day 1 on 2026-10-12 at Home",
		"Changes slot 3 Flat BB Bench Press: set 3 8 → 7",
		"Changes bodyweight from 82 kg to 81.5 kg",
	}
	if diff := cmp.Diff(want, updated.Effects); diff != "" || len(updated.Warnings) != 0 {
		t.Errorf("effects (-want +got):\n%s\nwarnings %q", diff, updated.Warnings)
	}
	if status, n := sessionStatus(t, aaron, 1); status != "completed" || n != 1 {
		t.Errorf("Week 1 Day 1 = %s with %d workouts", status, n)
	}

	// When they update an id that isn't theirs, or isn't a workout id
	bea := srv.User(t, "Bea")
	args := hewntest.Week1Day1().Build()
	args["workout_id"] = rec.ID
	for _, res := range []hewntest.Result{bea.Preview(t, "update_workout", args), bea.Call(t, "update_workout", args)} {
		// Then it is not_found
		if !res.IsError || !strings.HasPrefix(res.Text, "not_found: workout_id:") {
			t.Errorf("another user's update = %+v", res)
		}
	}
	args["workout_id"] = "mov_" + strings.Repeat("0", 26)
	if res := aaron.Call(t, "update_workout", args); !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: workout_id: expected a workout id (wo_…), got mov_…") {
		t.Errorf("update with a movement id = %+v", res)
	}
}

func TestA26_ANextDayCorrectionKeepsTheDateAndSaysWhatItRemoves(t *testing.T) {
	t.Parallel()
	// Given a user who recorded Week 1 Day 1 one evening, without a date, with their bodyweight
	clk := &clock{t: time.Date(2026, 10, 10, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now))
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Done(3, hewntest.Reps(80, 8, 8, 8)).Bodyweight(82.5).Build())

	// When, the next morning, they correct the bench without a date and without the bodyweight
	clk.advance(15 * time.Hour)
	updated := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, hewntest.Week1Day1().Done(3, hewntest.Reps(80, 8, 8, 7)).Build()))

	// Then the workout keeps the date it was done, and the effects say the bodyweight goes
	if updated.Record.PerformedOn != "2026-10-10" {
		t.Errorf("performed_on = %s, want 2026-10-10", updated.Record.PerformedOn)
	}
	want := []string{
		"Updates workout " + rec.ID + ": Week 1 Day 1 on 2026-10-10 at Home",
		"Changes slot 3 Flat BB Bench Press: set 3 8 → 7",
		"Removes the bodyweight recorded with it (82.5 kg)",
	}
	if diff := cmp.Diff(want, updated.Effects); diff != "" || len(updated.Warnings) != 0 {
		t.Errorf("effects (-want +got):\n%s\nwarnings %q", diff, updated.Warnings)
	}
	if updated.Record.Bodyweight != nil || srv.RowCounts(t)["bodyweight_entries"] != 0 {
		t.Errorf("bodyweight = %+v, entries %d", updated.Record.Bodyweight, srv.RowCounts(t)["bodyweight_entries"])
	}

	// When they move it to another date
	moved := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, hewntest.Week1Day1().Done(3, hewntest.Reps(80, 8, 8, 7)).On("2026-10-09").Build()))

	// Then the effects say the date changes
	want = []string{
		"Updates workout " + rec.ID + ": Week 1 Day 1 on 2026-10-09 at Home",
		"Changes the date from 2026-10-10 to 2026-10-09",
	}
	if diff := cmp.Diff(want, moved.Effects); diff != "" || moved.Record.PerformedOn != "2026-10-09" {
		t.Errorf("effects (-want +got):\n%s\nperformed_on %s", diff, moved.Record.PerformedOn)
	}
}

func TestA26_ACorrectionKeepsItsDateAfterTheTimezoneMovesWest(t *testing.T) {
	t.Parallel()
	// Given a user in UTC who recorded Week 1 Day 1 without a date at 09:30 UTC on 24 October
	clk := &clock{t: time.Date(2026, 10, 24, 9, 30, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Build())
	// And who then flew to Pago Pago, where it is still the 23rd
	decode(t, aaron.Call(t, "update_profile", map[string]any{"mode": "append", "timezone": "Pacific/Pago_Pago"}), &profileCommitted{})

	// When they correct the bench without a date
	updated := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, hewntest.Week1Day1().Done(3, hewntest.Reps(80, 6, 6, 5)).Build()))
	// Then the workout keeps the 24th, which is not the future for a workout already dated it
	want := []string{
		"Updates workout " + rec.ID + ": Week 1 Day 1 on 2026-10-24 at Home",
		"Changes slot 3 Flat BB Bench Press: set 3 6 → 5",
	}
	if diff := cmp.Diff(want, updated.Effects); diff != "" || updated.Record.PerformedOn != "2026-10-24" {
		t.Errorf("effects (-want +got):\n%s\nperformed_on %s", diff, updated.Record.PerformedOn)
	}

	// When they correct it again, giving the date it already has
	again := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, hewntest.Week1Day1().Done(3, hewntest.Reps(80, 6, 6, 5)).On("2026-10-24").Build()))
	// Then that is accepted too
	if again.Record.PerformedOn != "2026-10-24" {
		t.Errorf("performed_on = %s, want 2026-10-24", again.Record.PerformedOn)
	}

	// When they move it to the 25th, or record a new workout on the 24th
	moved := hewntest.Week1Day1().On("2026-10-25").Build()
	moved["workout_id"] = rec.ID
	for _, res := range []hewntest.Result{
		aaron.Call(t, "update_workout", moved),
		aaron.Call(t, "record_workout", hewntest.Week1Day2().On("2026-10-24").Build()),
	} {
		// Then a date after today in their timezone is still the future
		if !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: performed_on: 2026-10-2") ||
			!strings.Contains(res.Text, "is in the future: today is 2026-10-23 in Pacific/Pago_Pago") {
			t.Errorf("a future date = %+v", res)
		}
	}
}

func TestA26_ACorrectionsEffectsSayWhatChanged(t *testing.T) {
	t.Parallel()
	// Given a user who recorded Week 1 Day 1 at City Gym: the row swapped for a cable row (equipment busy),
	// the curls dropped (time), bench "8, 8, 8 at 80", planks added, and a bodyweight of 82.5
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	recap := func() *hewntest.WorkoutBuilder {
		return hewntest.Week1Day1().Gym("City Gym").Bodyweight(82.5).On("2026-10-01").
			Swapped(2, hewntest.Movement().Name("Seated D-Handle Cable Row"), "equipment_busy", hewntest.Reps(55, 10, 10, 9)).
			Done(3, hewntest.Reps(80, 8, 8, 8)).
			Dropped(6, "time")
	}
	plank := hewntest.Movement().Name("Plank")
	rec := aaron.RecordWorkout(t, recap().Added(plank, "preference", hewntest.Holds(2, 60)).Build())
	update := func(w *hewntest.WorkoutBuilder) []string {
		t.Helper()
		args := w.Build()
		args["workout_id"] = rec.ID
		var pre workoutPreview
		decode(t, aaron.Preview(t, "update_workout", args), &pre)
		return pre.Effects
	}
	header := "Updates workout " + rec.ID + ": Week 1 Day 1 on 2026-10-01 at "

	// When the correction is "the last bench set was 7"
	got := update(recap().Done(3, hewntest.Reps(80, 8, 8, 7)).Added(plank, "preference", hewntest.Holds(2, 60)))
	// Then the effects say that and only that: the swap, the drop and the plank are not restated, and the bodyweight is kept
	want := []string{header + "City Gym", "Changes slot 3 Flat BB Bench Press: set 3 8 → 7", "Keeps bodyweight 82.5 kg"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("one set (-want +got):\n%s", diff)
	}

	// When a correction changes the gym, a load, the number of sets, the drop's reason, undoes the swap,
	// changes the plank and the bodyweight, and notes the workout
	got = update(recap().Gym("Home").Bodyweight(83).Notes("felt strong").
		Done(2, hewntest.Reps(60, 8, 8, 8)).
		Done(3, hewntest.Reps(80, 8, 8, 8, 6)).
		Done(5, hewntest.Reps(22.5, 15, 15)).
		Dropped(6, "preference").
		Added(plank, "other", hewntest.Holds(2, 45)))
	// Then each change is said once, slot by slot
	want = []string{
		header + "Home",
		"Changes the gym from City Gym to Home",
		"Adds a note to the workout",
		"Changes slot 2 BB Bent Over Row: swapped for Seated D-Handle Cable Row (equipment_busy) → done",
		"Changes slot 3 Flat BB Bench Press: adds set 4 6 at 80 kg",
		"Changes slot 5 Cable Face Pulls: set 1 20 kg → 22.5 kg, set 2 20 kg → 22.5 kg",
		"Changes slot 6 EZ Bar Preacher Curl: dropped (time) → dropped (preference)",
		"Changes added Plank: added (preference) → added (other), set 1 60 s → 45 s, set 2 60 s → 45 s",
		"Changes bodyweight from 82.5 kg to 83 kg",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("many changes (-want +got):\n%s", diff)
	}

	// When the correction drops the plank and changes nothing else
	got = update(recap())
	// Then it says the plank goes
	want = []string{header + "City Gym", "Removes added Plank (preference)", "Keeps bodyweight 82.5 kg"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("plank removed (-want +got):\n%s", diff)
	}

	// When the "correction" is the stored workout as it is
	got = update(recap().Added(plank, "preference", hewntest.Holds(2, 60)))
	// Then the effects say nothing changes
	want = []string{header + "City Gym", "Changes nothing: the recap matches the stored workout", "Keeps bodyweight 82.5 kg"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("no change (-want +got):\n%s", diff)
	}
}

func TestA26_UpdateCanMoveAWorkoutToAnotherSession(t *testing.T) {
	t.Parallel()
	// Given a user who recorded Week 1 Day 3 by mistake, meaning Day 2
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	aaron.RecordWorkout(t, hewntest.Week1Day1().Build())
	wrong := aaron.RecordWorkout(t, hewntest.Week1Day3().Build())

	// When they correct it to Week 1 Day 2
	moved := committedWorkout(t, aaron.UpdateWorkout(t, wrong.ID, hewntest.Week1Day2().Build()))

	// Then Day 3 becomes incomplete again, Day 2 is complete, and Day 3 is next
	want := []string{
		"Updates workout " + wrong.ID + ": Week 1 Day 2 on " + moved.Record.PerformedOn + " at Home",
		"Moves it from Week 1 Day 3 to Week 1 Day 2",
		"Week 1 Day 3 becomes incomplete again",
		"Completes Week 1 Day 2",
		"Next session becomes Week 1 Day 3",
	}
	if diff := cmp.Diff(want, moved.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
	if n := moved.Position.Next; n == nil || n.Ordinal != 3 {
		t.Errorf("position = %+v", moved.Position)
	}
	if s, _ := sessionStatus(t, aaron, 3); s != "pending" {
		t.Errorf("Week 1 Day 3 = %s", s)
	}
}

func TestA22_AWorkoutForASkippedOrResumedPastSessionWarns(t *testing.T) {
	t.Parallel()
	// Given a user who resumed the reference program at Week 1 Day 2, then skipped that session
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": hewntest.FixtureProgram(t), "resume_at": map[string]any{"week": 1, "day": 2}})
	if res := aaron.Call(t, "skip_session", map[string]any{"session": map[string]any{"week": 1, "day": 2}}); res.IsError {
		t.Fatal(res.Text)
	}

	// When they record Week 1 Day 1, from before the resume point
	before := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Week1Day1().Build()))

	// Then the preview and the commit warn that it already counted
	want := []string{"Week 1 Day 1 is before the resume point, so it already counted as complete; this workout is a repeat"}
	if diff := cmp.Diff(want, before.Warnings); diff != "" {
		t.Errorf("before the resume point: warnings (-want +got):\n%s", diff)
	}

	// When they record the skipped Week 1 Day 2
	skipped := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().Session(1, 2).Done(1, hewntest.Sets(3, 5, 100)).
		Dropped(2, "time").Dropped(3, "time").Dropped(4, "time").Dropped(5, "time").Dropped(6, "time").Build()))

	// Then the preview and the commit warn that it is skipped
	want = []string{"Week 1 Day 2 is marked skipped; the workout is recorded against it all the same and the skip stays"}
	if diff := cmp.Diff(want, skipped.Warnings); diff != "" {
		t.Errorf("skipped: warnings (-want +got):\n%s", diff)
	}
}

func TestA27_ADuplicateWarnsAndDeletingItRecomputesCompletion(t *testing.T) {
	t.Parallel()
	// Given a user who recorded Week 1 Day 1 today
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	first := aaron.RecordWorkout(t, hewntest.Week1Day1().On("2026-10-10").Build())

	// When the same recap is previewed again for the same date
	args := hewntest.Week1Day1().On("2026-10-10").Build()
	var preview workoutPreview
	decode(t, aaron.Preview(t, "record_workout", args), &preview)

	// Then the preview warns that it may be a duplicate
	if !containsAll(strings.Join(preview.Warnings, "\n"), "there is already a workout for Week 1 Day 1 on 2026-10-10 ("+first.ID+"); this may be a duplicate") {
		t.Errorf("warnings = %q", preview.Warnings)
	}

	// When it is written anyway, then the duplicate is deleted
	dup := aaron.RecordWorkout(t, args)
	deleted := committedWorkout(t, aaron.DeleteWorkout(t, dup.ID))

	// Then the effects say what went, and the session stays complete through the first workout
	if diff := cmp.Diff([]string{"Deletes workout " + dup.ID + ": Week 1 Day 1 on 2026-10-10 at Home"}, deleted.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
	if deleted.Record.ID != dup.ID || len(deleted.Record.Performances) != 6 {
		t.Errorf("deleted record = %+v", deleted.Record)
	}
	if s, n := sessionStatus(t, aaron, 1); s != "completed" || n != 1 {
		t.Errorf("Week 1 Day 1 = %s with %d workouts", s, n)
	}

	// When the first is deleted too
	last := committedWorkout(t, aaron.DeleteWorkout(t, first.ID))

	// Then the session becomes incomplete again, and is next
	want := []string{
		"Deletes workout " + first.ID + ": Week 1 Day 1 on 2026-10-10 at Home",
		"Week 1 Day 1 becomes incomplete again",
		"Next session becomes Week 1 Day 1",
	}
	if diff := cmp.Diff(want, last.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
	if n := last.Position.Next; n == nil || n.Ordinal != 1 || last.Position.CompletedSessions != 0 {
		t.Errorf("position = %+v", last.Position)
	}
	// And nothing of either workout is left
	if counts := srv.RowCounts(t); counts["workouts"] != 0 || counts["performances"] != 0 || counts["sets"] != 0 {
		t.Errorf("row counts = %v", counts)
	}
	// And deleting it again is not_found
	if res := aaron.Call(t, "delete_workout", map[string]any{"workout_id": first.ID}); !res.IsError || !strings.HasPrefix(res.Text, "not_found: workout_id:") {
		t.Errorf("second delete = %+v", res)
	}
}

func TestA27_ACorrectionOntoAnotherWorkoutsDateWarns(t *testing.T) {
	t.Parallel()
	// Given a user who recorded Week 1 Day 1 on the 10th, and again on the 11th
	clk := &clock{t: time.Date(2026, 10, 10, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	first := aaron.RecordWorkout(t, hewntest.Week1Day1().Build())
	clk.advance(24 * time.Hour)
	second := aaron.RecordWorkout(t, hewntest.Week1Day1().Build())

	// When they correct the second's date to the 10th
	c := committedWorkout(t, aaron.UpdateWorkout(t, second.ID, hewntest.Week1Day1().On("2026-10-10").Build()))

	// Then the preview and the commit warn that it is a repeat, and may be a duplicate of the first
	want := []string{
		"Week 1 Day 1 already has a workout, so this one is a repeat",
		"there is already a workout for Week 1 Day 1 on 2026-10-10 (" + first.ID + "); this may be a duplicate",
	}
	if diff := cmp.Diff(want, c.Warnings); diff != "" {
		t.Errorf("warnings (-want +got):\n%s", diff)
	}
}

func TestA20_DeletingAWorkoutDeletesItsBodyweight(t *testing.T) {
	t.Parallel()
	// Given a user who recorded a workout with a bodyweight
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Bodyweight(82.4).Build())

	// When they delete the workout
	deleted := committedWorkout(t, aaron.DeleteWorkout(t, rec.ID))

	// Then the bodyweight entry goes with it, and the effects say so
	if n := srv.RowCounts(t)["bodyweight_entries"]; n != 0 {
		t.Errorf("bodyweight entries = %d, want 0", n)
	}
	if !containsAll(strings.Join(deleted.Effects, "\n"), "Deletes the bodyweight recorded with it (82.4 kg)") {
		t.Errorf("effects = %q", deleted.Effects)
	}
}

func TestA24_PreviewingAnUpdateOrADeleteWritesNothing(t *testing.T) {
	t.Parallel()
	// Given a user with a recorded workout
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Bodyweight(80).Build())
	before := srv.RowCounts(t)

	// When they preview an update that creates a movement and a delete
	update := hewntest.Week1Day1().Dropped(6, "time").
		Added(hewntest.Movement().Create("Sled Push").RepUnit("reps").Laterality("bilateral"), "other", hewntest.Sets(2, 20, 100)).Build()
	update["workout_id"] = rec.ID
	var up, del workoutPreview
	decode(t, aaron.Preview(t, "update_workout", update), &up)
	decode(t, aaron.Preview(t, "delete_workout", map[string]any{"workout_id": rec.ID}), &del)

	// Then the previews describe the changes
	if len(up.Record.Performances) != 7 || !containsAll(strings.Join(up.Effects, "\n"), "Creates movement Sled Push (unlinked)") {
		t.Errorf("update preview = %+v", up)
	}
	if del.Record.ID != rec.ID || !strings.HasPrefix(strings.Join(del.Effects, "\n"), "Deletes workout "+rec.ID) {
		t.Errorf("delete preview = %+v", del)
	}
	// And no row changed
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("preview_write changed row counts (-before +after):\n%s", diff)
	}
}

func TestA47_AOneOffRecordsWithNoProgram(t *testing.T) {
	t.Parallel()
	// Given a new user with no program
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")

	// When they record what they freestyled, with no session: bench "8, 8, 7 at 80", and planks with a reason
	rec := aaron.RecordWorkout(t, hewntest.Workout().
		Did(hewntest.Movement().Name("Flat BB Bench Press"), hewntest.Reps(80, 8, 8, 7)).
		Added(hewntest.Movement().Name("Plank"), "preference", hewntest.Holds(2, 60)).
		Build())
	c := committedWorkout(t, rec)

	// Then it answers no session, and every performance is added work with no slot; a reason is optional
	if c.Record.Session != nil || c.Record.ProgramID != nil {
		t.Errorf("session %+v, program %v", c.Record.Session, c.Record.ProgramID)
	}
	type row struct {
		Slot     *int
		Status   string
		Movement string
		Reason   string
		Sets     int
	}
	var got []row
	for _, p := range c.Record.Performances {
		r := row{Slot: p.Slot, Status: p.Status, Movement: p.Movement.Name, Sets: len(p.Sets)}
		if p.Reason != nil {
			r.Reason = *p.Reason
		}
		got = append(got, r)
	}
	want := []row{{nil, "added", "Flat BB Bench Press", "", 3}, {nil, "added", "Plank", "preference", 2}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("performances (-want +got):\n%s", diff)
	}
	// And the effects say it is a one-off, and there is no program to move
	wantEffects := []string{
		"Records a one-off workout on 2026-10-12 at Home",
		"Adds Flat BB Bench Press",
		"Adds Plank (preference)",
		"Creates movement Flat BB Bench Press (linked to library flat-bb-bench-press)",
		"Creates movement Plank (linked to library plank)",
	}
	if diff := cmp.Diff(wantEffects, c.Effects); diff != "" || len(c.Warnings) != 0 {
		t.Errorf("effects (-want +got):\n%s\nwarnings %q", diff, c.Warnings)
	}
	if p := c.Position; p.Next != nil || p.CompletedSessions != 0 || p.TotalSessions != 0 || p.ProgramComplete {
		t.Errorf("position = %+v", p)
	}

	// And its history is the movement's: progression shows it, with no session
	var prog progression
	aaron.Decode(t, "get_progression", map[string]any{"name": "Flat BB Bench Press"}, &prog)
	if len(prog.Performances) != 1 || prog.Performances[0].WorkoutID != rec.ID || prog.Performances[0].Session != nil || prog.Performances[0].ProgramID != nil {
		t.Errorf("progression = %+v", prog.Performances)
	}
}

func TestA47_AOneOffLeavesTheProgramWhereItWas(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)

	// When they go off-plan at City Gym and record a one-off with the bench press, Week 1 Day 1's slot 3
	rec := aaron.RecordWorkout(t, hewntest.Workout().Gym("City Gym").
		Did(hewntest.Movement().Name("Flat BB Bench Press"), hewntest.Reps(80, 8, 8, 7)).Build())
	c := committedWorkout(t, rec)

	// Then the program has not moved: Week 1 Day 1 is still next, and no effect says otherwise
	if p := c.Position; p.Next == nil || p.Next.Ordinal != 1 || p.CompletedSessions != 0 || p.TotalSessions != 90 {
		t.Errorf("position = %+v", p)
	}
	wantEffects := []string{"Records a one-off workout on 2026-10-12 at City Gym", "Adds Flat BB Bench Press"}
	if diff := cmp.Diff(wantEffects, c.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}

	// And the session read shows it as the bench slot's last performance, with its gym and no session
	var read sessionRead
	aaron.Decode(t, "get_next_session", nil, &read)
	if read.Session == nil || read.Session.Ordinal != 1 {
		t.Fatalf("session read = %+v", read.Session)
	}
	last := read.Session.Slots[2].LastPerformances
	if len(last) != 1 || last[0].WorkoutID != rec.ID || last[0].Session != nil || last[0].Gym != "City Gym" {
		t.Errorf("bench last performances = %+v", last)
	}

	// When they record another one-off the same day, of a different movement
	second := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().
		Did(hewntest.Movement().Name("Plank"), hewntest.Holds(2, 60)).Build()))

	// Then nothing warns: two one-offs of different lifts on a day are no duplicate
	if len(second.Warnings) != 0 {
		t.Errorf("warnings = %q, want none", second.Warnings)
	}

	// When they record the plank again
	third := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().
		Did(hewntest.Movement().Name("Plank"), hewntest.Holds(2, 60)).Build()))

	// Then it warns that it may be a duplicate of the one with the same movement
	wantWarnings := []string{"there is already a one-off workout on 2026-10-12 (" + second.Record.ID + "); this may be a duplicate"}
	if diff := cmp.Diff(wantWarnings, third.Warnings); diff != "" {
		t.Errorf("warnings (-want +got):\n%s", diff)
	}

	// When they record it a third time
	fourth := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().
		Did(hewntest.Movement().Name("Plank"), hewntest.Holds(1, 45)).Build()))

	// Then one warning counts the others and names the latest, however many there are
	wantWarnings = []string{"there are already 2 one-off workouts on 2026-10-12 (the latest " + third.Record.ID + "); this may be a duplicate"}
	if diff := cmp.Diff(wantWarnings, fourth.Warnings); diff != "" {
		t.Errorf("warnings (-want +got):\n%s", diff)
	}

	// And a one-off with a performance for a slot is refused: a one-off has no slots
	res := aaron.Call(t, "record_workout", hewntest.Workout().Done(1, hewntest.Sets(3, 8, 60)).Build())
	if !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: performances[0].status: a one-off workout has no slots, so every performance is added") {
		t.Errorf("one-off with a slot = %+v", res)
	}
}

func TestA47_AOneOffCorrectedOntoAnothersDateWarns(t *testing.T) {
	t.Parallel()
	// Given a user who recorded a one-off with the plank on the 10th, and one with the plank and the pull-up on the 11th
	clk := &clock{t: time.Date(2026, 10, 11, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	plank, pullUp := hewntest.Movement().Name("Plank"), hewntest.Movement().Name("Pull Up")
	first := aaron.RecordWorkout(t, hewntest.Workout().On("2026-10-10").Did(plank, hewntest.Holds(2, 60)).Build())
	both := hewntest.Workout().Did(plank, hewntest.Holds(2, 45)).Did(pullUp, hewntest.Holds(3, 8))
	second := aaron.RecordWorkout(t, both.On("2026-10-11").Build())

	// When they correct the second's date to the 10th
	c := committedWorkout(t, aaron.UpdateWorkout(t, second.ID, both.On("2026-10-10").Build()))

	// Then the preview and the commit warn that it may be a duplicate of the first, which shares the plank
	want := []string{"there is already a one-off workout on 2026-10-10 (" + first.ID + "); this may be a duplicate"}
	if diff := cmp.Diff(want, c.Warnings); diff != "" {
		t.Errorf("warnings (-want +got):\n%s", diff)
	}
}

func TestA47_AOneOffsPerformancesMayLeaveOutTheirStatus(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	bench := hewntest.Movement().Name("Flat BB Bench Press")

	// When they record a one-off whose performances give no status: bench "8, 8, 7 at 80", and pull-ups 3 × 8
	rec := aaron.RecordWorkout(t, hewntest.Workout().
		Perf(map[string]any{"movement": bench.Ref(), "sets": hewntest.Reps(80, 8, 8, 7)}).
		Perf(map[string]any{"movement": hewntest.Movement().Name("Pull Up").Ref(), "sets": hewntest.Holds(3, 8)}).
		Build())
	c := committedWorkout(t, rec)

	// Then each is stored as added work, as if it had said so, in the preview and the commit
	var got []string
	for _, p := range c.Record.Performances {
		got = append(got, p.Status+" "+p.Movement.Name)
	}
	if diff := cmp.Diff([]string{"added Flat BB Bench Press", "added Pull Up"}, got); diff != "" {
		t.Errorf("performances (-want +got):\n%s", diff)
	}
	wantEffects := []string{"Records a one-off workout on 2026-10-12 at Home", "Adds Flat BB Bench Press", "Adds Pull Up"}
	if diff := cmp.Diff(wantEffects, c.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}

	// When they correct the one-off, still giving no status
	updated := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, hewntest.Workout().
		Perf(map[string]any{"movement": bench.Ref(), "sets": hewntest.Reps(80, 8, 8, 8)}).Build()))
	// Then the correction is a one-off of added work too
	if w := updated.Record; w.Session != nil || len(w.Performances) != 1 || w.Performances[0].Status != "added" {
		t.Errorf("correction = %+v", w)
	}

	// When a recap against Week 1 Day 1 leaves a slot's status out, in a preview, a recap or a correction
	noStatus := hewntest.Week1Day1().Perf(map[string]any{"slot": 1, "sets": hewntest.Sets(3, 6, 0)})
	day1 := aaron.RecordWorkout(t, hewntest.Week1Day1().Build())
	correction := noStatus.Build()
	correction["workout_id"] = day1.ID
	for name, res := range map[string]hewntest.Result{
		"preview":    aaron.Preview(t, "record_workout", noStatus.Build()),
		"recap":      aaron.Call(t, "record_workout", noStatus.Build()),
		"correction": aaron.Call(t, "update_workout", correction),
	} {
		// Then it is refused, naming the statuses a slot's performance takes
		want := "invalid_input: performances[0].status: a performance against a session needs its status"
		if !res.IsError || !strings.HasPrefix(res.Text, want) || !strings.Contains(res.Text, "Next: give done, swapped or dropped for a slot's work, or added for work with no slot") {
			t.Errorf("%s with no status = %+v, want %s… Next: …", name, res, want)
		}
	}
}

func TestA48_ACorrectionKeepsTheWorkoutsKind(t *testing.T) {
	t.Parallel()
	// Given a user on the reference program with a one-off and a Week 1 Day 1 workout
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	bench := hewntest.Movement().Name("Flat BB Bench Press")
	oneOff := aaron.RecordWorkout(t, hewntest.Workout().Did(bench, hewntest.Reps(80, 8, 8, 7)).Build())
	day1 := aaron.RecordWorkout(t, hewntest.Week1Day1().Build())

	// When they try to correct the one-off into Week 1 Day 1
	args := hewntest.Week1Day1().Build()
	args["workout_id"] = oneOff.ID
	for _, res := range []hewntest.Result{aaron.Preview(t, "update_workout", args), aaron.Call(t, "update_workout", args)} {
		// Then it is refused: a one-off stays a one-off
		if !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: session: workout "+oneOff.ID+" is a one-off, so it can't answer a session") {
			t.Errorf("one-off moved to a session = %+v", res)
		}
	}

	// When they correct the Week 1 Day 1 workout with no session
	args = hewntest.Workout().Did(bench, hewntest.Reps(80, 8, 8, 8)).Build()
	args["workout_id"] = day1.ID
	for _, res := range []hewntest.Result{aaron.Preview(t, "update_workout", args), aaron.Call(t, "update_workout", args)} {
		// Then it is refused: it answers a session and keeps answering one
		if !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: session: workout "+day1.ID+" answers Week 1 Day 1: give its session") {
			t.Errorf("session workout made a one-off = %+v", res)
		}
	}

	// When they correct the one-off's last bench set to 8 and add the planks they forgot
	updated := committedWorkout(t, aaron.UpdateWorkout(t, oneOff.ID, hewntest.Workout().
		Did(bench, hewntest.Reps(80, 8, 8, 8)).
		Did(hewntest.Movement().Name("Plank"), hewntest.Holds(2, 60)).Build()))

	// Then its performances are replaced and it is still a one-off
	w := getWorkout(t, aaron, oneOff.ID)
	if w.Session != nil || len(w.Performances) != 2 {
		t.Fatalf("workout = %+v", w)
	}
	if diff := cmp.Diff([]float64{8, 8, 8}, values(w.Performances[0].Sets)); diff != "" {
		t.Errorf("bench (-want +got):\n%s", diff)
	}
	// And the effects say what changed
	want := []string{
		"Updates workout " + oneOff.ID + ": a one-off workout on 2026-10-12 at Home",
		"Changes added Flat BB Bench Press: set 3 7 → 8",
		"Adds Plank",
		"Creates movement Plank (linked to library plank), in the plank family with your Plank - Long Lever (" +
			movementNamed(t, aaron, "Plank - Long Lever").ID + ") and Plank - With Shoulder Tap (" + movementNamed(t, aaron, "Plank - With Shoulder Tap").ID + ")",
	}
	if diff := cmp.Diff(want, updated.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
	// And it is not taken for a duplicate of itself
	if len(updated.Warnings) != 0 {
		t.Errorf("warnings = %q", updated.Warnings)
	}
}

func TestA55_ARecapHasAtLeastOnePerformanceAndIsNotRunaway(t *testing.T) {
	t.Parallel()
	// Given a user on the reference program with a one-off recorded
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	plank := hewntest.Movement().Name("Plank")
	oneOff := aaron.RecordWorkout(t, hewntest.Workout().Did(plank, hewntest.Holds(2, 60)).Build())
	before := srv.RowCounts(t)

	// When a recap has no performances, or a runaway one has thousands of sets or performances
	// (a session's recap with none is refused for its missing slots, as A18 says)
	const empty = "invalid_input: performances: a workout needs at least one performance"
	null := hewntest.Workout().Build()
	null["performances"] = nil
	runaway := hewntest.Workout()
	for range 2000 {
		runaway.Did(plank, hewntest.Holds(1, 60))
	}
	emptyUpdate := hewntest.Workout().Build()
	emptyUpdate["workout_id"] = oneOff.ID
	for name, tc := range map[string]struct {
		tool string
		args map[string]any
		want string
	}{
		"a one-off with no performances":           {"record_workout", hewntest.Workout().Build(), empty},
		"a one-off with null performances":         {"record_workout", null, empty},
		"a session's recap with no performances":   {"record_workout", hewntest.Workout().Session(1, 1).Build(), "invalid_input: performances: Week 1 Day 1 has 6 slots missing from the recap"},
		"a correction that empties a one-off":      {"update_workout", emptyUpdate, empty},
		"5,000 sets in one performance":            {"record_workout", hewntest.Workout().Did(plank, hewntest.Holds(5000, 60)).Build(), "invalid_input: performances[0].sets: the performance has 5000 sets; the limit is 50"},
		"2,000 performances in one workout":        {"record_workout", runaway.Build(), "invalid_input: performances: the workout has 2000 performances; the limit is 50"},
		"a session's recap with 51 sets in a slot": {"record_workout", hewntest.Week1Day1().Done(3, hewntest.Sets(51, 6, 80)).Build(), "invalid_input: performances[2].sets: the performance has 51 sets; the limit is 50"},
	} {
		// Then preview and commit both refuse it, naming the field
		for _, res := range []hewntest.Result{aaron.Preview(t, tc.tool, tc.args), aaron.Call(t, tc.tool, tc.args)} {
			if !res.IsError || !strings.HasPrefix(res.Text, tc.want) {
				t.Errorf("%s: error %v, %.300s; want %s", name, res.IsError, res.Text, tc.want)
			}
		}
	}
	// And nothing is stored
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("refused recaps changed row counts (-before +after):\n%s", diff)
	}
}

func TestA56_UnlikelyValuesWarnAndAreStoredAsGiven(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program on 24 October 2026, with units in kg
	clk := &clock{t: time.Date(2026, 10, 24, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)

	// When a recap of Week 1 Day 1 is dated 1900-01-01, benches 1e300 kg and weighs in at 1000 kg
	c := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Week1Day1().On("1900-01-01").
		Done(3, hewntest.Sets(3, 6, 1e300)).Bodyweight(1000).Build()))

	// Then preview and commit warn about each, and the workout is stored as given
	want := []string{
		"the workout is dated 1900-01-01, more than a year before today (2026-10-24); the date may be a mistake",
		"Flat BB Bench Press has a load over 500 kg; the value or its unit may be a mistake",
		"bodyweight 1000 kg is outside 30–300 kg; the value or its unit may be a mistake",
	}
	if diff := cmp.Diff(want, c.Warnings); diff != "" {
		t.Errorf("warnings (-want +got):\n%s", diff)
	}
	if l := c.Record.Performances[2].Sets[0].Load; c.Record.PerformedOn != "1900-01-01" || l == nil || *l != 1e300 || c.Record.Bodyweight == nil || c.Record.Bodyweight.Value != 1000 {
		t.Errorf("stored %s, bench load %v, bodyweight %+v", c.Record.PerformedOn, l, c.Record.Bodyweight)
	}

	// When a one-off today has a 1200 lb deadlift and a 50 lb bodyweight
	c = committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().
		Did(hewntest.Movement().Name("Deadlift"), hewntest.Reps(1200, 5).With("load_unit", "lb")).Bodyweight(50, "lb").Build()))

	// Then the warnings give the limits in pounds
	want = []string{
		"Deadlift has loads in lb, but the profile's units are kg",
		"Deadlift has a load over 1100 lb; the value or its unit may be a mistake",
		"bodyweight 50 lb is outside 66–660 lb; the value or its unit may be a mistake",
	}
	if diff := cmp.Diff(want, c.Warnings); diff != "" {
		t.Errorf("warnings (-want +got):\n%s", diff)
	}
}

func TestA64_ARecapNamingItsProgramIsRefusedOnceAnotherIsActive(t *testing.T) {
	t.Parallel()
	// Given a user who previewed Week 1 Day 1 of the reference program
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	weekly := aaron.ImportFixtureProgram(t)
	var pre workoutPreview
	decode(t, aaron.Preview(t, "record_workout", hewntest.Week1Day1().Build()), &pre)
	if pre.Record.ProgramID == nil || *pre.Record.ProgramID != weekly.ProgramID {
		t.Fatalf("preview program_id = %v, want %s", pre.Record.ProgramID, weekly.ProgramID)
	}
	// And then, on another device, imported a rotation that replaced it
	rotation := aaron.ImportProgram(t, map[string]any{"markdown": pushPullLegs().Markdown()})
	before := srv.RowCounts(t)

	// When they say yes, and the recap passes the preview's program_id
	args := hewntest.Week1Day1().ProgramID(weekly.ProgramID).Build()
	for _, res := range []hewntest.Result{aaron.Preview(t, "record_workout", args), aaron.Call(t, "record_workout", args)} {
		// Then the preview and the commit refuse it: the program it was previewed against is no longer active
		want := `conflict: program_id: the active program is now "Freestyle" (` + rotation.ProgramID + `), not ` + weekly.ProgramID +
			`. Nothing was changed. Next: preview again`
		if !res.IsError || res.Text != want {
			t.Errorf("stale program_id = %v %q\nwant %q", res.IsError, res.Text, want)
		}
	}
	// And nothing is stored
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("refused recap changed row counts (-before +after):\n%s", diff)
	}

	// When a recap of the rotation's Push names the rotation
	c := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().Ordinal(1).ProgramID(rotation.ProgramID).
		Done(1, hewntest.Reps(80, 8, 8, 7)).Build()))

	// Then it is stored against the rotation's session
	if c.Record.ProgramID == nil || *c.Record.ProgramID != rotation.ProgramID || c.Record.Session == nil || c.Record.Session.Ordinal != 1 {
		t.Errorf("stored program %v, session %+v", c.Record.ProgramID, c.Record.Session)
	}
}

func TestA64_AOneOffHasNoProgramToName(t *testing.T) {
	t.Parallel()
	// Given a user on the reference program
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	weekly := aaron.ImportFixtureProgram(t)
	plank := hewntest.Movement().Name("Plank")
	oneOff := aaron.RecordWorkout(t, hewntest.Workout().Did(plank, hewntest.Holds(2, 60)).Build())
	before := srv.RowCounts(t)

	// When a one-off, or a one-off's correction, names the active program
	record := hewntest.Workout().ProgramID(weekly.ProgramID).Did(plank, hewntest.Holds(2, 60)).Build()
	update := hewntest.Workout().ProgramID(weekly.ProgramID).Did(plank, hewntest.Holds(2, 45)).Build()
	update["workout_id"] = oneOff.ID
	for tool, args := range map[string]map[string]any{"record_workout": record, "update_workout": update} {
		for _, res := range []hewntest.Result{aaron.Preview(t, tool, args), aaron.Call(t, tool, args)} {
			// Then it is refused: a one-off answers no session, so it has no program
			want := "invalid_input: program_id: a one-off workout answers no session, so it has no program. Nothing was changed. " +
				"Next: omit program_id, or give the session it answers"
			if !res.IsError || res.Text != want {
				t.Errorf("%s with a program_id = %v %q\nwant %q", tool, res.IsError, res.Text, want)
			}
		}
	}
	// And nothing is stored
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("refused recaps changed row counts (-before +after):\n%s", diff)
	}
}

func TestA64_ACorrectionNamesItsWorkoutsOwnProgram(t *testing.T) {
	t.Parallel()
	// Given a user who recorded Week 1 Day 1 and then replaced the program with a rotation
	aaron := hewntest.Start(t).User(t, "Aaron")
	weekly := aaron.ImportFixtureProgram(t)
	day1 := aaron.RecordWorkout(t, hewntest.Week1Day1().Build())
	rotation := aaron.ImportProgram(t, map[string]any{"markdown": pushPullLegs().Markdown()})

	// When a correction of that workout names the rotation, the program now active
	args := hewntest.Week1Day1().ProgramID(rotation.ProgramID).Done(3, hewntest.Reps(80, 8, 8, 7)).Build()
	args["workout_id"] = day1.ID
	for _, res := range []hewntest.Result{aaron.Preview(t, "update_workout", args), aaron.Call(t, "update_workout", args)} {
		// Then it is refused: a correction stays in its workout's own program
		want := "invalid_input: program_id: workout " + day1.ID + ` answers a session of "30 Training Weeks — Index" (` + weekly.ProgramID +
			"), not " + rotation.ProgramID + ". Nothing was changed. Next: pass its own program_id, as get_workout shows it, or omit program_id"
		if !res.IsError || res.Text != want {
			t.Errorf("correction naming another program = %v %q\nwant %q", res.IsError, res.Text, want)
		}
	}

	// When the correction names the workout's own program, no longer active
	c := committedWorkout(t, aaron.UpdateWorkout(t, day1.ID, hewntest.Week1Day1().ProgramID(weekly.ProgramID).
		Done(3, hewntest.Reps(80, 8, 8, 7)).Build()))

	// Then it is stored, still in that program
	if c.Record.ProgramID == nil || *c.Record.ProgramID != weekly.ProgramID {
		t.Errorf("stored program %v, want %s", c.Record.ProgramID, weekly.ProgramID)
	}
	if diff := cmp.Diff([]float64{8, 8, 7}, values(c.Record.Performances[2].Sets)); diff != "" {
		t.Errorf("bench (-want +got):\n%s", diff)
	}
}

func TestA65_AStaleCorrectionIsRefusedAndTheOtherEditStays(t *testing.T) {
	t.Parallel()
	// Given a user who recorded Week 1 Day 1 at Home at 18:00
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now))
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	var pre workoutPreview
	decode(t, aaron.Preview(t, "record_workout", hewntest.Week1Day1().Build()), &pre)
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Build())
	// And whose stored workout says when it last changed, which a preview of a new one can't know
	seen := getWorkout(t, aaron, rec.ID)
	if pre.Record.UpdatedAt != "" || seen.UpdatedAt != "2026-10-12T18:00:00Z" || committedWorkout(t, rec).Record.UpdatedAt != seen.UpdatedAt {
		t.Fatalf("updated_at: preview %q, stored %q, echo %q", pre.Record.UpdatedAt, seen.UpdatedAt, committedWorkout(t, rec).Record.UpdatedAt)
	}
	// And who fetched it on the phone to fix the bench, while on the desktop, a minute later, they moved it to City Gym
	clk.advance(time.Minute)
	aaron.UpdateWorkout(t, rec.ID, hewntest.Week1Day1().Gym("City Gym").Build())
	before := srv.RowCounts(t)

	// When the phone's correction, made from what it fetched, names the version it corrects
	stale := hewntest.Week1Day1().Done(3, hewntest.Reps(80, 6, 6, 5)).Build()
	stale["workout_id"], stale["expected_updated_at"] = rec.ID, seen.UpdatedAt
	for _, res := range []hewntest.Result{aaron.Preview(t, "update_workout", stale), aaron.Call(t, "update_workout", stale)} {
		// Then the preview and the commit refuse it, saying when the workout changed
		want := "conflict: expected_updated_at: " + rec.ID + " was last changed at 2026-10-12T18:01:00Z, not 2026-10-12T18:00:00Z. " +
			"Nothing was changed. Next: get_workout shows it now; preview the correction again"
		if !res.IsError || res.Text != want {
			t.Errorf("stale correction = %v %q\nwant %q", res.IsError, res.Text, want)
		}
	}
	// And the desktop's edit stays
	if w := getWorkout(t, aaron, rec.ID); w.Gym != "City Gym" || w.UpdatedAt != "2026-10-12T18:01:00Z" {
		t.Errorf("after the refused correction: gym %s, updated %s", w.Gym, w.UpdatedAt)
	}
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("refused correction changed row counts (-before +after):\n%s", diff)
	}

	// When the phone fetches it again and corrects that version
	clk.advance(time.Minute)
	current := getWorkout(t, aaron, rec.ID)
	fixed := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, hewntest.Week1Day1().Gym("City Gym").Done(3, hewntest.Reps(80, 6, 6, 5)).
		ExpectedUpdatedAt(current.UpdatedAt).Build()))

	// Then it is stored, and it says when
	if fixed.Record.Gym != "City Gym" || fixed.Record.UpdatedAt != "2026-10-12T18:02:00Z" {
		t.Errorf("corrected: gym %s, updated %s", fixed.Record.Gym, fixed.Record.UpdatedAt)
	}
}

func TestA65_AStaleDeleteIsRefused(t *testing.T) {
	t.Parallel()
	// Given a user who recorded Week 1 Day 1 and fetched it, and who then corrected it elsewhere
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now))
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Build())
	seen := getWorkout(t, aaron, rec.ID)
	clk.advance(time.Minute)
	aaron.UpdateWorkout(t, rec.ID, hewntest.Week1Day1().Gym("City Gym").Build())
	before := srv.RowCounts(t)

	// When a delete names the version it fetched
	args := map[string]any{"workout_id": rec.ID, "expected_updated_at": seen.UpdatedAt}
	for _, res := range []hewntest.Result{aaron.Preview(t, "delete_workout", args), aaron.Call(t, "delete_workout", args)} {
		// Then the preview and the commit refuse it, and nothing is deleted
		want := "conflict: expected_updated_at: " + rec.ID + " was last changed at 2026-10-12T18:01:00Z, not 2026-10-12T18:00:00Z. " +
			"Nothing was changed. Next: get_workout shows it now; preview the delete again"
		if !res.IsError || res.Text != want {
			t.Errorf("stale delete = %v %q\nwant %q", res.IsError, res.Text, want)
		}
	}
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("refused delete changed row counts (-before +after):\n%s", diff)
	}

	// When a correction or a delete names something that isn't a time
	bad := hewntest.Week1Day1().ExpectedUpdatedAt("yesterday").Build()
	bad["workout_id"] = rec.ID
	for tool, args := range map[string]map[string]any{"update_workout": bad, "delete_workout": {"workout_id": rec.ID, "expected_updated_at": "yesterday"}} {
		for _, res := range []hewntest.Result{aaron.Preview(t, tool, args), aaron.Call(t, tool, args)} {
			// Then it is refused, saying what the field takes
			want := `invalid_input: expected_updated_at: "yesterday" is not a time in the form 2026-10-24T18:00:00Z. Nothing was changed. ` +
				"Next: pass the workout's updated_at as get_workout returns it"
			if !res.IsError || res.Text != want {
				t.Errorf("%s with a malformed expected_updated_at = %v %q\nwant %q", tool, res.IsError, res.Text, want)
			}
		}
	}

	// When the delete names the current version, written in another offset
	deleted := committedWorkout(t, aaron.DeleteWorkout(t, rec.ID, "2026-10-12T19:01:00+01:00"))
	// Then it goes ahead, and its echo is the stored workout with its updated_at
	if deleted.Record.ID != rec.ID || deleted.Record.UpdatedAt != "2026-10-12T18:01:00Z" {
		t.Errorf("deleted record = %+v", deleted.Record)
	}
}

func TestA66_ALoadOverThreeTimesTheHeaviestRecordedWarns(t *testing.T) {
	t.Parallel()
	// Given a user whose heaviest bench press is 80 kg, from Week 1 Day 1
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	aaron.RecordWorkout(t, hewntest.Week1Day1().Done(3, hewntest.Reps(80, 8, 8, 8)).Build())
	bench := hewntest.Movement().Name("Flat BB Bench Press")

	// When a one-off benches 240 kg, three times that
	var pre workoutPreview
	decode(t, aaron.Preview(t, "record_workout", hewntest.Workout().Did(bench, hewntest.Reps(240, 5)).Build()), &pre)
	// Then nothing warns
	if len(pre.Warnings) != 0 {
		t.Errorf("240 kg warnings = %q", pre.Warnings)
	}

	// When a one-off benches 250 kg, more than three times
	c := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().Did(bench, hewntest.Reps(250, 5, 5)).Build()))
	// Then the preview and the commit warn, naming the heaviest, and the load is stored as given
	want := []string{"Flat BB Bench Press has a load of 250 kg, over 3× your heaviest recorded (80 kg); check the unit"}
	if diff := cmp.Diff(want, c.Warnings); diff != "" {
		t.Errorf("warnings (-want +got):\n%s", diff)
	}
	if l := c.Record.Performances[0].Sets[0].Load; l == nil || *l != 250 {
		t.Errorf("stored load %v", l)
	}
}

func TestA66_ASessionsLoadOverThreeTimesTheHeaviestWarns(t *testing.T) {
	t.Parallel()
	// Given a user whose heaviest bench press is 80 kg, from a one-off
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	aaron.RecordWorkout(t, hewntest.Workout().Did(hewntest.Movement().Name("Flat BB Bench Press"), hewntest.Reps(80, 8, 8, 8)).Build())

	// When they record Week 1 Day 1 with the bench press at 250 kg
	c := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Week1Day1().Done(3, hewntest.Reps(250, 5, 5)).Build()))

	// Then the preview and the commit warn, naming the heaviest
	want := []string{"Flat BB Bench Press has a load of 250 kg, over 3× your heaviest recorded (80 kg); check the unit"}
	if diff := cmp.Diff(want, c.Warnings); diff != "" {
		t.Errorf("warnings (-want +got):\n%s", diff)
	}
}

func TestA66_ACorrectedLoadOverThreeTimesTheHeaviestElsewhereWarns(t *testing.T) {
	t.Parallel()
	// Given a user who benched 80 kg in a one-off and 85 kg in Week 1 Day 1
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	aaron.RecordWorkout(t, hewntest.Workout().Did(hewntest.Movement().Name("Flat BB Bench Press"), hewntest.Reps(80, 8, 8, 8)).Build())
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Done(3, hewntest.Reps(85, 8, 8, 8)).Build())

	// When they correct Week 1 Day 1's bench press to 250 kg
	c := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, hewntest.Week1Day1().Done(3, hewntest.Reps(250, 8, 8, 8)).Build()))

	// Then the preview and the commit warn, naming the heaviest in their other workouts, not the 85 kg it replaces
	want := []string{"Flat BB Bench Press has a load of 250 kg, over 3× your heaviest recorded (80 kg); check the unit"}
	if diff := cmp.Diff(want, c.Warnings); diff != "" {
		t.Errorf("warnings (-want +got):\n%s", diff)
	}
}

func TestA66_ACorrectionIsNotComparedWithTheLoadItCorrects(t *testing.T) {
	t.Parallel()
	// Given a user whose only bench press is 20 kg, a slip for 80, in Week 1 Day 1
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Done(3, hewntest.Reps(20, 8, 8, 8)).Build())

	// When they correct it to 80 kg
	c := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, hewntest.Week1Day1().Done(3, hewntest.Reps(80, 8, 8, 8)).Build()))

	// Then nothing warns: the bench has no other history to be heavier than
	if len(c.Warnings) != 0 {
		t.Errorf("warnings = %q", c.Warnings)
	}
}

func TestA66_AnEarlyDateOrAnAssistedLoadThatCantBeWarns(t *testing.T) {
	t.Parallel()
	// Given a user who imported the reference program on 24 October 2026
	clk := &clock{t: time.Date(2026, 10, 24, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)

	// When a recap of Week 1 Day 1 is dated 20 October, with the pull-ups and the bench press both at -20 kg
	c := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Week1Day1().On("2026-10-20").
		Done(1, hewntest.Sets(3, 6, -20)).Done(3, hewntest.Sets(3, 8, -20)).Build()))

	// Then the preview and the commit warn that it is dated before the import, and that the bench press can't be
	// assisted (the pull-up can), and it is stored as given
	want := []string{
		"the workout is dated 2026-10-20, before this program was added to Hewn on 2026-10-24",
		"Flat BB Bench Press has an assisted (negative) load, but it isn't a bodyweight or machine movement",
	}
	if diff := cmp.Diff(want, c.Warnings); diff != "" {
		t.Errorf("warnings (-want +got):\n%s", diff)
	}
	if l := c.Record.Performances[2].Sets[0].Load; c.Record.PerformedOn != "2026-10-20" || l == nil || *l != -20 {
		t.Errorf("stored %s, bench load %v", c.Record.PerformedOn, l)
	}

	// When a one-off is dated 20 October
	oneOff := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().On("2026-10-20").
		Did(hewntest.Movement().Name("Plank"), hewntest.Holds(2, 60)).Build()))
	// Then nothing warns: a one-off answers no program
	if len(oneOff.Warnings) != 0 {
		t.Errorf("one-off warnings = %q", oneOff.Warnings)
	}
}

func TestA66_ACorrectionToBeforeTheImportWarns(t *testing.T) {
	t.Parallel()
	// Given a user who imported the reference program on 24 October 2026 and recorded Week 1 Day 1 that day
	clk := &clock{t: time.Date(2026, 10, 24, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Build())

	// When they correct its date to 20 October
	c := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, hewntest.Week1Day1().On("2026-10-20").Build()))

	// Then the preview and the commit warn that it is dated before the import, and the date is stored as given
	want := []string{"the workout is dated 2026-10-20, before this program was added to Hewn on 2026-10-24"}
	if diff := cmp.Diff(want, c.Warnings); diff != "" || c.Record.PerformedOn != "2026-10-20" {
		t.Errorf("warnings (-want +got):\n%s\nperformed_on %s", diff, c.Record.PerformedOn)
	}
}

func TestA67_AOneOffCarriesThePositionItLeavesAlone(t *testing.T) {
	t.Parallel()
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now))
	positionNow := func(u *hewntest.User) position {
		t.Helper()
		var read sessionRead
		u.Decode(t, "get_next_session", nil, &read)
		if read.Position == nil {
			t.Fatalf("session read has no position: %+v", read)
		}
		return *read.Position
	}
	oneOff := hewntest.Workout().Gym("City Gym").Did(hewntest.Movement().Name("Pull Up"), hewntest.Reps(0, 8, 7)).Build()

	for name, setUp := range map[string]func(u *hewntest.User){
		// Given a user on the reference program with Week 1 Day 1 done and Day 2 skipped
		"a weekly program": func(u *hewntest.User) {
			u.ImportFixtureProgram(t)
			u.RecordWorkout(t, hewntest.Week1Day1().Build())
			if r := u.Call(t, "skip_session", map[string]any{"session": map[string]any{"week": 1, "day": 2}}); r.IsError {
				t.Fatal(r.Text)
			}
		},
		// Given a user on a rotation with Push done and Pull skipped in pass 1
		"a rotation": func(u *hewntest.User) {
			u.ImportProgram(t, map[string]any{"markdown": pushPullLegs().Markdown()})
			u.RecordWorkout(t, hewntest.Workout().Ordinal(1).Done(1, hewntest.Sets(3, 8, 60)).Build())
			if r := u.Call(t, "skip_session", map[string]any{"session": map[string]any{"ordinal": 2}}); r.IsError {
				t.Fatal(r.Text)
			}
		},
	} {
		u := srv.User(t, strings.ReplaceAll(name, " ", ""))
		setUp(u)
		before := positionNow(u)

		// When they record a one-off (RecordWorkout checks the commit says what the preview did)
		rec := u.RecordWorkout(t, oneOff)
		c := committedWorkout(t, rec)

		// Then the commit's position is the program's, unmoved, as the session read gives it
		if diff := cmp.Diff(before, c.Position); diff != "" {
			t.Errorf("%s: a one-off's position (-session read +commit):\n%s", name, diff)
		}
		if diff := cmp.Diff(before, positionNow(u)); diff != "" {
			t.Errorf("%s: position after a one-off (-before +after):\n%s", name, diff)
		}
		// And so do a correction of the one-off and its delete
		corrected := committedWorkout(t, u.UpdateWorkout(t, rec.ID, oneOff))
		deleted := committedWorkout(t, u.DeleteWorkout(t, rec.ID))
		if diff := cmp.Diff(before, corrected.Position); diff != "" {
			t.Errorf("%s: a one-off's correction's position (-session read +commit):\n%s", name, diff)
		}
		if diff := cmp.Diff(before, deleted.Position); diff != "" {
			t.Errorf("%s: a one-off's delete's position (-session read +commit):\n%s", name, diff)
		}
	}
}

// replayed reports whether a write's warnings say it replayed an earlier call.
func replayed(warnings []string) bool {
	return slices.ContainsFunc(warnings, func(w string) bool { return strings.HasPrefix(w, "this replays the result") })
}

func TestA76_AKeyUsedForOtherArgumentsIsAConflict(t *testing.T) {
	t.Parallel()
	// Given a user who recorded a one-off at 18:00 with its preview's key
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now))
	aaron := srv.User(t, "Aaron")
	oneOff := func() *hewntest.WorkoutBuilder {
		return hewntest.Workout().Did(hewntest.Movement().Name("Pull Up"), hewntest.Reps(0, 8, 7, 6))
	}
	key := previewKey(t, aaron.Preview(t, "record_workout", oneOff().Build()))
	if res := aaron.Call(t, "record_workout", oneOff().IdempotencyKey(key).Build()); res.IsError {
		t.Fatal(res.Text)
	}
	before := srv.RowCounts(t)
	clk.advance(time.Minute)

	// When the same key comes with other arguments, or with another write tool
	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"record_workout", oneOff().Gym("City Gym").IdempotencyKey(key).Build(),
			"conflict: idempotency_key: already used at 2026-10-12T18:00:00Z for different arguments. Nothing was changed. " + keyLanded("2026-10-12T18:00:00Z")},
		{"update_profile", map[string]any{"units": "lb", "idempotency_key": key},
			"conflict: idempotency_key: already used at 2026-10-12T18:00:00Z for record_workout. Nothing was changed. Next: preview again for a new key"},
	} {
		res := aaron.Call(t, tc.tool, tc.args)

		// Then it is refused, saying when the key was used, and nothing is stored
		if !res.IsError || res.Text != tc.want {
			t.Errorf("%s = %v %q\nwant %q", tc.tool, res.IsError, res.Text, tc.want)
		}
		if m := errorMeta(t, res); m["code"] != "conflict" || m["field"] != "idempotency_key" || m["changed"] != false || m["retryable"] != false {
			t.Errorf("%s: _meta[me.hewn/error] = %v", tc.tool, m)
		}
		if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
			t.Errorf("%s: row counts changed (-before +after):\n%s", tc.tool, diff)
		}
	}

	// And a key is the user's own: another user sending the same one records their workout
	bea := srv.User(t, "Bea")
	var c workoutCommitted
	decode(t, bea.Call(t, "record_workout", oneOff().IdempotencyKey(key).Build()), &c)
	if c.Record.ID == "" || replayed(c.Warnings) {
		t.Errorf("Bea's workout with Aaron's key: %+v", c)
	}
}

// keyLanded is the hint of a key sent again with other arguments: the write first sent with it, at at, was stored.
func keyLanded(at string) string {
	return "Next: the write sent with this key at " + at + " was stored: if this is that write sent again, send it exactly as first sent " +
		"(every argument, program_id included) or read it back with list_recent_workouts or get_program; for a different write, " +
		"preview again for a new key"
}

func TestA76_AWriteSentAgainWithOtherArgumentsIsToldItLanded(t *testing.T) {
	t.Parallel()
	// Given a user who recorded Week 1 Day 1 at 18:00 with its preview's key and program_id added, and whose agent never heard back
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now))
	aaron := srv.User(t, "Aaron")
	weekly := aaron.ImportFixtureProgram(t)
	key := previewKey(t, aaron.Preview(t, "record_workout", hewntest.Week1Day1().Notes("felt strong").Build()))
	sent := hewntest.Week1Day1().Notes("felt strong").ProgramID(weekly.ProgramID).IdempotencyKey(key).Build()
	if res := aaron.Call(t, "record_workout", sent); res.IsError {
		t.Fatal(res.Text)
	}
	before := srv.RowCounts(t)
	clk.advance(time.Minute)

	// When the agent sends it again with the key, but without the program_id it added at the commit, or with the notes re-worded:
	// the path that, told to preview again for a new key, stored the workout twice
	for name, args := range map[string]map[string]any{
		"without program_id": hewntest.Week1Day1().Notes("felt strong").IdempotencyKey(key).Build(),
		"re-worded notes":    hewntest.Week1Day1().Notes("Felt strong.").ProgramID(weekly.ProgramID).IdempotencyKey(key).Build(),
	} {
		res := aaron.Call(t, "record_workout", args)

		// Then it is refused, and the hint says the write sent with the key was stored, and leads to its result before a new key
		want := "conflict: idempotency_key: already used at 2026-10-12T18:00:00Z for different arguments. Nothing was changed. " +
			keyLanded("2026-10-12T18:00:00Z")
		if !res.IsError || res.Text != want {
			t.Errorf("%s: %v %q\nwant %q", name, res.IsError, res.Text, want)
		}
		if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
			t.Errorf("%s: row counts changed (-before +after):\n%s", name, diff)
		}
	}

	// When it follows the hint: it sends the write exactly as first sent, and reads back
	var replay workoutCommitted
	decode(t, aaron.Call(t, "record_workout", sent), &replay)
	var recent struct {
		Total int `json:"total"`
	}
	aaron.Decode(t, "list_recent_workouts", nil, &recent)

	// Then it has the stored workout's result, and the workout is stored once
	if !replayed(replay.Warnings) || replay.Record.ID == "" || recent.Total != 1 {
		t.Errorf("sent as first sent: %s, %q; %d workouts stored, want 1", replay.Record.ID, replay.Warnings, recent.Total)
	}
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
}

func TestA76_ARefusedWriteSpendsNoKey(t *testing.T) {
	t.Parallel()
	// Given a user whose one-off, sent with a key, was refused for its date
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	oneOff := hewntest.Workout().Did(hewntest.Movement().Name("Pull Up"), hewntest.Reps(0, 8, 7, 6)).IdempotencyKey("retry-1_A")
	if res := aaron.Call(t, "record_workout", oneOff.On("2999-01-01").Build()); !res.IsError {
		t.Fatalf("a future date recorded: %s", res.Structured)
	}

	// When the same key comes with the date fixed
	clk.advance(time.Minute)
	var first, replay workoutCommitted
	decode(t, aaron.Call(t, "record_workout", oneOff.On("2026-10-12").Build()), &first)

	// Then it records: the refused call stored nothing, its key included
	if first.Record.ID == "" || replayed(first.Warnings) {
		t.Errorf("the fixed call: %+v", first)
	}
	// And sent again, it replays that workout
	decode(t, aaron.Call(t, "record_workout", oneOff.Build()), &replay)
	if replay.Record.ID != first.Record.ID || !slices.Equal(replay.Warnings, append(slices.Clone(first.Warnings), replays("2026-10-12T18:01:00Z", "retry-1_A"))) {
		t.Errorf("the replay: %s, %q", replay.Record.ID, replay.Warnings)
	}
}

func TestA76_AReplayIsTheStoredResultEvenOnceTheCallWouldBeRefused(t *testing.T) {
	t.Parallel()
	// Given a user who corrected a workout naming the version they fetched, with a key, and deleted another with a key
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now))
	aaron := srv.User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	rec := aaron.RecordWorkout(t, hewntest.Week1Day1().Build())
	other := aaron.RecordWorkout(t, hewntest.Week1Day2().Build())
	clk.advance(time.Minute)
	correction := hewntest.Week1Day1().Gym("City Gym").ExpectedUpdatedAt(getWorkout(t, aaron, rec.ID).UpdatedAt).IdempotencyKey("fix-gym").Build()
	correction["workout_id"] = rec.ID
	deletion := map[string]any{"workout_id": other.ID, "idempotency_key": "drop-day-2"}
	var corrected, deleted workoutCommitted
	decode(t, aaron.Call(t, "update_workout", correction), &corrected)
	decode(t, aaron.Call(t, "delete_workout", deletion), &deleted)
	before := srv.RowCounts(t)
	clk.advance(time.Minute)

	// When each is sent again with its key, though the correction's version is now stale and the workout is gone
	for _, tc := range []struct {
		tool  string
		args  map[string]any
		first workoutCommitted
		key   string
	}{
		{"update_workout", correction, corrected, "fix-gym"},
		{"delete_workout", deletion, deleted, "drop-day-2"},
	} {
		var replay workoutCommitted
		decode(t, aaron.Call(t, tc.tool, tc.args), &replay)

		// Then it is the stored result, not a conflict or not_found, and it says it is a replay
		want := tc.first
		want.Warnings = append(slices.Clone(want.Warnings), replays("2026-10-12T18:01:00Z", tc.key))
		if diff := cmp.Diff(want, replay); diff != "" {
			t.Errorf("%s replay (-stored +replay):\n%s", tc.tool, diff)
		}
	}
	// And nothing changed
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
	if w := getWorkout(t, aaron, rec.ID); w.Gym != "City Gym" || w.UpdatedAt != "2026-10-12T18:01:00Z" {
		t.Errorf("the corrected workout: gym %s, updated %s", w.Gym, w.UpdatedAt)
	}
}

func TestA76_AKeyIsKeptForSevenDays(t *testing.T) {
	t.Parallel()
	// Given a user who recorded a one-off with a key at 18:00
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now))
	aaron := srv.User(t, "Aaron")
	oneOff := hewntest.Workout().Did(hewntest.Movement().Name("Pull Up"), hewntest.Reps(0, 8, 7, 6)).On("2026-10-12").IdempotencyKey("week-old").Build()
	var first, later, fresh workoutCommitted
	decode(t, aaron.Call(t, "record_workout", oneOff), &first)

	// When it is sent again seven days later
	clk.advance(7 * 24 * time.Hour)
	decode(t, aaron.Call(t, "record_workout", oneOff), &later)

	// Then it replays
	if later.Record.ID != first.Record.ID || !slices.Equal(later.Warnings, append(slices.Clone(first.Warnings), replays("2026-10-12T18:00:00Z", "week-old"))) {
		t.Errorf("seven days on: %s, %q", later.Record.ID, later.Warnings)
	}

	// When it is sent again a minute after that, once the key is more than seven days old
	clk.advance(time.Minute)
	decode(t, aaron.Call(t, "record_workout", oneOff), &fresh)

	// Then the key was purged, so the call records a workout of its own
	if fresh.Record.ID == first.Record.ID || replayed(fresh.Warnings) {
		t.Errorf("past seven days: %s, %q", fresh.Record.ID, fresh.Warnings)
	}
	if n := srv.RowCounts(t)["idempotency_keys"]; n != 1 {
		t.Errorf("%d keys stored, want the new one alone", n)
	}
}

func TestA76_AKeyIsUpTo100LettersDigitsUnderscoresOrHyphens(t *testing.T) {
	t.Parallel()
	// Given a user
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	oneOff := func(key string) map[string]any {
		return hewntest.Workout().Did(hewntest.Movement().Name("Pull Up"), hewntest.Reps(0, 8, 7, 6)).IdempotencyKey(key).Build()
	}

	// When a write's key has a space, or is over 100 characters
	for key, want := range map[string]string{
		"two words":              `invalid_input: idempotency_key: keys are 1–100 letters, digits, _ or -, not "two words". Nothing was changed. Next: pass the idempotency_key preview_write returned, or leave it out`,
		strings.Repeat("k", 101): `invalid_input: idempotency_key: keys are 1–100 letters, digits, _ or -, not 101 characters. Nothing was changed. Next: pass the idempotency_key preview_write returned, or leave it out`,
	} {
		before := srv.RowCounts(t)
		res := aaron.Call(t, "record_workout", oneOff(key))

		// Then the write and its preview refuse it alike, and nothing is stored
		if !res.IsError || res.Text != want {
			t.Errorf("key %.20q: %v %q\nwant %q", key, res.IsError, res.Text, want)
		}
		if pr := aaron.Preview(t, "record_workout", oneOff(key)); pr.Text != res.Text {
			t.Errorf("key %.20q: preview %q, want the call's %q", key, pr.Text, res.Text)
		}
		if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
			t.Errorf("key %.20q: row counts changed (-before +after):\n%s", key, diff)
		}
	}

	// And a key of 100 such characters, the agent's own, is taken
	if res := aaron.Call(t, "record_workout", oneOff(strings.Repeat("a-Z_9", 20))); res.IsError {
		t.Errorf("a 100-character key: %s", res.Text)
	}
}

func TestA79_ALoadSaysWhatItWeighs(t *testing.T) {
	t.Parallel()
	// Given a connected client: a novice's "lunges with the 10s" or "two plates" is a number only once
	// something says which number, and every host loads the tool schemas, even one that cuts the instructions
	aaron := hewntest.Start(t).User(t, "Aaron")

	// When it reads the set's load in every tool that takes or returns sets
	descriptions := map[string][]string{}
	for _, raw := range aaron.Tools(t) {
		var tool struct {
			Name         string          `json:"name"`
			InputSchema  json.RawMessage `json:"inputSchema"`
			OutputSchema json.RawMessage `json:"outputSchema"`
		}
		if err := json.Unmarshal(raw, &tool); err != nil {
			t.Fatal(err)
		}
		descriptions[tool.Name] = append(loadDescriptions(t, tool.InputSchema), loadDescriptions(t, tool.OutputSchema)...)
	}

	// Then each says it is the weight the working limb or limbs move: one dumbbell when each arm moves its own,
	// every dumbbell together when the legs or hips move them, a barbell with its bar, a machine's plates added
	for _, name := range []string{"record_workout", "update_workout", "get_workout", "get_progression", "get_next_session"} {
		if len(descriptions[name]) == 0 {
			t.Errorf("%s has no set load", name)
		}
		for _, d := range descriptions[name] {
			for _, want := range []string{"the weight the working limb or limbs move", "one dumbbell or kettlebell when each arm moves its own",
				"every dumbbell or kettlebell together when the legs or hips move them", "a barbell with its bar and plates", "a plate-loaded machine's plates"} {
				if !strings.Contains(d, want) {
					t.Errorf("%s: load %q lacks %q", name, d, want)
				}
			}
		}
	}

	// And the manual says how to read a plate count and what to ask once
	for _, want := range []string{"never a count of plates or a pin number", "a plate count on a bar is per side",
		"offer to keep it in the profile under that gym"} {
		if !strings.Contains(aaron.Instructions(), want) {
			t.Errorf("the manual lacks %q", want)
		}
	}
}

// loadDescriptions finds the description of every "load" property in a schema: a set's, wherever it nests.
func loadDescriptions(t *testing.T, schema json.RawMessage) []string {
	t.Helper()
	var out []string
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if props, ok := v["properties"].(map[string]any); ok {
				if load, ok := props["load"].(map[string]any); ok {
					if d, ok := load["description"].(string); ok && props["load_unit"] != nil {
						out = append(out, d)
					}
				}
			}
			for _, x := range v {
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	if len(schema) > 0 {
		var v any
		if err := json.Unmarshal(schema, &v); err != nil {
			t.Fatal(err)
		}
		walk(v)
	}
	return out
}

func TestA81_ANameThatMatchesNothingSuggestsTheClosest(t *testing.T) {
	t.Parallel()
	// Given a user new to the gym who has pressed dumbbells before, as Flat DB Press
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.RecordWorkout(t, hewntest.Workout().Gym("Home").Did(hewntest.Movement().Name("Flat DB Press"), hewntest.Sets(3, 8, 20)).Build())
	press := movementNamed(t, aaron, "Flat DB Press")

	// When they log it in their own words, as a name that is neither one of their movements nor a library entry
	res := aaron.Call(t, "record_workout", hewntest.Workout().Gym("Home").
		Did(hewntest.Movement().Name("Dumbbell Bench Press"), hewntest.Sets(3, 8, 20)).Build())

	// Then nothing is written, and the hint names their own movement first, with its id, then the library's closest
	want := `invalid_input: performances[0].movement.name: "Dumbbell Bench Press" matches none of your movements and no library entry. ` +
		`Nothing was changed. Next: maybe your Flat DB Press (` + press.ID + `), or the library's `
	if !res.IsError || !strings.HasPrefix(res.Text, want) {
		t.Fatalf("result = %+v\nwant it to start %q", res, want)
	}
	if !strings.HasSuffix(res.Text, "pass the one meant as {id} or its exact {name}, or {create: …} for a new movement") {
		t.Errorf("hint = %q", res.Text)
	}

	// When the name shares no word with anything
	res = aaron.Call(t, "record_workout", hewntest.Workout().Gym("Home").
		Did(hewntest.Movement().Name("Mystery Lift"), hewntest.Sets(1, 5, 5)).Build())
	// Then the hint points at the library search before creating a movement
	if want := "Next: search_library may know it by another name; or use {create: …} or a movement id"; !res.IsError || !strings.HasSuffix(res.Text, want) {
		t.Errorf("result = %+v\nwant it to end %q", res, want)
	}
}

func TestA82_ANewMovementInAFamilyTheUserTrainsSaysSo(t *testing.T) {
	t.Parallel()
	// Given a user whose coach's plan gave them Reverse Lunge Off Step, with history
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.RecordWorkout(t, hewntest.Workout().Gym("Home").Did(hewntest.Movement().Name("Reverse Lunge Off Step"), hewntest.Sets(2, 10, 6).PerSide()).Build())
	offStep := movementNamed(t, aaron, "Reverse Lunge Off Step")

	// When they log "reverse lunges", which is the library's plain Reverse Lunge, a movement they don't have yet
	var pre workoutPreview
	aaron.Decode(t, "preview_write", map[string]any{"tool": "record_workout", "arguments": hewntest.Workout().Gym("Home").
		Did(hewntest.Movement().Name("Reverse Lunge"), hewntest.Holds(3, 10).PerSide()).Build()}, &pre)

	// Then the preview still creates it, and its effect says it joins a family they already train, naming the
	// movement and its id, so a novice who means the same lift can keep its history in one place. It is a fact,
	// not a warning: a program of many movements covers most families
	want := "Creates movement Reverse Lunge (linked to library reverse-lunge), in the lunge family with your Reverse Lunge Off Step (" + offStep.ID + ")"
	if !slices.Contains(pre.Effects, want) || len(pre.Warnings) != 0 {
		t.Errorf("effects = %q, warnings = %q\nwant effect %q", pre.Effects, pre.Warnings, want)
	}

	// When they log a movement in a family they don't train
	aaron.Decode(t, "preview_write", map[string]any{"tool": "record_workout", "arguments": hewntest.Workout().Gym("Home").
		Did(hewntest.Movement().Name("Goblet Squat"), hewntest.Sets(3, 10, 16)).Build()}, &pre)
	// Then its effect names no family
	if !slices.Contains(pre.Effects, "Creates movement Goblet Squat (linked to library goblet-squat)") {
		t.Errorf("effects = %q", pre.Effects)
	}
}

func TestA85_ARecapNamesTheMovementItCreates(t *testing.T) {
	t.Parallel()
	createSled := hewntest.Movement().Create("Sled Push").RepUnit("reps").Laterality("bilateral")
	createPullUp := hewntest.Movement().Create("Pull Up").RepUnit("reps").Laterality("bilateral")
	tests := []struct {
		name          string
		movement      string
		first, second *hewntest.MovementBuilder
	}{
		{"named after it is created", "Sled Push", createSled, hewntest.Movement().Name("sled push")},
		{"named before it is created", "Sled Push", hewntest.Movement().Name("sled push"), createSled},
		{"unlinked, with a name the library also has", "Pull Up", createPullUp, hewntest.Movement().Name("Pull Up")},
		{"unlinked, with a name the library also has, named first", "Pull Up", hewntest.Movement().Name("Pull Up"), createPullUp},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Given a user who did one new movement twice in a workout
			aaron := hewntest.Start(t).User(t, "Aaron")
			args := hewntest.Workout().Gym("Home").Did(tt.first, hewntest.Sets(1, 10, 40)).Did(tt.second, hewntest.Sets(1, 8, 60)).Build()

			// When the agent previews a recap that creates it for one performance and names it for the other
			var pre workoutPreview
			aaron.Decode(t, "preview_write", map[string]any{"tool": "record_workout", "arguments": args}, &pre)

			// Then the preview shows one creation
			var creations []string
			for _, e := range pre.Effects {
				if strings.HasPrefix(e, "Creates movement") {
					creations = append(creations, e)
				}
			}
			if diff := cmp.Diff([]string{"Creates movement " + tt.movement + " (unlinked)"}, creations); diff != "" {
				t.Errorf("creations (-want +got):\n%s", diff)
			}

			// When they commit it
			rec := aaron.RecordWorkout(t, args)

			// Then one movement is stored, with both performances
			var list movementList
			aaron.Decode(t, "list_movements", nil, &list)
			if list.Total != 1 || list.Movements[0].Name != tt.movement || list.Movements[0].Library != nil {
				t.Fatalf("movements = %+v, want one unlinked %s", list, tt.movement)
			}
			id := list.Movements[0].ID
			for i, p := range getWorkout(t, aaron, rec.ID).Performances {
				if p.Movement.ID != id {
					t.Errorf("performance %d is of %s, want %s", i+1, p.Movement.ID, id)
				}
			}

			// And a later recap finds it by name
			later := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().Gym("Home").
				Did(hewntest.Movement().Name(tt.movement), hewntest.Sets(1, 5, 80)).Build()))
			if got := later.Record.Performances[0].Movement.ID; got != id {
				t.Errorf("the later recap is of %s, want %s", got, id)
			}
		})
	}
}

func TestA85_ACorrectionNamesTheMovementItCreates(t *testing.T) {
	t.Parallel()
	// Given a user with a one-off workout of push ups
	aaron := hewntest.Start(t).User(t, "Aaron")
	pushUps := hewntest.Movement().Name("Push Up")
	rec := aaron.RecordWorkout(t, hewntest.Workout().Gym("Home").Did(pushUps, hewntest.Sets(1, 20, 0)).Build())

	// When they correct it, adding two rounds of a new movement: named first, then created
	aaron.UpdateWorkout(t, rec.ID, hewntest.Workout().Gym("Home").Did(pushUps, hewntest.Sets(1, 20, 0)).
		Did(hewntest.Movement().Name("Sled Push"), hewntest.Sets(1, 10, 40)).
		Did(hewntest.Movement().Create("Sled Push").RepUnit("reps").Laterality("bilateral"), hewntest.Sets(1, 8, 60)).Build())

	// Then both rounds are of the one movement it created
	sled := movementNamed(t, aaron, "Sled Push")
	ps := getWorkout(t, aaron, rec.ID).Performances
	if len(ps) != 3 || ps[1].Movement.ID != sled.ID || ps[2].Movement.ID != sled.ID {
		t.Errorf("performances = %+v, want the last two of %s", ps, sled.ID)
	}
}

// cardioProgram has a ride in Day 1 and rounds, then a lift, in Day 2.
func cardioProgram() map[string]any {
	return map[string]any{"markdown": hewntest.Program().Week(1).
		Day(1, "Ride").Slot("Outdoor Ride", "1 × 2700 s").
		Day(2, "Rounds").Slot("Rowing", "10 × 30 s").Slot("Pull Up", "2 × 5").Markdown()}
}

// distances is each set's distance as people say it, "" where both fields are null.
func distances(t *testing.T, sets []setOut) []string {
	t.Helper()
	out := []string{}
	for _, s := range sets {
		if (s.Distance == nil) != (s.DistanceUnit == nil) {
			t.Fatalf("set %d has a distance %v with unit %v", s.Position, s.Distance, s.DistanceUnit)
		}
		if s.Distance == nil {
			out = append(out, "")
			continue
		}
		out = append(out, itoaf(*s.Distance)+" "+*s.DistanceUnit)
	}
	return out
}

func TestA87_ASetRecordsHowFarItWent(t *testing.T) {
	t.Parallel()
	// Given a user whose program has a 45-minute ride
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportProgram(t, cardioProgram())

	// When they record it as one set of 2,700 s that went 18.4 km
	rec := aaron.RecordWorkout(t, hewntest.Workout().Session(1, 1).Gym("River road").
		Done(1, hewntest.Holds(1, 2700).With("distance", 18.4).With("distance_unit", "km")).Build())

	// Then the echo, the workout, the progression and the session read all have the time and the distance
	var prog progression
	aaron.Decode(t, "get_progression", map[string]any{"name": "Outdoor Ride"}, &prog)
	var read sessionRead
	aaron.Decode(t, "get_next_session", map[string]any{"session": map[string]any{"week": 1, "day": 1}}, &read)
	if len(prog.Performances) != 1 || read.Session == nil || len(read.Session.Slots) != 1 || len(read.Session.Slots[0].LastPerformances) != 1 {
		t.Fatalf("progression %+v, session read %+v; want the ride in both", prog.Performances, read.Session)
	}
	want := []setOut{{Position: 1, Side: "none", Value: 2700, Unit: "seconds", Distance: new(18.4), DistanceUnit: new("km")}}
	for where, got := range map[string][]setOut{
		"record_workout":    committedWorkout(t, rec).Record.Performances[0].Sets,
		"get_workout":       getWorkout(t, aaron, rec.ID).Performances[0].Sets,
		"get_progression":   prog.Performances[0].Sets,
		"last_performances": read.Session.Slots[0].LastPerformances[0].Sets,
	} {
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("%s (-want +got):\n%s", where, diff)
		}
	}
}

func TestA87_EachRoundKeepsItsOwnDistanceAndRepsMayHaveOne(t *testing.T) {
	t.Parallel()
	// Given a user whose program has ten rounds on the rower, then pull-ups
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportProgram(t, cardioProgram())

	// When they record ten rounds, each with its own metres, and a distance on one of two sets of reps
	rounds := hewntest.Holds(10, 30).With("distance_unit", "m")
	want := []string{}
	for i := range rounds {
		rounds[i]["distance"] = 150 + float64(i)/2
		want = append(want, itoaf(150+float64(i)/2)+" m")
	}
	reps := hewntest.Holds(2, 5).Null("distance")
	reps[0]["distance"], reps[0]["distance_unit"] = 0.25, "mi"
	rec := aaron.RecordWorkout(t, hewntest.Workout().Session(1, 2).Done(1, rounds).Done(2, reps).Build())

	// Then each round keeps its own, and the reps read back with one distance and one set of nulls
	ps := getWorkout(t, aaron, rec.ID).Performances
	if diff := cmp.Diff(want, distances(t, ps[0].Sets)); diff != "" {
		t.Errorf("rounds (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"0.25 mi", ""}, distances(t, ps[1].Sets)); diff != "" {
		t.Errorf("reps (-want +got):\n%s", diff)
	}
	// And the nulls are explicit
	got := aaron.Call(t, "get_workout", map[string]any{"workout_id": rec.ID})
	for _, null := range []string{`"distance":null`, `"distance_unit":null`} {
		if !strings.Contains(string(got.Structured), null) {
			t.Errorf("get_workout has no %s: %s", null, got.Structured)
		}
	}
}

func TestA87_ADistanceThatCannotBeIsRefused(t *testing.T) {
	t.Parallel()
	// Given a user whose program has a ride
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportProgram(t, cardioProgram())
	before := srv.RowCounts(t)

	for name, tc := range map[string]struct {
		distance, unit any // nil leaves it out
		field          string
	}{
		"no unit":        {18.4, nil, "distance_unit"},
		"no distance":    {nil, "km", "distance_unit"},
		"unknown unit":   {18.4, "furlong", "distance_unit"},
		"negative":       {-1, "km", "distance"},
		"over the bound": {1000.5, "km", "distance"},
	} {
		// When they preview or record it
		args := hewntest.Workout().Session(1, 1).
			Done(1, hewntest.Holds(1, 2700).With("distance", tc.distance).With("distance_unit", tc.unit)).Build()
		for how, res := range map[string]hewntest.Result{
			"preview": aaron.Preview(t, "record_workout", args),
			"commit":  aaron.Call(t, "record_workout", args),
		} {
			// Then it is refused, naming the field and what will work
			if want := "performances[0].sets[0]." + tc.field + ": "; !res.IsError || !strings.HasPrefix(res.Text, "invalid_input: ") ||
				!strings.Contains(res.Text, want) || !strings.Contains(res.Text, " Next: ") {
				t.Errorf("%s, %s: %s\nwant invalid_input on %s with a hint", name, how, res.Text, want)
			}
		}
	}
	// And nothing is stored
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("rows changed (-before +after):\n%s", diff)
	}
}

func TestA87_ACorrectionOfOnlyTheDistanceSaysSo(t *testing.T) {
	t.Parallel()
	// Given a ride recorded without its distance
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportProgram(t, cardioProgram())
	ride := func(sets hewntest.SetList) map[string]any {
		return hewntest.Workout().Session(1, 1).Done(1, sets).Build()
	}
	plain := hewntest.Holds(1, 2700)
	rec := aaron.RecordWorkout(t, ride(plain))

	for _, step := range []struct {
		sets         hewntest.SetList
		effect, want string
	}{
		{plain.With("distance", 18.4).With("distance_unit", "km"), "no distance → 18.4 km", "18.4 km"},
		{plain.With("distance", 11.4).With("distance_unit", "mi"), "18.4 km → 11.4 mi", "11.4 mi"},
		{plain, "11.4 mi → no distance", ""},
	} {
		// When they correct only the distance
		c := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, ride(step.sets)))

		// Then the effects name it and nothing else, and it is what is stored
		if want := "Changes slot 1 Outdoor Ride: set 1 " + step.effect; len(c.Effects) != 2 || c.Effects[1] != want {
			t.Errorf("effects = %q, want the update and %q", c.Effects, want)
		}
		if diff := cmp.Diff([]string{step.want}, distances(t, getWorkout(t, aaron, rec.ID).Performances[0].Sets)); diff != "" {
			t.Errorf("after %s (-want +got):\n%s", step.effect, diff)
		}
	}
}

func TestA88_ASetLastsUpTo12Hours(t *testing.T) {
	t.Parallel()
	// Given a user whose program has a ride
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")
	aaron.ImportProgram(t, cardioProgram())

	// When they record it as one set of three hours
	rec := aaron.RecordWorkout(t, hewntest.Workout().Session(1, 1).Done(1, hewntest.Holds(1, 10_800)).Build())

	// Then it reads back in seconds
	want := []setOut{{Position: 1, Side: "none", Value: 10_800, Unit: "seconds"}}
	if diff := cmp.Diff(want, getWorkout(t, aaron, rec.ID).Performances[0].Sets); diff != "" {
		t.Errorf("sets (-want +got):\n%s", diff)
	}

	// And one of thirteen hours is refused with the limit, in the preview and the commit, and nothing is stored
	before := srv.RowCounts(t)
	args := hewntest.Workout().Session(1, 1).Done(1, hewntest.Holds(1, 46_800)).Build()
	for step, res := range map[string]hewntest.Result{
		"preview": aaron.Preview(t, "record_workout", args),
		"commit":  aaron.Call(t, "record_workout", args),
	} {
		if !res.IsError || !containsAll(res.Text, "invalid_input: performances[0].sets[0].value: seconds run from 0 to 43200, not 46800",
			"Next: give the seconds the set lasted, at most 43200") {
			t.Errorf("%s = %+v, want invalid_input with the 43200 limit", step, res)
		}
	}
	if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
		t.Errorf("row counts changed (-before +after):\n%s", diff)
	}
}

// noReason is a performance of slot with no reason: a drop, or with a name a
// swap for that movement.
func noReason(slot int, swappedFor string, sets int) map[string]any {
	if swappedFor == "" {
		return map[string]any{"slot": slot, "status": "dropped"}
	}
	done := make([]any, sets)
	for i := range done {
		done[i] = map[string]any{"value": 8}
	}
	return map[string]any{"slot": slot, "status": "swapped", "movement": map[string]any{"name": swappedFor}, "sets": done}
}

func TestA92_ASwapOrADropNeedsNoReason(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)

	// When their recap swaps the pull-up and drops the face pulls, and they never said why
	recap := func() *hewntest.WorkoutBuilder {
		return hewntest.Week1Day1().Perf(noReason(1, "Chin Up", 3)).Perf(noReason(5, "", 0))
	}
	rec := aaron.RecordWorkout(t, recap().Build())
	c := committedWorkout(t, rec)

	// Then both are stored with a null reason, and the effects give none
	for _, i := range []int{0, 4} {
		if p := c.Record.Performances[i]; p.Reason != nil {
			t.Errorf("performance %d (%s) has reason %q, want null", i, p.Status, *p.Reason)
		}
	}
	want := []string{
		"Records Week 1 Day 1 on " + c.Record.PerformedOn + " at Home",
		"Completes Week 1 Day 1",
		"Swaps slot 1 Pull Up for Chin Up",
		"Drops slot 5 Cable Face Pulls",
		"Next session becomes Week 1 Day 2",
	}
	if diff := cmp.Diff(want, c.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}

	// And the history says what the swap replaced, with no reason
	var prog progression
	aaron.Decode(t, "get_progression", map[string]any{"name": "Chin Up"}, &prog)
	if len(prog.Performances) != 1 || prog.Performances[0].Reason != nil || prog.Performances[0].Prescribed == nil || prog.Performances[0].Prescribed.Name != "Pull Up" {
		t.Errorf("progression = %+v, want one swap for Pull Up with no reason", prog.Performances)
	}

	// When a correction adds the reasons, then its effects say so
	header := "Updates workout " + rec.ID + ": Week 1 Day 1 on " + c.Record.PerformedOn + " at Home"
	added := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, hewntest.Week1Day1().
		Swapped(1, hewntest.Movement().Name("Chin Up"), "equipment_busy", hewntest.Holds(3, 8)).Dropped(5, "time").Build()))
	want = []string{
		header,
		"Changes slot 1 Pull Up: swapped for Chin Up → swapped for Chin Up (equipment_busy)",
		"Changes slot 5 Cable Face Pulls: dropped → dropped (time)",
	}
	if diff := cmp.Diff(want, added.Effects); diff != "" {
		t.Errorf("reasons added (-want +got):\n%s", diff)
	}

	// And when another removes them, it says that
	removed := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, recap().Build()))
	want = []string{
		header,
		"Changes slot 1 Pull Up: swapped for Chin Up (equipment_busy) → swapped for Chin Up",
		"Changes slot 5 Cable Face Pulls: dropped (time) → dropped",
	}
	if diff := cmp.Diff(want, removed.Effects); diff != "" {
		t.Errorf("reasons removed (-want +got):\n%s", diff)
	}
}

// setCounts is how many sets each performance has, newest first.
func setCounts(ps []pastPerformance) []int {
	out := []int{}
	for _, p := range ps {
		out = append(out, len(p.Sets))
	}
	return out
}

func TestA93_WorkDoneWithoutItsNumbersIsStoredAsDone(t *testing.T) {
	t.Parallel()
	// Given a user who did a rotation's session on Monday, with numbers for the bench, the chin-up and the plank
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": "# Push\n\n## Day 1\n\n| Exercise | Sets × Reps |\n|---|---|\n" +
		"| Flat BB Bench Press | 3 × 8–10 |\n| Pull Up | 3 × 5–8 |\n| Chin Up | 3 × 5–8 |\n| Plank | 2 × 30–60 s |\n"})
	aaron.RecordWorkout(t, hewntest.Workout().Ordinal(1).
		Done(1, hewntest.Sets(3, 8, 80)).Done(2, hewntest.Sets(3, 6, 0)).Done(3, hewntest.Sets(3, 5, 0)).Done(4, hewntest.Holds(2, 60)).Build())

	// When on Wednesday they say they did the bench, chin-ups in place of the pull-ups and an extra plank,
	// without the numbers for any of them
	clk.advance(48 * time.Hour)
	chinUp, plank := hewntest.Movement().Name("Chin Up"), hewntest.Movement().Name("Plank")
	recap := func() *hewntest.WorkoutBuilder {
		return hewntest.Workout().Ordinal(1).Done(1, nil).Swapped(2, chinUp, "equipment_busy", nil).Dropped(3, "time").Dropped(4, "time")
	}
	rec := aaron.RecordWorkout(t, recap().Did(plank, nil).Build())
	c := committedWorkout(t, rec)

	// Then the preview and the commit say each was done with its sets not recorded, the session is complete, and nothing warns
	want := []string{
		"Records Session 1 on 2026-10-14 at Home",
		"Completes Session 1",
		"Records slot 1 Flat BB Bench Press as done, sets not recorded",
		"Swaps slot 2 Pull Up for Chin Up (equipment_busy), sets not recorded",
		"Drops slot 3 Chin Up (time)",
		"Drops slot 4 Plank (time)",
		"Adds Plank, sets not recorded",
		"Starts pass 3: next session becomes Session 1",
	}
	if diff := cmp.Diff(want, c.Effects); diff != "" || len(c.Warnings) != 0 {
		t.Errorf("effects (-want +got):\n%s\nwarnings %q", diff, c.Warnings)
	}
	// And each reads back with its status and an empty list of sets
	for i, status := range []string{"done", "swapped", "dropped", "dropped", "added"} {
		if p := c.Record.Performances[i]; p.Status != status || p.Sets == nil || len(p.Sets) != 0 {
			t.Errorf("performance %d = %+v, want %s with an empty list of sets", i, p, status)
		}
	}

	// And the next session read shows, for each movement, Monday's performance with its numbers, even one deep
	lastSets := func(history int) map[string][]int {
		t.Helper()
		var read sessionRead
		aaron.Decode(t, "get_next_session", map[string]any{"history": history}, &read)
		out := map[string][]int{}
		for _, sl := range read.Session.Slots {
			out[sl.DocumentName] = setCounts(sl.LastPerformances)
		}
		return out
	}
	monday := map[string][]int{"Flat BB Bench Press": {3}, "Pull Up": {3}, "Chin Up": {3}, "Plank": {2}}
	for _, history := range []int{1, 5} {
		if diff := cmp.Diff(monday, lastSets(history)); diff != "" {
			t.Errorf("last performances' sets, history %d (-want +got):\n%s", history, diff)
		}
	}

	// And the progression shows both and counts both, as the movement list does
	for name, sets := range map[string][]int{"Flat BB Bench Press": {0, 3}, "Chin Up": {0, 3}, "Plank": {0, 2}} {
		var prog progression
		aaron.Decode(t, "get_progression", map[string]any{"name": name}, &prog)
		if diff := cmp.Diff(sets, setCounts(prog.Performances)); diff != "" || prog.Total != 2 {
			t.Errorf("%s: total %d, sets (-want +got):\n%s", name, prog.Total, diff)
		}
		if m := movementNamed(t, aaron, name); m.PerformanceCount != 2 || m.LastPerformedOn == nil || *m.LastPerformedOn != "2026-10-14" {
			t.Errorf("%s in list_movements = %+v, want 2 performances, the last on 2026-10-14", name, m)
		}
	}

	// When they find the numbers and correct the workout, then the effects say which sets were added
	fixed := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, recap().
		Done(1, hewntest.Reps(82.5, 8, 7)).
		Swapped(2, chinUp, "equipment_busy", hewntest.Holds(1, 6)).
		Did(plank, hewntest.Holds(1, 50)).Build()))
	want = []string{
		"Updates workout " + rec.ID + ": Session 1 on 2026-10-14 at Home",
		"Changes slot 1 Flat BB Bench Press: adds set 1 8 at 82.5 kg, adds set 2 7 at 82.5 kg",
		"Changes slot 2 Pull Up: adds set 1 6",
		"Changes added Plank: adds set 1 50 s",
	}
	if diff := cmp.Diff(want, fixed.Effects); diff != "" {
		t.Errorf("sets added (-want +got):\n%s", diff)
	}
	// And the session read shows the workout now
	now := map[string][]int{"Flat BB Bench Press": {2, 3}, "Pull Up": {3}, "Chin Up": {1, 3}, "Plank": {1, 2}}
	if diff := cmp.Diff(now, lastSets(5)); diff != "" {
		t.Errorf("last performances' sets once corrected (-want +got):\n%s", diff)
	}
}

func TestA93_ADropThatWasInFactDoneIsCorrectedWithoutItsNumbers(t *testing.T) {
	t.Parallel()
	// Given a user whose cardio day was stored as dropped, though they rode
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportProgram(t, cardioProgram())
	rec := aaron.RecordWorkout(t, hewntest.Workout().Session(1, 1).Dropped(1, "other").Build())

	// When a correction records it as done, with sets left out since the user doesn't know the time
	c := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID,
		hewntest.Workout().Session(1, 1).Perf(map[string]any{"slot": 1, "status": "done"}).Build()))

	// Then the effects say it was done and that its sets aren't recorded
	want := []string{
		"Updates workout " + rec.ID + ": Week 1 Day 1 on " + c.Record.PerformedOn + " at Home",
		"Changes slot 1 Outdoor Ride: dropped (other) → done, sets not recorded",
	}
	if diff := cmp.Diff(want, c.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}

	// And the session read has no performance of the ride to show, while its progression has one
	var read sessionRead
	aaron.Decode(t, "get_next_session", map[string]any{"session": map[string]any{"week": 1, "day": 1}}, &read)
	if last := read.Session.Slots[0].LastPerformances; last == nil || len(last) != 0 {
		t.Errorf("last performances = %+v, want an empty list", last)
	}
	var prog progression
	aaron.Decode(t, "get_progression", map[string]any{"name": "Outdoor Ride"}, &prog)
	if prog.Total != 1 || len(prog.Performances) != 1 || prog.Performances[0].Status != "done" || prog.Performances[0].Sets == nil {
		t.Errorf("progression = %+v, want the ride, done", prog)
	}
}
