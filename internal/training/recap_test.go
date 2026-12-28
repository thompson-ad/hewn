package training

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

// The recap tables run against one small program: Week 1 has three days,
// and Day 1 has four slots that cover every laterality and unit.
var (
	pullUp     = Movement{ID: NewID(KindMovement), Name: "Pull Up", LibraryID: "pull-up", RepUnit: Reps, Laterality: Bilateral}
	splitSquat = Movement{ID: NewID(KindMovement), Name: "RFE DB Split Squat", LibraryID: "rfe-db-split-squat", RepUnit: Reps, Laterality: Unilateral}
	sidePlank  = Movement{ID: NewID(KindMovement), Name: "Side Plank", LibraryID: "side-plank", RepUnit: Seconds, Laterality: Unilateral}
	adduction  = Movement{ID: NewID(KindMovement), Name: "Hip Adduction Machine", LibraryID: "hip-adduction-machine", RepUnit: Reps, Laterality: Bilateral}
	chinUp     = Movement{ID: NewID(KindMovement), Name: "Chin Up", LibraryID: "chin-up", RepUnit: Reps, Laterality: Bilateral}
	plank      = Movement{ID: NewID(KindMovement), Name: "Plank", LibraryID: "plank", RepUnit: Seconds, Laterality: Bilateral}
	curlAlt    = Movement{ID: NewID(KindMovement), Name: "Alternating Curl", RepUnit: Reps, Laterality: Alternating}
	pressA     = Movement{ID: NewID(KindMovement), Name: "Paused Bench", LibraryID: "flat-bb-bench-press", RepUnit: Reps, Laterality: Bilateral}
	pressB     = Movement{ID: NewID(KindMovement), Name: "Competition Bench", LibraryID: "flat-bb-bench-press", RepUnit: Reps, Laterality: Bilateral}
	recapTime  = time.Date(2026, 10, 12, 23, 30, 0, 0, time.UTC) // already 2026-10-13 in Auckland
	recapToday = "2026-10-12"
)

func recapMovements() Movements {
	ms := Movements{Aliases: map[string]string{}}
	for _, m := range []Movement{pullUp, splitSquat, sidePlank, adduction, chinUp, plank, curlAlt, pressA, pressB} {
		ms.List = append(ms.List, m)
		ms.Aliases[Key(m.Name)] = m.ID
	}
	ms.Aliases[Key("Chins")] = chinUp.ID
	return ms
}

func recapProgram() *ProgramSnapshot {
	slot := func(pos int, m Movement, sets, lo, hi int) Slot {
		return Slot{Position: pos, DocumentName: m.Name, Movement: m, Prescription: Prescription{Sets: sets, Min: lo, Max: hi, Unit: m.RepUnit}}
	}
	return &ProgramSnapshot{
		ID: "prg_test", Title: "Test", ResumeOrdinal: 1, Sessions: []SessionState{
			{SessionOut: Labelled(1, 1, 1, "Push")}, {SessionOut: Labelled(2, 1, 2, "")}, {SessionOut: Labelled(3, 1, 3, "")},
		},
		Active: true,
		Slots: map[int][]Slot{
			1: {slot(1, pullUp, 3, 5, 8), slot(2, splitSquat, 3, 8, 10), slot(3, sidePlank, 2, 30, 45), slot(4, adduction, 2, 12, 15)},
			2: {slot(1, chinUp, 3, 5, 8)},
			3: {slot(1, plank, 2, 30, 60)},
		},
	}
}

// day1 is a complete, valid recap of Week 1 Day 1: every slot done.
func day1() WorkoutIn {
	return WorkoutIn{
		Session: &SessionRef{Week: 1, Day: 1},
		Gym:     "Home",
		Performances: []PerformanceIn{
			{Slot: 1, Status: Done, Sets: []SetIn{{Value: 8, Load: new(float64(10))}, {Value: 8, Load: new(float64(10))}, {Value: 7, Load: new(float64(10))}}},
			{Slot: 2, Status: Done, Sets: []SetIn{{Side: Left, Value: 10, Load: new(float64(20))}, {Side: Right, Value: 10, Load: new(float64(20))}}},
			{Slot: 3, Status: Done, Sets: []SetIn{{Side: Left, Value: 40}, {Side: Right, Value: 35}}},
			{Slot: 4, Status: Done, Sets: []SetIn{{Value: 15, Load: new(float64(50))}}},
		},
	}
}

func recap(in WorkoutIn) Recap {
	return Recap{In: in, Program: recapProgram(), Movements: recapMovements(), Profile: DefaultProfile("2026-10-01T00:00:00Z")}
}

func planWorkout(t *testing.T, r Recap) WorkoutPlan {
	t.Helper()
	lib, err := LoadLibrary()
	if err != nil {
		t.Fatal(err)
	}
	p, perr := PlanWorkout(r, lib, recapTime)
	if perr != nil {
		t.Fatalf("PlanWorkout = %v", perr)
	}
	return p
}

func planWorkoutErr(t *testing.T, r Recap) string {
	t.Helper()
	lib, err := LoadLibrary()
	if err != nil {
		t.Fatal(err)
	}
	_, perr := PlanWorkout(r, lib, recapTime)
	if perr == nil {
		t.Fatal("PlanWorkout succeeded, want an error")
	}
	return perr.Error()
}

func TestPlanWorkoutRecordsEverySlotDone(t *testing.T) {
	t.Parallel()
	lib, _ := LoadLibrary()
	p := planWorkout(t, recap(day1()))

	kg := KG
	set := func(pos int, side Side, value float64, l *float64) SetOut {
		s := SetOut{Position: pos, Side: side, Value: value, Unit: Reps, Load: l}
		if l != nil {
			s.LoadUnit = &kg
		}
		return s
	}
	brief := func(m Movement) *MovementBrief { return new(m.Brief(lib)) }
	done := func(pos int, m Movement, sets ...SetOut) PerformanceOut {
		return PerformanceOut{Position: pos, Slot: new(pos), Status: Done, Movement: brief(m), Prescribed: brief(m), Sets: sets}
	}
	plankLeft, plankRight := set(1, Left, 40, nil), set(2, Right, 35, nil)
	plankLeft.Unit, plankRight.Unit = Seconds, Seconds
	want := WorkoutOut{
		ProgramID:   new("prg_test"),
		Session:     new(Labelled(1, 1, 1, "Push")),
		PerformedOn: recapToday,
		Gym:         "Home",
		Performances: []PerformanceOut{
			done(1, pullUp, set(1, None, 8, new(float64(10))), set(2, None, 8, new(float64(10))), set(3, None, 7, new(float64(10)))),
			done(2, splitSquat, set(1, Left, 10, new(float64(20))), set(2, Right, 10, new(float64(20)))),
			done(3, sidePlank, plankLeft, plankRight),
			done(4, adduction, set(1, None, 15, new(float64(50)))),
		},
	}
	if diff := cmp.Diff(want, p.Workout.Out(lib)); diff != "" {
		t.Errorf("record (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"Records Week 1 Day 1 on 2026-10-12 at Home", "Completes Week 1 Day 1", "Next session becomes Week 1 Day 2"}, p.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
	if len(p.Warnings) != 0 || len(p.Create) != 0 {
		t.Errorf("warnings %q, create %v; want none", p.Warnings, p.Create)
	}
	for i, target := range p.Targets {
		if want := (MovementTarget{ID: []Movement{pullUp, splitSquat, sidePlank, adduction}[i].ID, New: -1}); target != want {
			t.Errorf("target %d = %+v, want %+v", i, target, want)
		}
	}
	if p.Position.Next == nil || p.Position.Next.Ordinal != 2 || p.Position.CompletedSessions != 1 {
		t.Errorf("position = %+v", p.Position)
	}
}

// with replaces Day 1's performance at index i (slot i+1).
func with(i int, perf PerformanceIn) WorkoutIn {
	in := day1()
	in.Performances[i] = perf
	return in
}

// plus adds a performance to Day 1's recap.
func plus(perfs ...PerformanceIn) WorkoutIn {
	in := day1()
	in.Performances = append(in.Performances, perfs...)
	return in
}

var tenReps = []SetIn{{Value: 10, Load: new(float64(30))}}

// Design §5.5 step 4: every cell of the status table, valid and invalid.
func TestPlanWorkoutStatusTable(t *testing.T) {
	t.Parallel()
	byName := func(n string) *MovementRef { return &MovementRef{Name: n} }
	byID := func(id string) *MovementRef { return &MovementRef{ID: id} }
	tests := []struct {
		name    string
		in      WorkoutIn
		wantErr string // "" means valid
	}{
		// done
		{"done: slot, no movement, no reason, sets", day1(), ""},
		{"done: the slot's movement by id", with(0, PerformanceIn{Slot: 1, Status: Done, Movement: byID(pullUp.ID), Sets: tenReps}), ""},
		{"done: the slot's movement by alias", with(0, PerformanceIn{Slot: 1, Status: Done, Movement: byName("pull  up"), Sets: tenReps}), ""},
		{"done: no slot", with(0, PerformanceIn{Status: Done, Sets: tenReps}),
			"invalid_input: performances[0].slot: a done performance needs the slot it answers Next: give slot: the slot's position in the session"},
		{"done: another movement", with(0, PerformanceIn{Slot: 1, Status: Done, Movement: byID(chinUp.ID), Sets: tenReps}),
			"invalid_input: performances[0].movement: Chin Up is not slot 1's movement (Pull Up) Next: use swapped when a different movement was done"},
		{"done: a reason", with(0, PerformanceIn{Slot: 1, Status: Done, Reason: Time, Sets: tenReps}),
			"invalid_input: performances[0].reason: a done performance has no reason Next: omit reason, or use swapped if a different movement was done"},
		{"done: no sets", with(0, PerformanceIn{Slot: 1, Status: Done}), ""},

		// swapped
		{"swapped: slot, other movement, reason, sets", with(0, PerformanceIn{Slot: 1, Status: Swapped, Movement: byName("Chins"), Reason: EquipmentBusy, Sets: tenReps}), ""},
		{"swapped: no slot", with(0, PerformanceIn{Status: Swapped, Movement: byName("Chins"), Reason: EquipmentBusy, Sets: tenReps}),
			"invalid_input: performances[0].slot: a swapped performance needs the slot it answers Next: give slot: the slot's position in the session"},
		{"swapped: no movement", with(0, PerformanceIn{Slot: 1, Status: Swapped, Reason: EquipmentBusy, Sets: tenReps}),
			"invalid_input: performances[0].movement: a swapped performance needs the movement done instead"},
		{"swapped: the slot's own movement", with(0, PerformanceIn{Slot: 1, Status: Swapped, Movement: byName("Pull Up"), Reason: EquipmentBusy, Sets: tenReps}),
			"invalid_input: performances[0].movement: Pull Up is slot 1's own movement Next: use done when the slot's movement was done"},
		{"swapped: no reason", with(0, PerformanceIn{Slot: 1, Status: Swapped, Movement: byName("Chins"), Sets: tenReps}), ""},
		{"swapped: no sets", with(0, PerformanceIn{Slot: 1, Status: Swapped, Movement: byName("Chins"), Reason: EquipmentBusy}), ""},

		// dropped
		{"dropped: slot, reason", with(3, PerformanceIn{Slot: 4, Status: Dropped, Reason: Time}), ""},
		{"dropped: no slot", with(3, PerformanceIn{Status: Dropped, Reason: Time}),
			"invalid_input: performances[3].slot: a dropped performance needs the slot it answers Next: give slot: the slot's position in the session"},
		{"dropped: a movement", with(3, PerformanceIn{Slot: 4, Status: Dropped, Movement: byName("Plank"), Reason: Time}),
			"invalid_input: performances[3].movement: a dropped performance has no movement Next: use swapped if another movement was done instead"},
		{"dropped: no reason", with(3, PerformanceIn{Slot: 4, Status: Dropped}), ""},
		{"dropped: sets", with(3, PerformanceIn{Slot: 4, Status: Dropped, Reason: Time, Sets: tenReps}),
			"invalid_input: performances[3].sets: a dropped performance has no sets Next: use done or swapped if any of it was done"},

		// added
		{"added: movement, reason, sets", plus(PerformanceIn{Status: Added, Movement: byName("Plank"), Reason: Preference, Sets: []SetIn{{Value: 60}}}), ""},
		{"added: the same movement as a slot", plus(PerformanceIn{Status: Added, Movement: byID(pullUp.ID), Reason: Preference, Sets: tenReps}), ""},
		{"added: a slot", plus(PerformanceIn{Slot: 2, Status: Added, Movement: byName("Plank"), Reason: Preference, Sets: []SetIn{{Value: 60}}}),
			"invalid_input: performances[4].slot: an added performance has no slot Next: omit slot, or use done or swapped for a slot's work"},
		{"added: no movement", plus(PerformanceIn{Status: Added, Reason: Preference, Sets: tenReps}),
			"invalid_input: performances[4].movement: an added performance needs its movement"},
		{"added: no reason, as in a one-off", plus(PerformanceIn{Status: Added, Movement: byName("Plank"), Sets: []SetIn{{Value: 60}}}), ""},
		{"added: no sets", plus(PerformanceIn{Status: Added, Movement: byName("Plank"), Reason: Preference}), ""},

		// status and reason values
		{"an unknown status", with(0, PerformanceIn{Slot: 1, Status: "partial", Sets: tenReps}),
			`invalid_input: performances[0].status: "partial" is not done, swapped, dropped or added`},
		{"no status for a slot", with(0, PerformanceIn{Slot: 1, Sets: tenReps}),
			"invalid_input: performances[0].status: a performance against a session needs its status Next: give done, swapped or dropped for a slot's work, or added for work with no slot"},
		{"no status for work with no slot", plus(PerformanceIn{Movement: byName("Plank"), Sets: []SetIn{{Value: 60}}}),
			"invalid_input: performances[4].status: a performance against a session needs its status Next: give done, swapped or dropped for a slot's work, or added for work with no slot"},
		{"an unknown reason", with(3, PerformanceIn{Slot: 4, Status: Dropped, Reason: "bored"}),
			`invalid_input: performances[3].reason: "bored" is not a reason: use equipment_busy, equipment_unavailable, time, pain, preference, fatigue, other Next: use other, with the details in notes`},
		{"every reason is accepted", with(3, PerformanceIn{Slot: 4, Status: Dropped, Reason: Other}), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.wantErr == "" {
				planWorkout(t, recap(tt.in))
				return
			}
			if got := planWorkoutErr(t, recap(tt.in)); got != tt.wantErr {
				t.Errorf("error\n got %s\nwant %s", got, tt.wantErr)
			}
		})
	}
}

// Design §5.5 step 4: slots appear at most once, every slot appears, and
// movement refs resolve as §5.1 says, with an unresolved name refused.
func TestPlanWorkoutSlotsAndMovements(t *testing.T) {
	t.Parallel()
	missing := day1()
	missing.Performances = missing.Performances[:2]
	missingOne := day1()
	missingOne.Performances = missingOne.Performances[1:]
	tests := []struct {
		name    string
		in      WorkoutIn
		wantErr string
	}{
		{"two slots missing", missing,
			"invalid_input: performances: Week 1 Day 1 has 2 slots missing from the recap: slot 3 Side Plank, slot 4 Hip Adduction Machine Next: give every slot a performance: done, swapped or dropped"},
		{"one slot missing", missingOne,
			"invalid_input: performances: Week 1 Day 1 has a slot missing from the recap: slot 1 Pull Up Next: give every slot a performance: done, swapped or dropped"},
		{"a slot twice", plus(PerformanceIn{Slot: 1, Status: Done, Sets: tenReps}),
			"invalid_input: performances[4].slot: slot 1 already has a performance (performances[0]) Next: give each slot one performance; extra work is an added performance"},
		{"a slot past the end", plus(PerformanceIn{Slot: 5, Status: Dropped, Reason: Time}),
			"invalid_input: performances[4].slot: there is no slot 5: the session has slots 1–4"},
		{"a negative slot", plus(PerformanceIn{Slot: -1, Status: Dropped, Reason: Time}),
			"invalid_input: performances[4].slot: there is no slot -1: the session has slots 1–4"},
		{"an unresolved name", plus(PerformanceIn{Status: Added, Movement: &MovementRef{Name: "Mystery Lift"}, Reason: Other, Sets: tenReps}),
			`invalid_input: performances[4].movement.name: "Mystery Lift" matches none of your movements and no library entry Next: search_library may know it by another name; or use {create: …} or a movement id`},
		{"an id of another kind", plus(PerformanceIn{Status: Added, Movement: &MovementRef{ID: "wo_" + strings.Repeat("0", 26)}, Reason: Other, Sets: tenReps}),
			"invalid_input: performances[4].movement.id: expected a movement id (mov_…), got wo_…"},
		{"an id that is not the user's", plus(PerformanceIn{Status: Added, Movement: &MovementRef{ID: NewID(KindMovement)}, Reason: Other, Sets: tenReps}),
			"not_found: performances[4].movement.id: you have no movement with that id Next: list_movements shows your movements and their ids"},
		{"two of the ref's forms", plus(PerformanceIn{Status: Added, Movement: &MovementRef{ID: pullUp.ID, Name: "Pull Up"}, Reason: Other, Sets: tenReps}),
			"invalid_input: performances[4].movement: give exactly one of id, name or create"},
		{"an ambiguous name", plus(PerformanceIn{Status: Added, Movement: &MovementRef{Name: "Flat BB Bench Press"}, Reason: Other, Sets: tenReps}),
			`invalid_input: performances[4].movement.name: "Flat BB Bench Press" matches library entry flat-bb-bench-press, which 2 of your movements link to: Paused Bench (` + pressA.ID + `), Competition Bench (` + pressB.ID + `) Next: pass {id: …} with the one this name means`},
		{"a create whose name is taken", plus(PerformanceIn{Status: Added, Movement: &MovementRef{Create: &MovementCreate{Name: "Chins", RepUnit: Reps, Laterality: Bilateral}}, Reason: Other, Sets: tenReps}),
			`conflict: performances[4].movement.create.name: "Chins" already names your movement Chin Up (` + chinUp.ID + `) Next: pass {id: "` + chinUp.ID + `"} to use it, or choose another name`},
		{"a create without a rep unit", plus(PerformanceIn{Status: Added, Movement: &MovementRef{Create: &MovementCreate{Name: "Sled Push", Laterality: Bilateral}}, Reason: Other, Sets: tenReps}),
			"invalid_input: performances[4].movement.create.rep_unit: rep_unit (reps or seconds) is required when there is no library_id"},
		{"two different creates with one name", plus(
			PerformanceIn{Status: Added, Movement: &MovementRef{Create: &MovementCreate{Name: "Sled Push", RepUnit: Reps, Laterality: Bilateral}}, Reason: Other, Sets: tenReps},
			PerformanceIn{Status: Added, Movement: &MovementRef{Create: &MovementCreate{Name: "sled push", RepUnit: Seconds, Laterality: Bilateral}}, Reason: Other, Sets: []SetIn{{Value: 30}}}),
			"conflict: performances[5].movement: another performance creates a different movement named sled push Next: create it once and refer to it by the same name, or give one a different name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := planWorkoutErr(t, recap(tt.in)); !strings.HasPrefix(got, tt.wantErr) {
				t.Errorf("error\n got %s\nwant %s", got, tt.wantErr)
			}
		})
	}
}

