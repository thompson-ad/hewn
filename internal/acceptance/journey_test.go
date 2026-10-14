package acceptance

// The journey: one user's first day with Hewn, end to end, as the agent
// would drive it (design §11.1; UX §4). It is the top of the pyramid and the
// template for docs/qa-script.md; keep the two in step.

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/hewntest"
)

func TestJourney_AFirstDayWithHewn(t *testing.T) {
	t.Parallel()
	srv := hewntest.Start(t)
	aaron := srv.User(t, "Aaron")

	// Onboarding: the profile, once, in one conversation.
	profile := "## Gyms\n- Home: barbell, rack, bench, dumbbells to 30 kg, pull-up bar\n- City Gym: everything, busy after 6pm\n\n" +
		"## Rules\n- Never barbell back squats (lower back)."
	var p profileCommitted
	decode(t, aaron.Call(t, "update_profile", map[string]any{"mode": "replace", "body": profile, "timezone": "Europe/London"}), &p)
	if p.Record.Body != profile || p.Record.Timezone != "Europe/London" {
		t.Fatalf("profile = %+v", p.Record)
	}

	// Program upload: preview the summary, confirm, commit. Every name is in the library, so nothing is asked.
	var plan importPreview
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": hewntest.FixtureProgram(t)}), &plan)
	if r := plan.Record; r.Sessions != 90 || r.Resolved.LibraryNew != 105 || len(r.Unlinked) != 0 || r.Replaces != nil {
		t.Fatalf("import plan = %+v", r)
	}
	first := aaron.ImportFixtureProgram(t)

	// Before training: one session read. Week 1 Day 1, with the profile and the manual, and no history yet.
	var read sessionRead
	aaron.Decode(t, "get_next_session", nil, &read)
	if read.Status != "ok" || read.Session.Ordinal != 1 || read.Profile.Body != profile || read.Manual.Text != aaron.Instructions() {
		t.Fatalf("session read = %+v", read)
	}
	row := read.Session.Slots[1]
	if row.DocumentName != "BB Bent Over Row" || len(row.LastPerformances) != 0 {
		t.Fatalf("slot 2 = %+v", row)
	}

	// At the gym the barbell is taken; the agent looks for a same-family substitute the gym can support.
	var subs librarySearch
	aaron.Decode(t, "search_library", map[string]any{"family": row.Movement.Library.Family, "available_equipment": []string{"cable"}, "limit": 50}, &subs)
	if !slices.ContainsFunc(subs.Results, func(r libraryResult) bool { return r.ID == "seated-d-handle-cable-row" }) {
		t.Fatalf("no cable row among %d substitutes", subs.Total)
	}

	// Leaving the gym: the recap. Bench "8, 8, 8 at 80", the row swapped for a cable row, curls dropped for time,
	// a bodyweight of 82.5. Preview, show, confirm, write, read back.
	recap := hewntest.Week1Day1().Gym("City Gym").Bodyweight(82.5).
		Done(3, hewntest.Reps(80, 8, 8, 8)).
		Swapped(2, hewntest.Movement().Name("Seated D-Handle Cable Row"), "equipment_busy", hewntest.Reps(55, 10, 10, 9)).
		Dropped(6, "time").Note("ran out of time").
		Build()
	var pre workoutPreview
	decode(t, aaron.Preview(t, "record_workout", recap), &pre)
	effects := strings.Join(pre.Effects, "\n")
	if !containsAll(effects, "Records Week 1 Day 1", "at City Gym", "Completes Week 1 Day 1",
		"Swaps slot 2 BB Bent Over Row for Seated D-Handle Cable Row (equipment_busy)", "Drops slot 6 EZ Bar Preacher Curl (time)",
		"Creates movement Seated D-Handle Cable Row (linked to library seated-d-handle-cable-row)", "Records bodyweight 82.5 kg",
		"Next session becomes Week 1 Day 2") {
		t.Errorf("recap effects = %q", pre.Effects)
	}
	rec := aaron.RecordWorkout(t, recap)

	// The next morning: "bench was 7 on the last set". Fetch, amend, confirm, update by id, echo.
	stored := getWorkout(t, aaron, rec.ID)
	recap["performances"].([]any)[2].(map[string]any)["sets"] = []any{
		map[string]any{"value": 8, "load": 80}, map[string]any{"value": 8, "load": 80}, map[string]any{"value": 7, "load": 80},
	}
	corrected := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, recap))
	if diff := cmp.Diff([]float64{8, 8, 7}, values(corrected.Record.Performances[2].Sets)); diff != "" || corrected.Record.CreatedAt != stored.CreatedAt {
		t.Errorf("corrected bench (-want +got):\n%s created %s → %s", diff, stored.CreatedAt, corrected.Record.CreatedAt)
	}

	// Desk time: the swapped-in movement's progression, by name. It says what it replaced, and why.
	var prog progression
	aaron.Decode(t, "get_progression", map[string]any{"name": "seated d-handle cable row"}, &prog)
	if prog.Total != 1 || prog.Performances[0].Gym != "City Gym" || prog.Performances[0].Status != "swapped" {
		t.Errorf("cable row progression = %+v", prog)
	}
	if p := prog.Performances[0]; p.Prescribed == nil || p.Prescribed.Name != "BB Bent Over Row" || deref(p.Reason) != "equipment_busy" {
		t.Errorf("cable row replaced %+v because %s", p.Prescribed, deref(p.Reason))
	}

	// Day 2 won't happen this week. The agent asks; the user says skip it.
	var skip skipCommitted
	decode(t, aaron.Call(t, "skip_session", map[string]any{"session": map[string]any{"week": 1, "day": 2}, "reason": "travel"}), &skip)
	if skip.Position.Next == nil || skip.Position.Next.Ordinal != 3 {
		t.Errorf("after the skip, next = %+v", skip.Position.Next)
	}
	aaron.Decode(t, "get_next_session", nil, &read)
	if read.Session.Ordinal != 3 || deref(read.Session.Title) != "Challenge · Unilateral dumbbell challenge" {
		t.Errorf("next session = %d %s", read.Session.Ordinal, deref(read.Session.Title))
	}

	// Weeks later the user re-uploads the program, resuming at Week 2 Day 1.
	second := aaron.ImportProgram(t, map[string]any{"markdown": hewntest.FixtureProgram(t), "resume_at": map[string]any{"week": 2, "day": 1}})
	var reimport importCommitted
	if err := json.Unmarshal(second.Output, &reimport); err != nil {
		t.Fatal(err)
	}
	if r := reimport.Record; r.Replaces == nil || r.Replaces.ID != first.ProgramID || r.Resolved.Alias != 105 || r.SessionsMarkedComplete != 3 {
		t.Errorf("re-import = %+v", r)
	}

	// History is still visible: Week 2 Day 1 repeats Week 1 Day 1, and its bench shows the corrected set from the first program.
	aaron.Decode(t, "get_next_session", nil, &read)
	if read.Program.ID != second.ProgramID || read.Session.Ordinal != 4 {
		t.Fatalf("after the re-import = %+v", read.Session)
	}
	bench := read.Session.Slots[2].LastPerformances
	if len(bench) != 1 || bench[0].WorkoutID != rec.ID || *bench[0].ProgramID != first.ProgramID {
		t.Fatalf("bench history = %+v", bench)
	}
	if diff := cmp.Diff([]float64{8, 8, 7}, values(bench[0].Sets)); diff != "" {
		t.Errorf("bench history sets (-want +got):\n%s", diff)
	}
	if b := read.Bodyweight; b == nil || b.Value != 82.5 {
		t.Errorf("bodyweight = %+v", read.Bodyweight)
	}
	var recent struct {
		Total int `json:"total"`
	}
	aaron.Decode(t, "list_recent_workouts", nil, &recent)
	if recent.Total != 1 {
		t.Errorf("recent workouts = %d, want 1", recent.Total)
	}
}