func TestPlanWorkoutPlansCreations(t *testing.T) {
	t.Parallel()
	sled := &MovementRef{Create: &MovementCreate{Name: "Sled Push", RepUnit: Reps, Laterality: Bilateral}}
	p := planWorkout(t, recap(plus(
		// A name that matches a library entry the user has no movement for.
		PerformanceIn{Status: Added, Movement: &MovementRef{Name: "Push Up"}, Reason: Preference, Sets: []SetIn{{Value: 20}}},
		// An unlinked creation, then the same one again by the same create.
		PerformanceIn{Status: Added, Movement: sled, Reason: Preference, Sets: []SetIn{{Value: 10, Load: new(float64(40))}}},
		PerformanceIn{Status: Added, Movement: sled, Reason: Preference, Sets: []SetIn{{Value: 8, Load: new(float64(60))}}},
		// A creation linked by library id.
		PerformanceIn{Status: Added, Movement: &MovementRef{Create: &MovementCreate{LibraryID: "plank-kneeling"}}, Reason: Pain, Sets: []SetIn{{Value: 30}}},
	)))
	wantCreate := []Movement{
		{Name: "Push Up", LibraryID: "push-up", RepUnit: Reps, Laterality: Bilateral},
		{Name: "Sled Push", RepUnit: Reps, Laterality: Bilateral},
		{Name: "Plank - Kneeling", LibraryID: "plank-kneeling", RepUnit: Seconds, Laterality: Bilateral},
	}
	if diff := cmp.Diff(wantCreate, p.Create); diff != "" {
		t.Errorf("create (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]MovementTarget{{New: 0}, {New: 1}, {New: 1}, {New: 2}}, p.Targets[4:]); diff != "" {
		t.Errorf("targets (-want +got):\n%s", diff)
	}
	wantEffects := []string{
		"Records Week 1 Day 1 on 2026-10-12 at Home",
		"Completes Week 1 Day 1",
		"Adds Push Up (preference)",
		"Adds Sled Push (preference)",
		"Adds Sled Push (preference)",
		"Adds Plank - Kneeling (pain)",
		"Creates movement Push Up (linked to library push-up)",
		"Creates movement Sled Push (unlinked)",
		"Creates movement Plank - Kneeling (linked to library plank-kneeling), in the plank family with your Plank (" + plank.ID + ")",
		"Next session becomes Week 1 Day 2",
	}
	if diff := cmp.Diff(wantEffects, p.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
	lib, _ := LoadLibrary()
	if got := p.Workout.Out(lib).Performances[4].Movement; got.ID != "" || got.Library == nil || got.Library.ID != "push-up" {
		t.Errorf("planned movement brief = %+v, want no id, linked to push-up", got)
	}
}

// Design §5.5 step 5: every set rule.
func TestNormaliseSet(t *testing.T) {
	t.Parallel()
	kg, lb := KG, LB
	tests := []struct {
		name    string
		in      SetIn
		m       Movement
		units   LoadUnit
		want    SetOut
		wantErr string
	}{
		{"reps with a load in the profile's units", SetIn{Value: 8, Load: new(float64(80))}, pullUp, KG,
			SetOut{Side: None, Value: 8, Unit: Reps, Load: new(float64(80)), LoadUnit: &kg}, ""},
		{"the load unit defaults to lb for an lb profile", SetIn{Value: 8, Load: new(float64(175))}, pullUp, LB,
			SetOut{Side: None, Value: 8, Unit: Reps, Load: new(float64(175)), LoadUnit: &lb}, ""},
		{"an explicit load unit is kept", SetIn{Value: 8, Load: new(float64(175)), LoadUnit: LB}, pullUp, KG,
			SetOut{Side: None, Value: 8, Unit: Reps, Load: new(float64(175)), LoadUnit: &lb}, ""},
		{"no load is not recorded", SetIn{Value: 8, Notes: "  can't remember the weight "}, pullUp, KG,
			SetOut{Side: None, Value: 8, Unit: Reps, Notes: new("can't remember the weight")}, ""},
		{"zero load is unloaded", SetIn{Value: 8, Load: new(float64(0))}, pullUp, KG,
			SetOut{Side: None, Value: 8, Unit: Reps, Load: new(float64(0)), LoadUnit: &kg}, ""},
		{"negative load is assisted", SetIn{Value: 8, Load: new(float64(-20))}, pullUp, KG,
			SetOut{Side: None, Value: 8, Unit: Reps, Load: new(float64(-20)), LoadUnit: &kg}, ""},
		{"zero reps", SetIn{Value: 0}, pullUp, KG, SetOut{Side: None, Value: 0, Unit: Reps}, ""},
		{"1000 reps", SetIn{Value: 1000}, pullUp, KG, SetOut{Side: None, Value: 1000, Unit: Reps}, ""},
		{"an explicit none side", SetIn{Side: None, Value: 5}, pullUp, KG, SetOut{Side: None, Value: 5, Unit: Reps}, ""},
		{"unit given and equal", SetIn{Unit: Reps, Value: 5}, pullUp, KG, SetOut{Side: None, Value: 5, Unit: Reps}, ""},
		{"seconds default from the movement", SetIn{Value: 45.5}, plank, KG, SetOut{Side: None, Value: 45.5, Unit: Seconds}, ""},
		{"43200 seconds", SetIn{Value: 43200}, plank, KG, SetOut{Side: None, Value: 43200, Unit: Seconds}, ""},
		{"unilateral left", SetIn{Side: Left, Value: 10}, splitSquat, KG, SetOut{Side: Left, Value: 10, Unit: Reps}, ""},
		{"unilateral right", SetIn{Side: Right, Value: 10}, splitSquat, KG, SetOut{Side: Right, Value: 10, Unit: Reps}, ""},
		{"alternating has no side", SetIn{Value: 12}, curlAlt, KG, SetOut{Side: None, Value: 12, Unit: Reps}, ""},

		{"reps on a seconds movement", SetIn{Unit: Reps, Value: 30}, plank, KG, SetOut{},
			"invalid_input: unit: Plank counts seconds, not reps Next: omit unit to use the movement's"},
		{"seconds on a reps movement", SetIn{Unit: Seconds, Value: 30}, pullUp, KG, SetOut{},
			"invalid_input: unit: Pull Up counts reps, not seconds Next: omit unit to use the movement's"},
		{"an unknown unit", SetIn{Unit: "metres", Value: 30}, pullUp, KG, SetOut{}, `invalid_input: unit: "metres" is not reps or seconds`},
		{"fractional reps", SetIn{Value: 7.5}, pullUp, KG, SetOut{}, "invalid_input: value: reps are whole numbers from 0 to 1000, not 7.5 Next: give the reps done in the set, a whole number; a part rep goes in the set's notes"},
		{"negative reps", SetIn{Value: -1}, pullUp, KG, SetOut{}, "invalid_input: value: reps are whole numbers from 0 to 1000, not -1 Next: give the reps done in the set, a whole number; a part rep goes in the set's notes"},
		{"1001 reps", SetIn{Value: 1001}, pullUp, KG, SetOut{}, "invalid_input: value: reps are whole numbers from 0 to 1000, not 1001 Next: give the reps done in the set, a whole number; a part rep goes in the set's notes"},
		{"negative seconds", SetIn{Value: -5}, plank, KG, SetOut{}, "invalid_input: value: seconds run from 0 to 43200, not -5 Next: give the seconds the set lasted, at most 43200"},
		{"43201 seconds", SetIn{Value: 43201}, plank, KG, SetOut{}, "invalid_input: value: seconds run from 0 to 43200, not 43201 Next: give the seconds the set lasted, at most 43200"},
		{"unilateral without a side", SetIn{Value: 10}, splitSquat, KG, SetOut{},
			"invalid_input: side: RFE DB Split Squat is unilateral: record left and right sets separately Next: give each set side: left or right"},
		{"unilateral with side none", SetIn{Side: None, Value: 10}, splitSquat, KG, SetOut{},
			"invalid_input: side: RFE DB Split Squat is unilateral: record left and right sets separately Next: give each set side: left or right"},
		{"bilateral with a side", SetIn{Side: Left, Value: 10}, pullUp, KG, SetOut{},
			"invalid_input: side: Pull Up is bilateral, so its sets have no side Next: omit side"},
		{"alternating with a side", SetIn{Side: Right, Value: 10}, curlAlt, KG, SetOut{},
			"invalid_input: side: Alternating Curl is alternating, so its sets have no side Next: omit side"},
		{"an unknown side", SetIn{Side: "both", Value: 10}, pullUp, KG, SetOut{}, `invalid_input: side: "both" is not left, right or none`},
		{"a load unit without a load", SetIn{Value: 10, LoadUnit: KG}, pullUp, KG, SetOut{},
			"invalid_input: load_unit: a load_unit needs a load Next: omit load_unit when the load isn't known, or give the load"},
		{"an unknown load unit", SetIn{Value: 10, Load: new(float64(5)), LoadUnit: "stone"}, pullUp, KG, SetOut{}, `invalid_input: load_unit: "stone" is not kg or lb`},
		{"a distance in km", SetIn{Value: 2700, Distance: new(18.4), DistanceUnit: Kilometres}, plank, KG,
			SetOut{Side: None, Value: 2700, Unit: Seconds, Distance: new(18.4), DistanceUnit: new(Kilometres)}, ""},
		{"a distance on reps, with a load", SetIn{Value: 1, Load: new(float64(40)), Distance: new(float64(20)), DistanceUnit: Metres}, pullUp, KG,
			SetOut{Side: None, Value: 1, Unit: Reps, Load: new(float64(40)), LoadUnit: &kg, Distance: new(float64(20)), DistanceUnit: new(Metres)}, ""},
		{"a distance of zero", SetIn{Value: 30, Distance: new(float64(0)), DistanceUnit: Metres}, plank, KG,
			SetOut{Side: None, Value: 30, Unit: Seconds, Distance: new(float64(0)), DistanceUnit: new(Metres)}, ""},
		{"the longest distance in m", SetIn{Value: 30, Distance: new(float64(1_000_000)), DistanceUnit: Metres}, plank, KG,
			SetOut{Side: None, Value: 30, Unit: Seconds, Distance: new(float64(1_000_000)), DistanceUnit: new(Metres)}, ""},
		{"the longest distance in km", SetIn{Value: 30, Distance: new(float64(1000)), DistanceUnit: Kilometres}, plank, KG,
			SetOut{Side: None, Value: 30, Unit: Seconds, Distance: new(float64(1000)), DistanceUnit: new(Kilometres)}, ""},
		{"the longest distance in mi", SetIn{Value: 30, Distance: new(float64(620)), DistanceUnit: Miles}, plank, KG,
			SetOut{Side: None, Value: 30, Unit: Seconds, Distance: new(float64(620)), DistanceUnit: new(Miles)}, ""},
		{"too far in m", SetIn{Value: 30, Distance: new(float64(1_000_001)), DistanceUnit: Metres}, plank, KG, SetOut{},
			"invalid_input: distance: a distance in m runs from 0 to 1000000, not 1000001 Next: give how far this one set went, at most 1000000 m, and check its unit"},
		{"too far in km", SetIn{Value: 30, Distance: new(1000.1), DistanceUnit: Kilometres}, plank, KG, SetOut{},
			"invalid_input: distance: a distance in km runs from 0 to 1000, not 1000.1 Next: give how far this one set went, at most 1000 km, and check its unit"},
		{"too far in mi", SetIn{Value: 30, Distance: new(620.1), DistanceUnit: Miles}, plank, KG, SetOut{},
			"invalid_input: distance: a distance in mi runs from 0 to 620, not 620.1 Next: give how far this one set went, at most 620 mi, and check its unit"},
		{"a negative distance", SetIn{Value: 30, Distance: new(float64(-1)), DistanceUnit: Kilometres}, plank, KG, SetOut{},
			"invalid_input: distance: a distance in km runs from 0 to 1000, not -1 Next: give how far this one set went, at most 1000 km, and check its unit"},
		{"a distance without a unit", SetIn{Value: 30, Distance: new(18.4)}, plank, KG, SetOut{},
			"invalid_input: distance_unit: a distance needs its unit Next: give distance_unit as m, km or mi; there is no default"},
		{"a distance unit without a distance", SetIn{Value: 30, DistanceUnit: Kilometres}, plank, KG, SetOut{},
			"invalid_input: distance_unit: a distance_unit needs a distance Next: omit distance_unit when the distance isn't known, or give the distance"},
		{"an unknown distance unit", SetIn{Value: 30, Distance: new(float64(5)), DistanceUnit: "yd"}, plank, KG, SetOut{},
			`invalid_input: distance_unit: "yd" is not m, km or mi Next: give the distance in m, km or mi`},
		{"a note too long", SetIn{Value: 10, Notes: strings.Repeat("x", MaxNote+1)}, pullUp, KG, SetOut{},
			"invalid_input: notes: the note is 2001 characters; the limit is 2000 Next: keep each note to 2000 characters; the workout, each performance and each set have a note of their own"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := normaliseSet(tt.in, tt.m, tt.units)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Errorf("error\n got %v\nwant %s", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("normaliseSet = %v", err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("set (-want +got):\n%s", diff)
			}
		})
	}
}

// Set errors carry the performance and set index.
func TestPlanWorkoutSetErrorsCarryTheirPath(t *testing.T) {
	t.Parallel()
	in := day1()
	in.Performances[1].Sets[1].Side = ""
	if got, want := planWorkoutErr(t, recap(in)), "invalid_input: performances[1].sets[1].side: RFE DB Split Squat is unilateral"; !strings.HasPrefix(got, want) {
		t.Errorf("error = %s, want prefix %s", got, want)
	}
	// A swapped-in movement's sets follow that movement, not the slot's.
	swap := with(2, PerformanceIn{Slot: 3, Status: Swapped, Movement: &MovementRef{Name: "Plank"}, Reason: Pain, Sets: []SetIn{{Side: Left, Value: 30}}})
	if got, want := planWorkoutErr(t, recap(swap)), "invalid_input: performances[2].sets[0].side: Plank is bilateral, so its sets have no side"; !strings.HasPrefix(got, want) {
		t.Errorf("error = %s, want prefix %s", got, want)
	}
}

// Design §5.5 steps 4 and 5: a recap has at least one performance, at most
// MaxPerformances, and at most MaxSets sets in each.
func TestPlanWorkoutSize(t *testing.T) {
	t.Parallel()
	planks := func(perfs, sets int) WorkoutIn {
		in := WorkoutIn{Gym: "Home", Performances: []PerformanceIn{}}
		for range perfs {
			in.Performances = append(in.Performances, PerformanceIn{Status: Added, Movement: &MovementRef{Name: "Plank"}, Sets: slices.Repeat([]SetIn{{Value: 60}}, sets)})
		}
		return in
	}
	longSlot := day1()
	longSlot.Performances[0].Sets = slices.Repeat(tenReps, MaxSets+1)
	const empty = "invalid_input: performances: a workout needs at least one performance Next: with nothing done, there is nothing to record"
	tests := []struct {
		name    string
		in      WorkoutIn
		wantErr string // "" means valid
	}{
		{"a one-off with no performances", planks(0, 1), empty},
		{"a one-off with null performances", WorkoutIn{Gym: "Home"}, empty},
		{"a session's recap with no performances names its slots", WorkoutIn{Session: &SessionRef{Ordinal: 1}, Gym: "Home"},
			"invalid_input: performances: Week 1 Day 1 has 4 slots missing from the recap: slot 1 Pull Up, slot 2 RFE DB Split Squat, slot 3 Side Plank, slot 4 Hip Adduction Machine " +
				"Next: give every slot a performance: done, swapped or dropped"},
		{"50 performances of 50 sets", planks(MaxPerformances, MaxSets), ""},
		{"51 performances", planks(MaxPerformances+1, 1), "invalid_input: performances: the workout has 51 performances; the limit is 50"},
		{"51 sets", planks(1, MaxSets+1), "invalid_input: performances[0].sets: the performance has 51 sets; the limit is 50"},
		{"51 sets in a slot", longSlot, "invalid_input: performances[0].sets: the performance has 51 sets; the limit is 50"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.wantErr == "" {
				planWorkout(t, recap(tt.in))
				return
			}
			if got := planWorkoutErr(t, recap(tt.in)); got != tt.wantErr {
				t.Errorf("error\n got %s\nwant %s", got, tt.wantErr)
			}
		})
	}
}

// Design §5.5 steps 1–3, 6 and 7: the session, the date, the gym, the
// bodyweight and the notes.
func TestPlanWorkoutHeader(t *testing.T) {
	t.Parallel()
	change := func(f func(*WorkoutIn)) WorkoutIn {
		in := day1()
		f(&in)
		return in
	}
	tests := []struct {
		name    string
		r       Recap
		wantErr string
	}{
		{"no active program", Recap{In: day1(), Movements: recapMovements(), Profile: DefaultProfile("")},
			"no_active_program: there is no active program to record a workout against Next: omit session to record a one-off, or import a program first"},
		{"no session", recap(change(func(in *WorkoutIn) { in.Session = &SessionRef{} })),
			"invalid_input: session: give ordinal, or week and day"},
		{"both session forms", recap(change(func(in *WorkoutIn) { in.Session.Ordinal = 1 })),
			"invalid_input: session: give ordinal, or week and day, not both"},
		{"a session the program lacks", recap(change(func(in *WorkoutIn) { in.Session = &SessionRef{Week: 4, Day: 1} })),
			"not_found: session: there is no Week 4 Day 1 in this program Next: get_program lists the sessions"},
		{"an ordinal the program lacks", recap(change(func(in *WorkoutIn) { in.Session = &SessionRef{Ordinal: 9} })),
			"not_found: session: there is no session 9 in this program (it has 3) Next: get_program lists the sessions"},
		{"a future date", recap(change(func(in *WorkoutIn) { in.PerformedOn = "2026-10-13" })),
			"invalid_input: performed_on: 2026-10-13 is in the future: today is 2026-10-12 in UTC Next: give the date it was done; " +
				"if that is today where the user is, the profile's timezone (UTC) is behind, and update_profile sets it"},
		{"not a date", recap(change(func(in *WorkoutIn) { in.PerformedOn = "12/10/2026" })),
			`invalid_input: performed_on: "12/10/2026" is not a date in the form YYYY-MM-DD Next: write it as YYYY-MM-DD, such as today's 2026-10-12, or leave it out for today`},
		{"an impossible date", recap(change(func(in *WorkoutIn) { in.PerformedOn = "2026-02-30" })),
			`invalid_input: performed_on: "2026-02-30" is not a date in the form YYYY-MM-DD Next: write it as YYYY-MM-DD, such as today's 2026-10-12, or leave it out for today`},
		{"not a date, in a correction, which keeps the stored date when it gives none",
			replacing(change(func(in *WorkoutIn) { in.PerformedOn = "12/10/2026" }), stored(t, "wo_stored", "2026-10-11", day1(), nil)),
			`invalid_input: performed_on: "12/10/2026" is not a date in the form YYYY-MM-DD Next: write it as YYYY-MM-DD, such as today's 2026-10-12, ` +
				`or leave it out to keep the workout's date (2026-10-11)`},
		{"no gym", recap(change(func(in *WorkoutIn) { in.Gym = "  " })),
			"invalid_input: gym: the gym is required Next: ask the user where they trained"},
		{"a gym too long", recap(change(func(in *WorkoutIn) { in.Gym = strings.Repeat("g", MaxGym+1) })),
			"invalid_input: gym: the gym is 201 characters; the limit is 200 Next: shorten it to 200 characters or fewer"},
		{"a workout note too long", recap(change(func(in *WorkoutIn) { in.Notes = strings.Repeat("n", MaxNote+1) })),
			"invalid_input: notes: the note is 2001 characters; the limit is 2000 Next: keep each note to 2000 characters; the workout, each performance and each set have a note of their own"},
		{"a performance note too long", recap(change(func(in *WorkoutIn) { in.Performances[2].Notes = strings.Repeat("n", MaxNote+1) })),
			"invalid_input: performances[2].notes: the note is 2001 characters; the limit is 2000 Next: keep each note to 2000 characters; the workout, each performance and each set have a note of their own"},
		{"a zero bodyweight", recap(change(func(in *WorkoutIn) { in.Bodyweight = &BodyweightIn{Value: 0} })),
			"invalid_input: bodyweight.value: must be more than 0, not 0"},
		{"a negative bodyweight", recap(change(func(in *WorkoutIn) { in.Bodyweight = &BodyweightIn{Value: -80} })),
			"invalid_input: bodyweight.value: must be more than 0, not -80"},
		{"a bodyweight in stone", recap(change(func(in *WorkoutIn) { in.Bodyweight = &BodyweightIn{Value: 12, Unit: "stone"} })),
			`invalid_input: bodyweight.unit: "stone" is not kg or lb`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := planWorkoutErr(t, tt.r); got != tt.wantErr {
				t.Errorf("error\n got %s\nwant %s", got, tt.wantErr)
			}
		})
	}
}

// A {name} that matches a library entry no movement links to plans a new
// movement under the entry's name; when that name is already one of the
// user's, the commit could not store it, so the plan is a conflict (§5.1).
func TestPlanWorkoutLibraryNameAlreadyTaken(t *testing.T) {
	t.Parallel()
	pulldown := Movement{ID: NewID(KindMovement), Name: "Machine Lat Pulldown", RepUnit: Reps, Laterality: Bilateral} // unlinked
	r := recap(plus(PerformanceIn{Status: Added, Movement: &MovementRef{Name: "Nautilus Nitro Lat Pulldown"}, Reason: Other, Sets: tenReps}))
	r.Movements.List = append(r.Movements.List, pulldown)
	r.Movements.Aliases[Key(pulldown.Name)] = pulldown.ID
	want := `conflict: performances[4].movement: "Nautilus Nitro Lat Pulldown" would create a movement named Machine Lat Pulldown, ` +
		`which already names your movement Machine Lat Pulldown (` + pulldown.ID + `) Next: pass {id: "` + pulldown.ID + `"}, ` +
		`or {create: {name: …, library_id: "machine-lat-pulldown"}} with another name`
	if got := planWorkoutErr(t, r); got != want {
		t.Errorf("error\n got %s\nwant %s", got, want)
	}
}

func TestPlanWorkoutDates(t *testing.T) {
	t.Parallel()
	auckland := recap(day1())
	auckland.Profile.Timezone = "Pacific/Auckland"
	backdated := recap(day1())
	backdated.In.PerformedOn = "2026-09-30"
	future := recap(day1())
	future.In.PerformedOn = "2026-10-14"
	future.Profile.Timezone = "Pacific/Auckland"
	tests := []struct {
		name string
		r    Recap
		want string
	}{
		{"today in UTC", recap(day1()), "2026-10-12"},
		{"23:30 UTC is tomorrow in Auckland", auckland, "2026-10-13"},
		{"backdated", backdated, "2026-09-30"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := planWorkout(t, tt.r).Workout.PerformedOn; got != tt.want {
				t.Errorf("performed_on = %s, want %s", got, tt.want)
			}
		})
	}
	if got := planWorkoutErr(t, future); !strings.Contains(got, "2026-10-14 is in the future: today is 2026-10-13 in Pacific/Auckland") {
		t.Errorf("future in Auckland: %s", got)
	}
	if got := Today(recapTime, "Not/AZone"); got != "2026-10-12" {
		t.Errorf("Today with an unknown zone = %s, want UTC's date", got)
	}
}

func TestPlanWorkoutTrimsAndDefaults(t *testing.T) {
	t.Parallel()
	in := day1()
	in.Gym = "  Home Gym "
	in.Notes = "  felt strong  "
	in.Performances[0].Notes = "   "
	in.Bodyweight = &BodyweightIn{Value: 82.5}
	lb := recap(in)
	lb.Profile.Units = LB
	p := planWorkout(t, lb)
	lib, _ := LoadLibrary()
	out := p.Workout.Out(lib)
	if out.Gym != "Home Gym" || out.Notes == nil || *out.Notes != "felt strong" || out.Performances[0].Notes != nil {
		t.Errorf("gym %q, notes %v, performance notes %v", out.Gym, out.Notes, out.Performances[0].Notes)
	}
	if diff := cmp.Diff(&Bodyweight{Value: 82.5, Unit: LB}, out.Bodyweight); diff != "" {
		t.Errorf("bodyweight (-want +got):\n%s", diff)
	}
	if u := out.Performances[0].Sets[0].LoadUnit; u == nil || *u != LB {
		t.Errorf("load unit = %v, want the profile's lb", u)
	}
	if got := p.Effects[len(p.Effects)-2]; got != "Records bodyweight 82.5 lb" {
		t.Errorf("bodyweight effect = %q", got)
	}
}

// Design §5.5 step 8: every warning.
func TestPlanWorkoutWarnings(t *testing.T) {
	t.Parallel()
	repeat := recap(day1())
	repeat.Program.Sessions[0].Workouts = 1
	repeat.Program.Workouts = []WorkoutRef{{ID: "wo_earlier", Ordinal: 1, PerformedOn: "2026-10-01"}}

	duplicate := recap(day1())
	duplicate.Program.Sessions[0].Workouts = 1
	duplicate.Program.Workouts = []WorkoutRef{{ID: "wo_same", Ordinal: 1, PerformedOn: recapToday}}
	duplicates := recap(day1())
	duplicates.Program.Sessions[0].Workouts = 3
	duplicates.Program.Workouts = []WorkoutRef{{ID: "wo_first", Ordinal: 1, PerformedOn: recapToday},
		{ID: "wo_before", Ordinal: 1, PerformedOn: "2026-10-01"}, {ID: "wo_second", Ordinal: 1, PerformedOn: recapToday}}

	otherSession := recap(day1())
	otherSession.Program.Sessions[1].Workouts = 1
	otherSession.Program.Workouts = []WorkoutRef{{ID: "wo_day2", Ordinal: 2, PerformedOn: recapToday}}

	skipped := recap(day1())
	skipped.Program.Sessions[0].Skipped = true

	beforeResume := recap(day1())
	beforeResume.Program.ResumeOrdinal = 2

	swapUnit := recap(with(0, PerformanceIn{Slot: 1, Status: Swapped, Movement: &MovementRef{Name: "Plank"}, Reason: EquipmentBusy, Sets: []SetIn{{Value: 60}}}))

	swapUnitNoSets := recap(with(0, PerformanceIn{Slot: 1, Status: Swapped, Movement: &MovementRef{Name: "Plank"}}))

	lbLoads := recap(day1())
	lbLoads.In.Performances[0].Sets[1].LoadUnit = LB
	lbLoads.In.Performances[0].Sets[2].LoadUnit = LB

	// Unlikely values: a date over a year back, a heavy load, a bodyweight out of range.
	change := func(f func(*Recap)) Recap {
		r := recap(day1())
		f(&r)
		return r
	}
	dated := func(d string) Recap { return change(func(r *Recap) { r.In.PerformedOn = d }) }
	loaded := func(load float64, units LoadUnit) Recap {
		return change(func(r *Recap) { r.Profile.Units, r.In.Performances[3].Sets[0].Load = units, new(load) })
	}
	weighing := func(value float64, unit LoadUnit) Recap {
		return change(func(r *Recap) { r.In.Bodyweight = &BodyweightIn{Value: value, Unit: unit} })
	}
	const mistake = "; the value or its unit may be a mistake"

	// The checks that need the program's import (decision 0049): a date before it, in the profile's timezone.
	imported := func(at, date, timezone string) Recap {
		return change(func(r *Recap) { r.Program.CreatedAt, r.In.PerformedOn, r.Profile.Timezone = at, date, timezone })
	}
	keptBeforeImport := replacing(day1(), stored(t, "wo_stored", "2026-10-01", day1(), nil))
	keptBeforeImport.Program.CreatedAt = "2026-10-05T10:00:00Z"
	oneOffBeforeImport := recap(WorkoutIn{Gym: "Home", PerformedOn: "2026-10-01",
		Performances: []PerformanceIn{{Status: Added, Movement: &MovementRef{Name: "Plank"}, Sets: []SetIn{{Value: 60}}}}})
	oneOffBeforeImport.Program.CreatedAt = "2026-10-05T10:00:00Z"
	// And the library's equipment: an assisted load on a movement that can't be assisted.
	assisted := func(slot int) Recap {
		return change(func(r *Recap) {
			for i := range r.In.Performances[slot-1].Sets {
				r.In.Performances[slot-1].Sets[i].Load = new(float64(-10))
			}
		})
	}

	tests := []struct {
		name string
		r    Recap
		want []string
	}{
		{"a first workout", recap(day1()), nil},
		{"a date before the program was imported", imported("2026-10-05T10:00:00Z", "2026-10-04", "UTC"),
			[]string{"the workout is dated 2026-10-04, before this program was added to Hewn on 2026-10-05"}},
		{"the day the program was imported", imported("2026-10-05T10:00:00Z", "2026-10-05", "UTC"), nil},
		{"the import's local date", imported("2026-10-04T12:00:00Z", "2026-10-04", "Pacific/Auckland"),
			[]string{"the workout is dated 2026-10-04, before this program was added to Hewn on 2026-10-05"}},
		{"the import's date in UTC", imported("2026-10-04T12:00:00Z", "2026-10-04", "UTC"), nil},
		{"a date more than a year back says only that", imported("2026-10-05T10:00:00Z", "1900-01-01", "UTC"),
			[]string{"the workout is dated 1900-01-01, more than a year before today (2026-10-12); the date may be a mistake"}},
		{"a correction that keeps a date before the import", keptBeforeImport, nil},
		{"a one-off before the import", oneOffBeforeImport, nil},
		{"an assisted pull-up", assisted(1), nil},
		{"an assisted machine", assisted(4), nil},
		{"an assisted dumbbell split squat", assisted(2),
			[]string{"RFE DB Split Squat has an assisted (negative) load, but it isn't a bodyweight or machine movement"}},
		{"an assisted unlinked movement", recap(plus(PerformanceIn{Status: Added, Movement: &MovementRef{ID: curlAlt.ID},
			Sets: []SetIn{{Value: 10, Load: new(float64(-5))}}})), nil},
		{"a repeat", repeat, []string{"Week 1 Day 1 already has a workout, so this one is a repeat"}},
		{"a possible duplicate", duplicate, []string{
			"Week 1 Day 1 already has a workout, so this one is a repeat",
			"there is already a workout for Week 1 Day 1 on 2026-10-12 (wo_same); this may be a duplicate",
		}},
		{"several possible duplicates warn once", duplicates, []string{
			"Week 1 Day 1 already has a workout, so this one is a repeat",
			"there are already 2 workouts for Week 1 Day 1 on 2026-10-12 (the latest wo_second); this may be a duplicate",
		}},
		{"a workout on the same date for another session", otherSession, nil},
		{"a skipped session", skipped, []string{"Week 1 Day 1 is marked skipped; the workout is recorded against it all the same and the skip stays"}},
		{"a session before the resume point", beforeResume, []string{"Week 1 Day 1 is before the resume point, so it already counted as complete; this workout is a repeat"}},
		{"a swapped-in movement counting another unit", swapUnit, []string{"slot 1 Pull Up prescribes reps, but Plank counts seconds"}},
		{"the same with no sets: it is about the movement named", swapUnitNoSets, []string{"slot 1 Pull Up prescribes reps, but Plank counts seconds"}},
		{"loads in another unit than the profile's", lbLoads, []string{"Pull Up has loads in lb, but the profile's units are kg"}},
		{"a date a year ago to the day", dated("2025-10-12"), nil},
		{"a date more than a year ago", dated("2025-10-11"), []string{"the workout is dated 2025-10-11, more than a year before today (2026-10-12); the date may be a mistake"}},
		{"a load of 500 kg", loaded(500, KG), nil},
		{"a load over 500 kg", loaded(500.5, KG), []string{"Hip Adduction Machine has a load over 500 kg" + mistake}},
		{"a load of 1100 lb", loaded(1100, LB), nil},
		{"a load over 1100 lb", loaded(1101, LB), []string{"Hip Adduction Machine has a load over 1100 lb" + mistake}},
		{"a heavy load in another unit than the profile's", change(func(r *Recap) {
			r.In.Performances[3].Sets = []SetIn{{Value: 5, Load: new(float64(400))}, {Value: 5, Load: new(float64(1200)), LoadUnit: LB}, {Value: 5, Load: new(float64(600))}}
		}), []string{"Hip Adduction Machine has loads in lb, but the profile's units are kg", "Hip Adduction Machine has a load over 1100 lb" + mistake}},
		{"a bodyweight of 30 kg", weighing(30, KG), nil},
		{"a bodyweight under 30 kg", weighing(29.9, KG), []string{"bodyweight 29.9 kg is outside 30–300 kg" + mistake}},
		{"a bodyweight of 300 kg", weighing(300, KG), nil},
		{"a bodyweight over 300 kg", weighing(1000, ""), []string{"bodyweight 1000 kg is outside 30–300 kg" + mistake}},
		{"a bodyweight of 66 lb", weighing(66, LB), nil},
		{"a bodyweight under 66 lb", weighing(65, LB), []string{"bodyweight 65 lb is outside 66–660 lb" + mistake}},
		{"a bodyweight of 660 lb", weighing(660, LB), nil},
		{"a bodyweight over 660 lb", weighing(661, LB), []string{"bodyweight 661 lb is outside 66–660 lb" + mistake}},
		{"every unlikely value, in step order", change(func(r *Recap) {
			r.In.PerformedOn, r.In.Bodyweight = "1900-01-01", &BodyweightIn{Value: 1000}
			r.In.Performances[0].Sets[0].Load = new(1e300)
		}), []string{
			"the workout is dated 1900-01-01, more than a year before today (2026-10-12); the date may be a mistake",
			"Pull Up has a load over 500 kg" + mistake,
			"bodyweight 1000 kg is outside 30–300 kg" + mistake,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, planWorkout(t, tt.r).Warnings); diff != "" {
				t.Errorf("warnings (-want +got):\n%s", diff)
			}
		})
	}
}

// Design §5.5 step 9: every effect string.
func TestPlanWorkoutEffects(t *testing.T) {
	t.Parallel()
	deviations := day1()
	deviations.Bodyweight = &BodyweightIn{Value: 82}
	deviations.Performances[0] = PerformanceIn{Slot: 1, Status: Swapped, Movement: &MovementRef{Name: "Chin Up"}, Reason: EquipmentBusy, Sets: tenReps}
	deviations.Performances[3] = PerformanceIn{Slot: 4, Status: Dropped, Reason: Time}
	deviations.Performances = append(deviations.Performances,
		PerformanceIn{Status: Added, Movement: &MovementRef{Create: &MovementCreate{LibraryID: "band-assisted-dips"}}, Reason: Preference, Sets: tenReps})

	repeat := recap(day1())
	repeat.Program.Sessions[0].Workouts = 1
	repeat.Program.Workouts = []WorkoutRef{{ID: "wo_earlier", Ordinal: 1, PerformedOn: "2026-10-01"}}

	outOfOrder := recap(day1())
	outOfOrder.In.Session = &SessionRef{Ordinal: 3}
	outOfOrder.In.Performances = []PerformanceIn{{Slot: 1, Status: Done, Sets: []SetIn{{Value: 60}}}}

	last := recap(day1())
	last.Program.Sessions[1].Skipped = true
	last.Program.Sessions[2].Workouts = 1
	last.Program.Workouts = []WorkoutRef{{ID: "wo_day3", Ordinal: 3, PerformedOn: "2026-10-01"}}

	inactive := recap(day1())
	inactive.Program.Active = false

	unreasoned := plus(PerformanceIn{Status: Added, Movement: &MovementRef{Name: "Plank"}, Sets: []SetIn{{Value: 60}}})
	noReasons := day1()
	noReasons.Performances[0] = PerformanceIn{Slot: 1, Status: Swapped, Movement: &MovementRef{Name: "Chin Up"}, Sets: tenReps}
	noReasons.Performances[3] = PerformanceIn{Slot: 4, Status: Dropped}
	noSets := plus(PerformanceIn{Status: Added, Movement: &MovementRef{Name: "Plank"}, Reason: Preference, Sets: []SetIn{}})
	noSets.Performances[0] = PerformanceIn{Slot: 1, Status: Swapped, Movement: &MovementRef{Name: "Chin Up"}, Reason: EquipmentBusy}
	noSets.Performances[2] = PerformanceIn{Slot: 3, Status: Done}
	// A movement created in a library family the user trains (decision 0063): a novice's near-duplicate, said as a fact
	sibling := plus(PerformanceIn{Status: Added, Movement: &MovementRef{Name: "D Handle Pull Up"}, Sets: tenReps})
	unlinked := plus(PerformanceIn{Status: Added, Movement: &MovementRef{Create: &MovementCreate{Name: "Pull Thing", RepUnit: Reps, Laterality: Bilateral}}, Sets: tenReps})

	tests := []struct {
		name string
		r    Recap
		want []string
	}{
		{"swapped, dropped, added, created, bodyweight", recap(deviations), []string{
			"Records Week 1 Day 1 on 2026-10-12 at Home",
			"Completes Week 1 Day 1",
			"Swaps slot 1 Pull Up for Chin Up (equipment_busy)",
			"Drops slot 4 Hip Adduction Machine (time)",
			"Adds Band Assisted Dips (preference)",
			"Creates movement Band Assisted Dips (linked to library band-assisted-dips)",
			"Records bodyweight 82 kg",
			"Next session becomes Week 1 Day 2",
		}},
		{"a repeat leaves next alone", repeat, []string{"Records Week 1 Day 1 on 2026-10-12 at Home", "Repeats Week 1 Day 1"}},
		{"out of order leaves next alone", outOfOrder, []string{"Records Week 1 Day 3 on 2026-10-12 at Home", "Completes Week 1 Day 3"}},
		{"the last session completes the program", last, []string{
			"Records Week 1 Day 1 on 2026-10-12 at Home", "Completes Week 1 Day 1", "The program becomes complete",
		}},
		{"an inactive program has no next", inactive, []string{"Records Week 1 Day 1 on 2026-10-12 at Home", "Completes Week 1 Day 1"}},
		{"a created movement names the user's movements in its family", recap(sibling), []string{
			"Records Week 1 Day 1 on 2026-10-12 at Home", "Completes Week 1 Day 1", "Adds D Handle Pull Up",
			"Creates movement D Handle Pull Up (linked to library d-handle-pull-up), in the pull_up family with your Chin Up (" + chinUp.ID + ") and Pull Up (" + pullUp.ID + ")",
			"Next session becomes Week 1 Day 2",
		}},
		{"an unlinked movement has no family", recap(unlinked), []string{
			"Records Week 1 Day 1 on 2026-10-12 at Home", "Completes Week 1 Day 1", "Adds Pull Thing", "Creates movement Pull Thing (unlinked)", "Next session becomes Week 1 Day 2",
		}},
		{"a swap and a drop with no reason give none", recap(noReasons), []string{
			"Records Week 1 Day 1 on 2026-10-12 at Home", "Completes Week 1 Day 1",
			"Swaps slot 1 Pull Up for Chin Up", "Drops slot 4 Hip Adduction Machine", "Next session becomes Week 1 Day 2",
		}},
		{"work done without its sets says so", recap(noSets), []string{
			"Records Week 1 Day 1 on 2026-10-12 at Home", "Completes Week 1 Day 1",
			"Swaps slot 1 Pull Up for Chin Up (equipment_busy), sets not recorded", "Records slot 3 Side Plank as done, sets not recorded",
			"Adds Plank (preference), sets not recorded", "Next session becomes Week 1 Day 2",
		}},
		{"added work with no reason gives none", recap(unreasoned), []string{
			"Records Week 1 Day 1 on 2026-10-12 at Home", "Completes Week 1 Day 1", "Adds Plank", "Next session becomes Week 1 Day 2",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, planWorkout(t, tt.r).Effects); diff != "" {
				t.Errorf("effects (-want +got):\n%s", diff)
			}
		})
	}
}

// A dropped slot still completes the session (UX §7, partial session).
func TestPlanWorkoutDropsStillComplete(t *testing.T) {
	t.Parallel()
	in := day1()
	for i := range in.Performances {
		in.Performances[i] = PerformanceIn{Slot: i + 1, Status: Dropped, Reason: Fatigue}
	}
	p := planWorkout(t, recap(in))
	if p.Position.CompletedSessions != 1 || p.Position.Next.Ordinal != 2 {
		t.Errorf("position = %+v", p.Position)
	}
	lib, _ := LoadLibrary()
	out := p.Workout.Out(lib).Performances[0]
	if out.Movement != nil || out.Prescribed == nil || out.Prescribed.ID != pullUp.ID || out.Reason == nil || *out.Reason != Fatigue || len(out.Sets) != 0 || out.Sets == nil {
		t.Errorf("dropped performance = %+v", out)
	}
	if p.Targets[0] != (MovementTarget{New: -1}) {
		t.Errorf("dropped target = %+v", p.Targets[0])
	}
}

// stored is a recap as it would be stored by workout id on date, with
// bodyweight (nil for none): what an update replaces.
func stored(t *testing.T, id, date string, in WorkoutIn, bw *Bodyweight) StoredWorkout {
	t.Helper()
	in.PerformedOn = date
	w := planWorkout(t, recap(in)).Workout
	w.ID, w.Bodyweight = id, bw
	return w
}

// replacing is a recap of in that updates w, which completed its session.
func replacing(in WorkoutIn, w StoredWorkout) Recap {
	r := recap(in)
	r.Program.Sessions[w.Session.Ordinal-1].Workouts = 1
	r.Program.Workouts = []WorkoutRef{{ID: w.ID, Ordinal: w.Session.Ordinal, PerformedOn: w.PerformedOn}}
	r.Replacing = &w
	return r
}

// update_workout replaces a stored workout: the effects say so, the
// workout's own record is not a repeat of itself, and moving it to another
// session can leave the old one incomplete.
func TestPlanWorkoutReplacing(t *testing.T) {
	t.Parallel()
	today := stored(t, "wo_stored", recapToday, day1(), nil)
	same := replacing(day1(), today)
	moved := replacing(WorkoutIn{Session: &SessionRef{Ordinal: 2}, Gym: "Home", Performances: []PerformanceIn{{Slot: 1, Status: Done, Sets: tenReps}}}, today)

	// A correction the day after, with no date, keeps the stored date; one
	// with a date says it changes it; one without the bodyweight says it goes.
	yesterday := stored(t, "wo_stored", "2026-10-11", day1(), &Bodyweight{Value: 82.5, Unit: KG})
	nextDay := replacing(day1(), yesterday)
	redatedIn := day1()
	redatedIn.PerformedOn = "2026-10-09"
	redatedIn.Bodyweight = &BodyweightIn{Value: 82}
	redated := replacing(redatedIn, yesterday)

	// A workout dated the 13th in Auckland, corrected once the profile is back
	// in UTC, where it is still the 12th: the date it keeps is not the future.
	auckland := stored(t, "wo_stored", recapToday, day1(), nil)
	auckland.PerformedOn = "2026-10-13" // as recorded in Auckland, where 23:30 UTC is the 13th
	keptIn := day1()
	keptIn.PerformedOn = "2026-10-13"
	kept, given := replacing(day1(), auckland), replacing(keptIn, auckland)
	laterIn := day1()
	laterIn.PerformedOn = "2026-10-14"
	later := replacing(laterIn, auckland)

	// A workout from over a year ago, corrected: the date it keeps is no
	// mistake, but a new date over a year back still warns.
	old := stored(t, "wo_stored", "2025-09-01", day1(), nil)
	keptOld := replacing(day1(), old)
	movedOldIn := day1()
	movedOldIn.PerformedOn = "2025-09-02"
	movedOld := replacing(movedOldIn, old)

	tests := []struct {
		name         string
		r            Recap
		wantEffects  []string
		wantWarnings []string
		wantNext     int
	}{
		{"the same session, unchanged", same, []string{
			"Updates workout wo_stored: Week 1 Day 1 on 2026-10-12 at Home",
			"Changes nothing: the recap matches the stored workout",
		}, nil, 2},
		{"the next day, without a date or the bodyweight", nextDay, []string{
			"Updates workout wo_stored: Week 1 Day 1 on 2026-10-11 at Home",
			"Removes the bodyweight recorded with it (82.5 kg)",
		}, nil, 2},
		{"to another date, with a new bodyweight", redated, []string{
			"Updates workout wo_stored: Week 1 Day 1 on 2026-10-09 at Home",
			"Changes the date from 2026-10-11 to 2026-10-09",
			"Changes bodyweight from 82.5 kg to 82 kg",
		}, nil, 2},
		{"dated after today in the profile's timezone, keeping its date", kept, []string{
			"Updates workout wo_stored: Week 1 Day 1 on 2026-10-13 at Home",
			"Changes nothing: the recap matches the stored workout",
		}, nil, 2},
		{"dated after today in the profile's timezone, giving its date", given, []string{
			"Updates workout wo_stored: Week 1 Day 1 on 2026-10-13 at Home",
			"Changes nothing: the recap matches the stored workout",
		}, nil, 2},
		{"over a year ago, keeping its date", keptOld, []string{
			"Updates workout wo_stored: Week 1 Day 1 on 2025-09-01 at Home",
			"Changes nothing: the recap matches the stored workout",
		}, nil, 2},
		{"over a year ago, moved to another date over a year ago", movedOld, []string{
			"Updates workout wo_stored: Week 1 Day 1 on 2025-09-02 at Home",
			"Changes the date from 2025-09-01 to 2025-09-02",
		}, []string{"the workout is dated 2025-09-02, more than a year before today (2026-10-12); the date may be a mistake"}, 2},
		{"moved to another session", moved, []string{
			"Updates workout wo_stored: Week 1 Day 2 on 2026-10-12 at Home",
			"Moves it from Week 1 Day 1 to Week 1 Day 2",
			"Week 1 Day 1 becomes incomplete again",
			"Completes Week 1 Day 2",
			"Next session becomes Week 1 Day 1",
		}, nil, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := planWorkout(t, tt.r)
			if diff := cmp.Diff(tt.wantEffects, p.Effects); diff != "" {
				t.Errorf("effects (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tt.wantWarnings, p.Warnings); diff != "" {
				t.Errorf("warnings (-want +got):\n%s", diff)
			}
			if p.Position.Next == nil || p.Position.Next.Ordinal != tt.wantNext {
				t.Errorf("position = %+v", p.Position)
			}
		})
	}
	// Moving it to another date after today is still the future.
	if got := planWorkoutErr(t, later); !strings.Contains(got, "performed_on: 2026-10-14 is in the future: today is 2026-10-12 in UTC") {
		t.Errorf("moved to the 14th: %s", got)
	}
}

// An update in the same session says what changed and nothing else
// (decision 0032): per slot, per set, per added performance, then the
// workout's gym, note and bodyweight.
func TestPlanWorkoutUpdateEffects(t *testing.T) {
	t.Parallel()
	const header = "Updates workout wo_stored: Week 1 Day 1 on 2026-10-12 at "
	set := func(side Side, value float64, load *float64) SetIn {
		return SetIn{Side: side, Value: value, Load: load}
	}
	// day1 stored with a dropped slot 4 is the "before" of the drop rows.
	dropped := func() WorkoutIn { return with(3, PerformanceIn{Slot: 4, Status: Dropped, Reason: Time}) }
	withPlank := func() WorkoutIn {
		return plus(PerformanceIn{Status: Added, Movement: &MovementRef{Name: "Plank"}, Reason: Preference, Sets: []SetIn{{Value: 60}}})
	}
	withDistance := func(distance float64, unit DistanceUnit) WorkoutIn {
		in := day1()
		in.Performances[2].Sets[0].Distance, in.Performances[2].Sets[0].DistanceUnit = &distance, unit
		return in
	}
	swapped := func() WorkoutIn {
		return with(0, PerformanceIn{Slot: 1, Status: Swapped, Movement: &MovementRef{Name: "Chin Up"}, Reason: EquipmentBusy, Sets: tenReps})
	}
	tests := []struct {
		name   string
		before WorkoutIn
		bw     *Bodyweight
		after  func(in *WorkoutIn)
		want   []string // after the header
	}{
		{"nothing", day1(), nil, func(*WorkoutIn) {}, []string{"Changes nothing: the recap matches the stored workout"}},
		{"nothing, with the bodyweight kept", day1(), &Bodyweight{Value: 82.5, Unit: KG}, func(in *WorkoutIn) {
			in.Bodyweight = &BodyweightIn{Value: 82.5}
		}, []string{"Changes nothing: the recap matches the stored workout", "Keeps bodyweight 82.5 kg"}},
		{"a bodyweight where there was none", day1(), nil, func(in *WorkoutIn) { in.Bodyweight = &BodyweightIn{Value: 82} },
			[]string{"Records bodyweight 82 kg"}},
		{"the bodyweight's unit", day1(), &Bodyweight{Value: 82, Unit: KG}, func(in *WorkoutIn) { in.Bodyweight = &BodyweightIn{Value: 181, Unit: LB} },
			[]string{"Changes bodyweight from 82 kg to 181 lb"}},
		{"a set's reps", day1(), nil, func(in *WorkoutIn) { in.Performances[0].Sets[2].Value = 6 },
			[]string{"Changes slot 1 Pull Up: set 3 7 → 6"}},
		{"a set's load", day1(), nil, func(in *WorkoutIn) { in.Performances[3].Sets[0].Load = new(float64(55)) },
			[]string{"Changes slot 4 Hip Adduction Machine: set 1 50 kg → 55 kg"}},
		{"a set's reps and load", day1(), nil, func(in *WorkoutIn) { in.Performances[3].Sets[0] = set("", 12, new(float64(55))) },
			[]string{"Changes slot 4 Hip Adduction Machine: set 1 15 at 50 kg → 12 at 55 kg"}},
		{"a load where there was none", day1(), nil, func(in *WorkoutIn) { in.Performances[2].Sets[1].Load = new(float64(5)) },
			[]string{"Changes slot 3 Side Plank: set 2 no load → 5 kg"}},
		{"a load in another unit", day1(), nil, func(in *WorkoutIn) { in.Performances[3].Sets[0].LoadUnit = LB },
			[]string{"Changes slot 4 Hip Adduction Machine: set 1 50 kg → 50 lb"}},
		{"a distance where there was none", day1(), nil, func(in *WorkoutIn) {
			in.Performances[2].Sets[1].Distance, in.Performances[2].Sets[1].DistanceUnit = new(18.4), Kilometres
		}, []string{"Changes slot 3 Side Plank: set 2 no distance → 18.4 km"}},
		{"a distance changed", withDistance(18.4, Kilometres), nil, func(in *WorkoutIn) { *in = withDistance(19, Kilometres) },
			[]string{"Changes slot 3 Side Plank: set 1 18.4 km → 19 km"}},
		{"a distance in another unit", withDistance(18.4, Kilometres), nil, func(in *WorkoutIn) { *in = withDistance(18.4, Miles) },
			[]string{"Changes slot 3 Side Plank: set 1 18.4 km → 18.4 mi"}},
		{"a distance removed", withDistance(18.4, Kilometres), nil, func(*WorkoutIn) {},
			[]string{"Changes slot 3 Side Plank: set 1 18.4 km → no distance"}},
		{"a distance and the time", withDistance(18.4, Kilometres), nil, func(in *WorkoutIn) {
			*in = withDistance(19, Kilometres)
			in.Performances[2].Sets[0].Value = 45
		}, []string{"Changes slot 3 Side Plank: set 1 left 40 s over 18.4 km → left 45 s over 19 km"}},
		{"the same distance", withDistance(18.4, Kilometres), nil, func(in *WorkoutIn) { *in = withDistance(18.4, Kilometres) },
			[]string{"Changes nothing: the recap matches the stored workout"}},
		{"held for longer", day1(), nil, func(in *WorkoutIn) { in.Performances[2].Sets[0].Value = 45 },
			[]string{"Changes slot 3 Side Plank: set 1 40 s → 45 s"}},
		{"sides the other way round", day1(), nil, func(in *WorkoutIn) {
			in.Performances[1].Sets = []SetIn{set(Right, 10, new(float64(20))), set(Left, 10, new(float64(20)))}
		}, []string{"Changes slot 2 RFE DB Split Squat: set 1 left 10 at 20 kg → right 10 at 20 kg, set 2 right 10 at 20 kg → left 10 at 20 kg"}},
		{"a set more and a set less", day1(), nil, func(in *WorkoutIn) {
			in.Performances[0].Sets = in.Performances[0].Sets[:2]
			in.Performances[3].Sets = append(in.Performances[3].Sets, set("", 12, nil))
		}, []string{"Changes slot 1 Pull Up: removes set 3 (7 at 10 kg)", "Changes slot 4 Hip Adduction Machine: adds set 2 12"}},
		{"notes on a set and a performance", day1(), nil, func(in *WorkoutIn) {
			in.Performances[0].Sets[2].Notes = "grip went"
			in.Performances[3].Notes = "seat 4"
		}, []string{"Changes slot 1 Pull Up: set 3 note added", "Changes slot 4 Hip Adduction Machine: note added"}},
		{"a swap", day1(), nil, func(in *WorkoutIn) { *in = swapped() },
			[]string{"Changes slot 1 Pull Up: done → swapped for Chin Up (equipment_busy)"}},
		{"a swap undone", swapped(), nil, func(in *WorkoutIn) {}, []string{"Changes slot 1 Pull Up: swapped for Chin Up (equipment_busy) → done"}},
		{"a swap's reason", swapped(), nil, func(in *WorkoutIn) { *in = swapped(); in.Performances[0].Reason = EquipmentUnavailable },
			[]string{"Changes slot 1 Pull Up: swapped for Chin Up (equipment_busy) → swapped for Chin Up (equipment_unavailable)"}},
		{"a swap for a new movement", day1(), nil, func(in *WorkoutIn) {
			*in = with(0, PerformanceIn{Slot: 1, Status: Swapped, Movement: &MovementRef{Name: "Lat Pulldown"}, Reason: EquipmentBusy, Sets: tenReps})
		}, []string{"Changes slot 1 Pull Up: done → swapped for Lat Pulldown (equipment_busy)", "Creates movement Lat Pulldown (linked to library lat-pulldown)"}},
		{"a drop", day1(), nil, func(in *WorkoutIn) { *in = dropped() },
			[]string{"Changes slot 4 Hip Adduction Machine: done → dropped (time)"}},
		{"a drop's reason", dropped(), nil, func(in *WorkoutIn) { *in = dropped(); in.Performances[3].Reason = Preference },
			[]string{"Changes slot 4 Hip Adduction Machine: dropped (time) → dropped (preference)"}},
		{"an added performance", day1(), nil, func(in *WorkoutIn) { *in = withPlank() }, []string{"Adds Plank (preference)"}},
		{"an added performance changed", withPlank(), nil, func(in *WorkoutIn) {
			*in = withPlank()
			in.Performances[4].Reason = Other
			in.Performances[4].Sets[0].Value = 45
		}, []string{"Changes added Plank: added (preference) → added (other), set 1 60 s → 45 s"}},
		{"a swap's reason removed, and its sets", swapped(), nil, func(in *WorkoutIn) {
			*in = swapped()
			in.Performances[0].Reason, in.Performances[0].Sets = "", []SetIn{}
		}, []string{"Changes slot 1 Pull Up: swapped for Chin Up (equipment_busy) → swapped for Chin Up, removes set 1 (10 at 30 kg)"}},
		{"a drop's reason removed", dropped(), nil, func(in *WorkoutIn) { *in = dropped(); in.Performances[3].Reason = "" },
			[]string{"Changes slot 4 Hip Adduction Machine: dropped (time) → dropped"}},
		{"a drop that was done, sets not recorded", dropped(), nil, func(in *WorkoutIn) { in.Performances[3].Sets = nil },
			[]string{"Changes slot 4 Hip Adduction Machine: dropped (time) → done, sets not recorded"}},
		{"a swap, sets not recorded", day1(), nil, func(in *WorkoutIn) { *in = swapped(); in.Performances[0].Sets = nil },
			[]string{"Changes slot 1 Pull Up: done → swapped for Chin Up (equipment_busy), sets not recorded"}},
		{"sets where there were none", with(3, PerformanceIn{Slot: 4, Status: Done}), nil, func(*WorkoutIn) {},
			[]string{"Changes slot 4 Hip Adduction Machine: adds set 1 15 at 50 kg"}},
		{"an added performance, sets not recorded", day1(), nil, func(in *WorkoutIn) { *in = withPlank(); in.Performances[4].Sets = nil },
			[]string{"Adds Plank (preference), sets not recorded"}},
		{"an added performance removed", withPlank(), nil, func(*WorkoutIn) {}, []string{"Removes added Plank (preference)"}},
		{"the gym and the workout's note", day1(), nil, func(in *WorkoutIn) { in.Gym, in.Notes = "City Gym", "felt strong" },
			[]string{"Changes the gym from Home to City Gym", "Adds a note to the workout"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := stored(t, "wo_stored", recapToday, tt.before, tt.bw)
			in := day1()
			tt.after(&in)
			p := planWorkout(t, replacing(in, w))
			want := append([]string{header + p.Workout.Gym}, tt.want...)
			if diff := cmp.Diff(want, p.Effects); diff != "" {
				t.Errorf("effects (-want +got):\n%s", diff)
			}
		})
	}
}

// A workout's own note, added, changed or removed.
func TestPlanWorkoutUpdateNoteEffects(t *testing.T) {
	t.Parallel()
	tests := []struct{ before, after, want string }{
		{"", "felt strong", "Adds a note to the workout"},
		{"felt strong", "felt weak", "Changes the workout's note"},
		{"felt strong", "", "Removes the workout's note"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()
			before, after := day1(), day1()
			before.Notes, after.Notes = tt.before, tt.after
			p := planWorkout(t, replacing(after, stored(t, "wo_stored", recapToday, before, nil)))
			if len(p.Effects) != 2 || p.Effects[1] != tt.want {
				t.Errorf("effects = %q, want %s", p.Effects, tt.want)
			}
		})
	}
}

// FuzzNormaliseSet: any set either normalises within the bounds or is an
// invalid_input about one of its own fields, and never panics.
func FuzzNormaliseSet(f *testing.F) {
	f.Add(8.0, "", "", true, 80.0, "", 0, false, 0.0, "")
	f.Add(7.5, "reps", "left", false, 0.0, "kg", 1, true, 18.4, "km")
	f.Add(45.0, "seconds", "right", true, -20.0, "lb", 2, true, 620.5, "mi")
	f.Add(-1.0, "metres", "both", false, 0.0, "stone", 3, false, 0.0, "m")
	f.Add(math.MaxFloat64, "", "none", true, math.Inf(1), "", 2, true, -1.0, "yd")
	movements := []Movement{pullUp, splitSquat, sidePlank, curlAlt}
	f.Fuzz(func(t *testing.T, value float64, unit, side string, hasLoad bool, l float64, loadUnit string, mi int, hasDistance bool, d float64, distanceUnit string) {
		m := movements[(mi%len(movements)+len(movements))%len(movements)]
		in := SetIn{Value: value, Unit: MeasureUnit(unit), Side: Side(side), LoadUnit: LoadUnit(loadUnit), DistanceUnit: DistanceUnit(distanceUnit)}
		if hasLoad {
			in.Load = &l
		}
		if hasDistance {
			in.Distance = &d
		}
		out, err := normaliseSet(in, m, KG)
		if err != nil {
			if err.Code != CodeInvalidInput || !strings.Contains("unit value side load_unit distance distance_unit notes", err.Field) || err.Field == "" {
				t.Fatalf("error %v has an unexpected code or field", err)
			}
			return
		}
		if out.Unit != m.RepUnit || out.Value < 0 || (out.Unit == Reps && (out.Value > MaxReps || out.Value != math.Trunc(out.Value))) ||
			(out.Unit == Seconds && out.Value > MaxSeconds) {
			t.Fatalf("accepted %+v for %s", out, m.Name)
		}
		if (m.Laterality == Unilateral) != (out.Side == Left || out.Side == Right) || (out.Side != Left && out.Side != Right && out.Side != None) {
			t.Fatalf("side %q for %s", out.Side, m.Laterality)
		}
		if (out.Load == nil) != (out.LoadUnit == nil) || (out.LoadUnit != nil && *out.LoadUnit != KG && *out.LoadUnit != LB) {
			t.Fatalf("load %v with unit %v", out.Load, out.LoadUnit)
		}
		if (out.Distance == nil) != (out.DistanceUnit == nil) ||
			(out.Distance != nil && (*out.Distance != d || d < 0 || !slices.Contains(DistanceUnits, *out.DistanceUnit) || d > maxDistance[*out.DistanceUnit])) {
			t.Fatalf("distance %v with unit %v", out.Distance, out.DistanceUnit)
		}
	})
}

// Design §5.5, delete_workout: the effects say what goes and whether the
// session becomes incomplete again.
func TestPlanDelete(t *testing.T) {
	t.Parallel()
	stored := func(ordinal int, bw *Bodyweight) StoredWorkout {
		return StoredWorkout{ID: "wo_x", ProgramID: "prg_test", Session: new(Labelled(ordinal, 1, ordinal, "")), PerformedOn: "2026-10-10", Gym: "Home", Bodyweight: bw}
	}
	only := recapProgram()
	only.Sessions[0].Workouts = 1
	only.Workouts = []WorkoutRef{{ID: "wo_x", Ordinal: 1, PerformedOn: "2026-10-10"}}

	twice := recapProgram()
	twice.Sessions[0].Workouts = 2
	twice.Workouts = []WorkoutRef{{ID: "wo_first", Ordinal: 1, PerformedOn: "2026-10-09"}, {ID: "wo_x", Ordinal: 1, PerformedOn: "2026-10-10"}}

	resumed := recapProgram()
	resumed.ResumeOrdinal = 2
	resumed.Sessions[0].Workouts = 1

	outOfOrder := recapProgram()
	outOfOrder.Sessions[2].Workouts = 1

	inactive := recapProgram()
	inactive.Active = false
	inactive.Sessions[0].Workouts = 1

	tests := []struct {
		name     string
		w        StoredWorkout
		program  *ProgramSnapshot
		want     []string
		wantNext int // 0: complete or no program
	}{
		{"the session's only workout", stored(1, nil), only, []string{
			"Deletes workout wo_x: Week 1 Day 1 on 2026-10-10 at Home", "Week 1 Day 1 becomes incomplete again", "Next session becomes Week 1 Day 1",
		}, 1},
		{"a duplicate", stored(1, nil), twice, []string{"Deletes workout wo_x: Week 1 Day 1 on 2026-10-10 at Home"}, 2},
		{"a repeat before the resume point", stored(1, nil), resumed, []string{"Deletes workout wo_x: Week 1 Day 1 on 2026-10-10 at Home"}, 2},
		{"a later session done out of order", stored(3, nil), outOfOrder, []string{
			"Deletes workout wo_x: Week 1 Day 3 on 2026-10-10 at Home", "Week 1 Day 3 becomes incomplete again",
		}, 1},
		{"with a bodyweight", stored(1, &Bodyweight{Value: 82.4, Unit: KG}), twice, []string{
			"Deletes workout wo_x: Week 1 Day 1 on 2026-10-10 at Home", "Deletes the bodyweight recorded with it (82.4 kg)",
		}, 2},
		{"in an inactive program", stored(1, nil), inactive, []string{
			"Deletes workout wo_x: Week 1 Day 1 on 2026-10-10 at Home", "Week 1 Day 1 becomes incomplete again",
		}, 1},
		{"without a program", StoredWorkout{ID: "wo_x", PerformedOn: "2026-10-10", Gym: "Park"}, nil, []string{
			"Deletes workout wo_x on 2026-10-10 at Park",
		}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := PlanDelete(tt.w, tt.program)
			if diff := cmp.Diff(tt.want, p.Effects); diff != "" {
				t.Errorf("effects (-want +got):\n%s", diff)
			}
			if got := p.Position.Next; (got == nil) != (tt.wantNext == 0) || got != nil && got.Ordinal != tt.wantNext {
				t.Errorf("next = %+v, want %d", got, tt.wantNext)
			}
		})
	}
}

// A one-off answers no session (design §5.5 step 1): every performance is
// added, a reason is optional, and the position doesn't move. A correction
// keeps the workout's kind.
func TestPlanWorkoutOneOff(t *testing.T) {
	t.Parallel()
	press := func(reason Reason) PerformanceIn {
		return PerformanceIn{Status: Added, Movement: &MovementRef{Name: "Paused Bench"}, Reason: reason, Sets: tenReps}
	}
	oneOff := func(perfs ...PerformanceIn) WorkoutIn { return WorkoutIn{Gym: "Home", Performances: perfs} }
	noProgram := func(in WorkoutIn) Recap {
		r := recap(in)
		r.Program = nil
		return r
	}
	storedOneOff := stored(t, "wo_oneoff", recapToday, oneOff(press("")), nil)
	if storedOneOff.Session != nil || storedOneOff.ProgramID != "" {
		t.Fatalf("stored one-off = %+v", storedOneOff)
	}
	secondThatDay := noProgram(oneOff(press("")))
	secondThatDay.OneOffs = []WorkoutRef{{ID: "wo_earlier", PerformedOn: recapToday, MovementIDs: []string{pressA.ID}},
		{ID: "wo_older", PerformedOn: "2026-10-01", MovementIDs: []string{pressA.ID}}}
	otherLiftThatDay := noProgram(oneOff(press("")))
	otherLiftThatDay.OneOffs = []WorkoutRef{{ID: "wo_pullups", PerformedOn: recapToday, MovementIDs: []string{pullUp.ID}}}
	manyThatDay := noProgram(oneOff(press("")))
	for i := range 40 {
		manyThatDay.OneOffs = append(manyThatDay.OneOffs, WorkoutRef{ID: fmt.Sprintf("wo_%02d", i), PerformedOn: recapToday, MovementIDs: []string{pressA.ID}})
	}
	corrected := noProgram(oneOff(press(""), PerformanceIn{Status: Added, Movement: &MovementRef{Name: "Plank"}, Sets: []SetIn{{Value: 60}}}))
	corrected.Replacing = &storedOneOff
	corrected.OneOffs = []WorkoutRef{{ID: "wo_oneoff", PerformedOn: recapToday}}

	t.Run("valid", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name         string
			r            Recap
			wantEffects  []string
			wantWarnings []string
			wantNext     int // 0: no program, so no next session
		}{
			{"no program, and no reason", noProgram(oneOff(press(""))),
				[]string{"Records a one-off workout on 2026-10-12 at Home", "Adds Paused Bench"}, nil, 0},
			{"no status is added", noProgram(oneOff(PerformanceIn{Movement: &MovementRef{Name: "Paused Bench"}, Sets: tenReps})),
				[]string{"Records a one-off workout on 2026-10-12 at Home", "Adds Paused Bench"}, nil, 0},
			{"no status is added with a program too, and a reason is kept", recap(oneOff(PerformanceIn{Movement: &MovementRef{Name: "Plank"}, Reason: Preference, Sets: []SetIn{{Value: 60}}})),
				[]string{"Records a one-off workout on 2026-10-12 at Home", "Adds Plank (preference)"}, nil, 1},
			{"a program, which stays where it was; a reason is kept", recap(oneOff(press(Preference))),
				[]string{"Records a one-off workout on 2026-10-12 at Home", "Adds Paused Bench (preference)"}, nil, 1},
			{"a second one-off that day", secondThatDay,
				[]string{"Records a one-off workout on 2026-10-12 at Home", "Adds Paused Bench"},
				[]string{"there is already a one-off workout on 2026-10-12 (wo_earlier); this may be a duplicate"}, 0},
			{"a one-off of another movement that day is no duplicate", otherLiftThatDay,
				[]string{"Records a one-off workout on 2026-10-12 at Home", "Adds Paused Bench"}, nil, 0},
			{"many one-offs that day warn once", manyThatDay,
				[]string{"Records a one-off workout on 2026-10-12 at Home", "Adds Paused Bench"},
				[]string{"there are already 40 one-off workouts on 2026-10-12 (the latest wo_39); this may be a duplicate"}, 0},
			{"a correction says what it changes, and is no duplicate of itself", corrected,
				[]string{"Updates workout wo_oneoff: a one-off workout on 2026-10-12 at Home", "Adds Plank"}, nil, 0},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				p := planWorkout(t, tt.r)
				if p.Workout.Session != nil || p.Workout.ProgramID != "" {
					t.Errorf("workout session %+v, program %q", p.Workout.Session, p.Workout.ProgramID)
				}
				for i, perf := range p.Workout.Performances {
					if perf.Status != Added || perf.Slot != 0 || perf.Prescribed != nil {
						t.Errorf("performance %d = %+v", i, perf)
					}
				}
				if diff := cmp.Diff(tt.wantEffects, p.Effects); diff != "" {
					t.Errorf("effects (-want +got):\n%s", diff)
				}
				if diff := cmp.Diff(tt.wantWarnings, p.Warnings); diff != "" {
					t.Errorf("warnings (-want +got):\n%s", diff)
				}
				switch next := p.Position.Next; {
				case tt.wantNext == 0 && (next != nil || p.Position.TotalSessions != 0):
					t.Errorf("position = %+v, want none", p.Position)
				case tt.wantNext != 0 && (next == nil || next.Ordinal != tt.wantNext || p.Position.CompletedSessions != 0):
					t.Errorf("position = %+v, want next %d with nothing completed", p.Position, tt.wantNext)
				}
			})
		}
	})

	t.Run("invalid", func(t *testing.T) {
		t.Parallel()
		const noSlots = "a one-off workout has no slots, so every performance is added Next: give a session to record against its slots, or record the work as added"
		today := stored(t, "wo_stored", recapToday, day1(), nil)
		movedIn := recap(day1())
		movedIn.Replacing = &storedOneOff
		tests := []struct {
			name    string
			r       Recap
			wantErr string
		}{
			{"done in a one-off", noProgram(oneOff(press(""), PerformanceIn{Slot: 1, Status: Done, Sets: tenReps})),
				"invalid_input: performances[1].status: " + noSlots},
			{"dropped in a one-off", recap(oneOff(PerformanceIn{Slot: 1, Status: Dropped, Reason: Time})),
				"invalid_input: performances[0].status: " + noSlots},
			{"an unknown reason", noProgram(oneOff(press("tired"))),
				`invalid_input: performances[0].reason: "tired" is not a reason: use ` + reasonList() + " Next: use other, with the details in notes"},
			{"a one-off corrected into a session", movedIn,
				"invalid_input: session: workout wo_oneoff is a one-off, so it can't answer a session Next: correct it as a one-off (no session), or record a new workout against the session"},
			{"a session's workout corrected with no session", replacing(oneOff(press("")), today),
				"invalid_input: session: workout wo_stored answers Week 1 Day 1: give its session Next: get_workout shows the workout with its session"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				if got := planWorkoutErr(t, tt.r); got != tt.wantErr {
					t.Errorf("error\n got %s\nwant %s", got, tt.wantErr)
				}
			})
		}
	})
}

// In a rotation (design §5.4) a recap's repeat warning, effects and
// position are for the current pass, and a workout that finishes a pass
// starts the next; a delete can return to an earlier pass.
func TestPlanWorkoutRotation(t *testing.T) {
	t.Parallel()
	rotation := func(events ...RotationEvent) *ProgramSnapshot {
		slot := func(m Movement) Slot {
			return Slot{Position: 1, DocumentName: m.Name, Movement: m, Prescription: Prescription{Sets: 3, Min: 5, Max: 8, Unit: Reps}}
		}
		p := &ProgramSnapshot{ID: "prg_rot", Title: "Freestyle", ResumeOrdinal: 1, Repeats: true, Events: events,
			Sessions: []SessionState{{SessionOut: Unlabelled(1, "Push")}, {SessionOut: Unlabelled(2, "Pull")}},
			Active:   true, Slots: map[int][]Slot{1: {slot(pullUp)}, 2: {slot(chinUp)}}}
		for _, e := range events {
			p.Sessions[e.Ordinal-1].Workouts++
			p.Workouts = append(p.Workouts, WorkoutRef{ID: e.ID, Ordinal: e.Ordinal, PerformedOn: e.Date})
		}
		return p
	}
	push := RotationEvent{Ordinal: 1, Date: recapToday, CreatedAt: "2026-10-12T10:00:00Z", ID: "wo_1"}
	pull := RotationEvent{Ordinal: 2, Date: recapToday, CreatedAt: "2026-10-12T11:00:00Z", ID: "wo_2"}
	backdated := func(r Recap, date string) Recap {
		r.In.PerformedOn = date
		return r
	}
	session := func(ordinal int, p *ProgramSnapshot) Recap {
		r := recap(WorkoutIn{Session: &SessionRef{Ordinal: ordinal}, Gym: "Home", Performances: []PerformanceIn{{Slot: 1, Status: Done, Sets: tenReps}}})
		r.Program = p
		return r
	}

	tests := []struct {
		name         string
		r            Recap
		wantEffects  []string
		wantWarnings []string
		wantNext     int
		wantPass     int
	}{
		{"Pull after Push finishes pass 1", session(2, rotation(push)), []string{
			"Records Session 2 on 2026-10-12 at Home", "Completes Session 2", "Starts pass 2: next session becomes Session 1",
		}, nil, 1, 2},
		{"Push again is a repeat in this pass", session(1, rotation(push)), []string{
			"Records Session 1 on 2026-10-12 at Home", "Repeats Session 1",
		}, []string{
			"Session 1 is already done in pass 1, so this one is a repeat",
			"there is already a workout for Session 1 on 2026-10-12 (wo_1); this may be a duplicate",
		}, 2, 1},
		{"Push in pass 2 is not a repeat", session(1, rotation(push, pull)), []string{
			"Records Session 1 on 2026-10-12 at Home", "Completes Session 1", "Next session becomes Session 2",
		}, []string{"there is already a workout for Session 1 on 2026-10-12 (wo_1); this may be a duplicate"}, 2, 2},
		{"a forgotten Push dated before both lands in pass 1, and says so", backdated(session(1, rotation(push, pull)), "2026-10-09"), []string{
			"Records Session 1 on 2026-10-09 at Home", "Completes Session 1 in pass 1",
		}, nil, 1, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := planWorkout(t, tt.r)
			if diff := cmp.Diff(tt.wantEffects, p.Effects); diff != "" {
				t.Errorf("effects (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tt.wantWarnings, p.Warnings); diff != "" {
				t.Errorf("warnings (-want +got):\n%s", diff)
			}
			if p.Position.Next == nil || p.Position.Next.Ordinal != tt.wantNext || p.Position.Pass == nil || *p.Position.Pass != tt.wantPass || p.Position.ProgramComplete {
				t.Errorf("position = %+v, want next %d in pass %d", p.Position, tt.wantNext, tt.wantPass)
			}
		})
	}

	t.Run("a correction that finishes the pass leaves nothing incomplete", func(t *testing.T) {
		t.Parallel()
		// Push, Pull, then a Push that was really Legs: moving it to Legs finishes pass 1.
		p := rotation(push, pull, RotationEvent{Ordinal: 1, Date: recapToday, CreatedAt: "2026-10-12T12:00:00Z", ID: "wo_3"})
		p.Sessions = append(p.Sessions, SessionState{SessionOut: Unlabelled(3, "Legs")})
		p.Slots[3] = []Slot{{Position: 1, DocumentName: plank.Name, Movement: plank, Prescription: Prescription{Sets: 2, Min: 30, Max: 60, Unit: Seconds}}}
		w := StoredWorkout{ID: "wo_3", ProgramID: "prg_rot", Session: new(Unlabelled(1, "Push")), PerformedOn: recapToday, Gym: "Home", CreatedAt: "2026-10-12T12:00:00Z"}
		r := recap(WorkoutIn{Session: &SessionRef{Ordinal: 3}, Gym: "Home", Performances: []PerformanceIn{{Slot: 1, Status: Done, Sets: []SetIn{{Value: 45}}}}})
		r.Program, r.Replacing = p, &w
		want := []string{
			"Updates workout wo_3: Session 3 on 2026-10-12 at Home",
			"Moves it from Session 1 to Session 3",
			"Completes Session 3",
			"Starts pass 2: next session becomes Session 1",
		}
		if diff := cmp.Diff(want, planWorkout(t, r).Effects); diff != "" {
			t.Errorf("effects (-want +got):\n%s", diff)
		}
	})

	t.Run("deleting pass 1's Pull returns to pass 1", func(t *testing.T) {
		t.Parallel()
		w := StoredWorkout{ID: "wo_2", ProgramID: "prg_rot", Session: new(Unlabelled(2, "Pull")), PerformedOn: recapToday, Gym: "Home", CreatedAt: pull.CreatedAt}
		got := PlanDelete(w, rotation(push, pull))
		want := []string{"Deletes workout wo_2: Session 2 on 2026-10-12 at Home", "Returns to pass 1: next session becomes Session 2"}
		if diff := cmp.Diff(want, got.Effects); diff != "" {
			t.Errorf("effects (-want +got):\n%s", diff)
		}
		if got.Position.Pass == nil || *got.Position.Pass != 1 || got.Position.Next.Ordinal != 2 {
			t.Errorf("position = %+v", got.Position)
		}
	})

}

// A recap's program_id binds it to the program it was previewed against
// (decision 0047): a new workout's must be the active program, a
// correction's its workout's own, and a one-off has none.
func TestPlanWorkoutProgramID(t *testing.T) {
	t.Parallel()
	active, other := NewID(KindProgram), NewID(KindProgram)
	naming := func(id string, r Recap) Recap {
		r.Program.ID, r.In.ProgramID = active, id
		return r
	}
	oneOff := WorkoutIn{Gym: "Home", Performances: []PerformanceIn{{Status: Added, Movement: &MovementRef{Name: "Plank"}, Sets: []SetIn{{Value: 60}}}}}
	storedOneOff := stored(t, "wo_oneoff", recapToday, oneOff, nil)
	ownProgram := func(id string) Recap {
		w := stored(t, "wo_stored", recapToday, day1(), nil)
		w.ProgramID = active
		r := naming(id, replacing(day1(), w))
		r.Program.Active = false // a correction stays in its own program, active or not (decision 0023)
		return r
	}
	correctedOneOff := naming(active, recap(oneOff))
	correctedOneOff.Replacing = &storedOneOff

	t.Run("valid", func(t *testing.T) {
		t.Parallel()
		for name, r := range map[string]Recap{
			"the active program":                   naming(active, recap(day1())),
			"a correction's own, no longer active": ownProgram(active),
		} {
			if got := planWorkout(t, r).Workout.ProgramID; got != active {
				t.Errorf("%s: program = %s, want %s", name, got, active)
			}
		}
	})
	tests := []struct {
		name    string
		r       Recap
		wantErr string
	}{
		{"another program than the active one", naming(other, recap(day1())),
			`conflict: program_id: the active program is now "Test" (` + active + `), not ` + other + ` Next: preview again`},
		{"another program, by a session the active one lacks", naming(other, recap(WorkoutIn{Session: &SessionRef{Ordinal: 9}, Gym: "Home"})),
			`conflict: program_id: the active program is now "Test" (` + active + `), not ` + other + ` Next: preview again`},
		{"another kind of id", naming("wo_stored", recap(day1())),
			`invalid_input: program_id: expected a program id (prg_…), got wo_… Next: pass the preview's record.program_id, or omit program_id`},
		{"a one-off", naming(active, recap(oneOff)),
			"invalid_input: program_id: a one-off workout answers no session, so it has no program Next: omit program_id, or give the session it answers"},
		{"a one-off's correction", correctedOneOff,
			"invalid_input: program_id: a one-off workout answers no session, so it has no program Next: omit program_id, or give the session it answers"},
		{"a correction naming another program", ownProgram(other),
			`invalid_input: program_id: workout wo_stored answers a session of "Test" (` + active + `), not ` + other +
				` Next: pass its own program_id, as get_workout shows it, or omit program_id`},
		{"no active program", Recap{In: WorkoutIn{ProgramID: active, Session: &SessionRef{Ordinal: 1}, Gym: "Home"}, Movements: recapMovements(), Profile: DefaultProfile("")},
			"no_active_program: there is no active program to record a workout against Next: omit session to record a one-off, or import a program first"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := planWorkoutErr(t, tt.r); got != tt.wantErr {
				t.Errorf("error\n got %s\nwant %s", got, tt.wantErr)
			}
		})
	}
}

// A correction or a delete may name the version of the workout it was made
// from (decision 0048); one made from an older version is a conflict.
func TestCheckUnchanged(t *testing.T) {
	t.Parallel()
	w := StoredWorkout{ID: "wo_stored", UpdatedAt: "2026-10-12T18:01:00Z"}
	const conflict = "conflict: expected_updated_at: wo_stored was last changed at 2026-10-12T18:01:00Z, not "
	tests := []struct {
		name, expected, what, wantErr string
	}{
		{"not given", "", "correction", ""},
		{"the stored version", "2026-10-12T18:01:00Z", "correction", ""},
		{"the same instant in another offset", "2026-10-12T19:01:00+01:00", "delete", ""},
		{"the same second, with a fraction", "2026-10-12T18:01:00.5Z", "correction", ""},
		{"an older version", "2026-10-12T18:00:00Z", "correction",
			conflict + "2026-10-12T18:00:00Z Next: get_workout shows it now; preview the correction again"},
		{"an older version, given in another offset", "2026-10-12T20:00:00+02:00", "delete",
			conflict + "2026-10-12T18:00:00Z Next: get_workout shows it now; preview the delete again"},
		{"a later time than it has", "2026-10-12T18:02:00Z", "correction",
			conflict + "2026-10-12T18:02:00Z Next: get_workout shows it now; preview the correction again"},
		{"a date", "2026-10-12", "correction",
			`invalid_input: expected_updated_at: "2026-10-12" is not a time in the form 2026-10-24T18:00:00Z Next: pass the workout's updated_at as get_workout returns it`},
		{"not a time", "yesterday", "delete",
			`invalid_input: expected_updated_at: "yesterday" is not a time in the form 2026-10-24T18:00:00Z Next: pass the workout's updated_at as get_workout returns it`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ""
			if err := CheckUnchanged(w, tt.expected, tt.what); err != nil {
				got = err.Error()
			}
			if got != tt.wantErr {
				t.Errorf("error\n got %q\nwant %q", got, tt.wantErr)
			}
		})
	}
}

// A load over 3× the movement's heaviest recorded load warns (decision
// 0049); the heaviest is given per unit and compared in kg.
func TestOverHeaviest(t *testing.T) {
	t.Parallel()
	kg, lb := KG, LB
	perf := func(m *Movement, loads ...float64) StoredPerformance {
		p := StoredPerformance{Status: Added, Movement: m}
		for i, l := range loads {
			p.Sets = append(p.Sets, SetOut{Position: i + 1, Side: None, Value: 5, Unit: Reps, Load: new(l), LoadUnit: &kg})
		}
		return p
	}
	inLB := func(p StoredPerformance) StoredPerformance {
		for i := range p.Sets {
			p.Sets[i].LoadUnit = &lb
		}
		return p
	}
	bench := &pressA
	planned := &Movement{Name: "Sled Push", RepUnit: Reps, Laterality: Bilateral}
	heaviest := map[string][]Load{pressA.ID: {{Value: 80, Unit: KG}}, pullUp.ID: {{Value: 80, Unit: KG}, {Value: 200, Unit: LB}}}
	const over = " over 3× your heaviest recorded "
	tests := []struct {
		name  string
		perfs []StoredPerformance
		want  []string
	}{
		{"three times the heaviest", []StoredPerformance{perf(bench, 240)}, nil},
		{"over three times", []StoredPerformance{perf(bench, 100, 240.5, 300)}, []string{"Paused Bench has a load of 240.5 kg," + over + "(80 kg); check the unit"}},
		{"over three times, in lb", []StoredPerformance{inLB(perf(bench, 530))}, []string{"Paused Bench has a load of 530 lb," + over + "(80 kg); check the unit"}},
		{"under three times, in lb", []StoredPerformance{inLB(perf(bench, 529))}, nil},
		{"the heaviest in lb, heavier than in kg", []StoredPerformance{perf(&pullUp, 272), perf(&pullUp, 273)},
			[]string{"Pull Up has a load of 273 kg," + over + "(200 lb); check the unit"}},
		{"over the plausible limit warns for that alone", []StoredPerformance{perf(bench, 600)}, nil},
		{"no load, no load above 0", []StoredPerformance{perf(bench, 0, -20), {Status: Added, Movement: bench, Sets: []SetOut{{Position: 1, Value: 5, Unit: Reps}}}}, nil},
		{"no history", []StoredPerformance{perf(&chinUp, 400)}, nil},
		{"a movement the write creates", []StoredPerformance{perf(planned, 400)}, nil},
		{"a dropped slot", []StoredPerformance{{Slot: 1, Status: Dropped, Prescribed: bench, Reason: Time}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, OverHeaviest(StoredWorkout{Performances: tt.perfs}, heaviest)); diff != "" {
				t.Errorf("warnings (-want +got):\n%s", diff)
			}
		})
	}
	if got, want := (StoredWorkout{Performances: []StoredPerformance{perf(bench, 1), perf(planned, 1), perf(&pullUp, 1), perf(bench, 2)}}).MovementIDs(),
		[]string{pressA.ID, pullUp.ID}; !slices.Equal(got, want) {
		t.Errorf("movement ids = %v, want %v", got, want)
	}
}

// A workout against a session already skipped in this pass of a rotation is
// recorded, and warns that the skip stays.
func TestPlanWorkoutRotationSkippedInThisPass(t *testing.T) {
	t.Parallel()
	slot := func(m Movement) []Slot {
		return []Slot{{Position: 1, DocumentName: m.Name, Movement: m, Prescription: Prescription{Sets: 3, Min: 5, Max: 8, Unit: Reps}}}
	}
	r := recap(WorkoutIn{Session: &SessionRef{Ordinal: 2}, Gym: "Home", Performances: []PerformanceIn{{Slot: 1, Status: Done, Sets: tenReps}}})
	r.Program = &ProgramSnapshot{ID: "prg_rot", Title: "Freestyle", ResumeOrdinal: 1, Repeats: true, Active: true,
		Sessions: []SessionState{{SessionOut: Unlabelled(1, "Push")}, {SessionOut: Unlabelled(2, "Pull"), Skipped: true}},
		Events:   []RotationEvent{{Ordinal: 2, Date: recapToday, CreatedAt: "2026-10-12T10:00:00Z", ID: "skp_1", Skip: true}},
		Slots:    map[int][]Slot{1: slot(pullUp), 2: slot(chinUp)}}

	p := planWorkout(t, r)
	wantWarnings := []string{"Session 2 is skipped in pass 1; the workout is recorded against it all the same and the skip stays"}
	if diff := cmp.Diff(wantWarnings, p.Warnings); diff != "" {
		t.Errorf("warnings (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"Records Session 2 on 2026-10-12 at Home", "Completes Session 2"}, p.Effects); diff != "" {
		t.Errorf("effects (-want +got):\n%s", diff)
	}
	if p.Position.Next == nil || p.Position.Next.Ordinal != 1 || p.Position.Pass == nil || *p.Position.Pass != 1 {
		t.Errorf("position = %+v, want next 1 in pass 1", p.Position)
	}
}

// A done performance may name its movement, and a name Hewn can't find is an
// error even though the slot says what was done.
func TestPlanWorkoutDoneWithAnUnknownMovement(t *testing.T) {
	t.Parallel()
	in := with(0, PerformanceIn{Slot: 1, Status: Done, Movement: &MovementRef{Name: "Mystery Lift"}, Sets: tenReps})
	const want = `invalid_input: performances[0].movement.name: "Mystery Lift" matches none of your movements and no library entry Next: `
	if got := planWorkoutErr(t, recap(in)); !strings.HasPrefix(got, want) {
		t.Errorf("error\n got %s\nwant %s", got, want)
	}
}
