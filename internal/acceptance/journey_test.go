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

	// An import with names not in the library. The preview is a summary: Pull Up resolves to the library,
	// and the four other names would become unlinked movements, with a warning.
	accessory := "# Accessory block\n\n# Week 1\n## Day 1 — Lower\n| Exercise | Sets × Reps |\n|---|---|\n" +
		"| Belt Squat | 3 × 8–10 |\n| Meadows Row | 3 × 10–12 each side |\n| Pallof Press | 2 × 10 each side |\n" +
		"| Plank (weighted) | 2 × 30–45 s |\n| Pull Up | 3 × 5–8 |\n"
	var plan importPreview
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": accessory}), &plan)
	if r := plan.Record; r.Weeks != 1 || r.Sessions != 1 || r.Slots != 5 || r.Resolved.LibraryNew != 1 || len(plan.Warnings) != 1 ||
		!slices.Equal(r.Unlinked, []string{"Belt Squat", "Meadows Row", "Pallof Press", "Plank (weighted)"}) {
		t.Fatalf("accessory plan = %+v, warnings %q", r, plan.Warnings)
	}

	// The agent searches the library for them and asks only about real choices. "Link the plank to the library
	// Plank; Meadows Row is one arm at a time; leave the rest unlinked." The second preview names those choices.
	var planks librarySearch
	aaron.Decode(t, "search_library", map[string]any{"query": "plank"}, &planks)
	if !slices.ContainsFunc(planks.Results, func(r libraryResult) bool { return r.ID == "plank" }) {
		t.Fatalf("no plank among %d results", planks.Total)
	}
	resolved := map[string]any{"markdown": accessory, "resolutions": []any{
		map[string]any{"name": "Plank (weighted)", "movement": hewntest.Movement().Library("plank").Ref()},
		map[string]any{"name": "Meadows Row", "movement": hewntest.Movement().Laterality("unilateral").Ref()},
	}}
	decode(t, aaron.Preview(t, "import_program", resolved), &plan)
	if !containsAll(strings.Join(plan.Effects, "\n"), "Plank → library plank", "Meadows Row (unilateral)") {
		t.Errorf("accessory effects = %q", plan.Effects)
	}
	var accessoryImport importCommitted
	if err := json.Unmarshal(aaron.ImportProgram(t, resolved).Output, &accessoryImport); err != nil {
		t.Fatal(err)
	}
	if m, next := accessoryImport.Record.MovementsCreated, accessoryImport.Position.Next; m.Linked != 2 || m.Unlinked != 3 || next == nil || next.Ordinal != 1 {
		t.Fatalf("accessory import created %+v, next %+v", m, next)
	}

	// "Belt Squat is basically a hack squat machine": linked to the closest entry, which it has no history to keep from.
	var belt linkCommitted
	decode(t, aaron.LinkMovement(t, movementNamed(t, aaron, "Belt Squat").ID, new("hack-squat")), &belt)
	if r := belt.Record; r.Library == nil || r.Library.ID != "hack-squat" || r.Name != "Belt Squat" {
		t.Fatalf("belt squat = %+v", r)
	}

	// The reference program: preview the summary, confirm, commit. Every name is in the library, so nothing is asked;
	// Pull Up and Hack Squat resolve to the movements the accessory block made, and it replaces that block.
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": hewntest.FixtureProgram(t)}), &plan)
	if r := plan.Record; r.Sessions != 90 || r.UniqueNames != 105 || r.Resolved.Alias != 1 || r.Resolved.LibraryExisting != 1 ||
		r.Resolved.LibraryNew != 103 || len(r.Unlinked) != 0 || r.Replaces == nil || r.Replaces.Title != "Accessory block" {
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
	// The commit names the program the preview showed, so a re-import elsewhere in between would refuse it.
	recap["program_id"] = *pre.Record.ProgramID
	rec := aaron.RecordWorkout(t, recap)

	// The next morning: "bench was 7 on the last set". Fetch, amend, confirm, update by id naming the version fetched, echo.
	stored := getWorkout(t, aaron, rec.ID)
	recap["performances"].([]any)[2].(map[string]any)["sets"] = []any{
		map[string]any{"value": 8, "load": 80}, map[string]any{"value": 8, "load": 80}, map[string]any{"value": 7, "load": 80},
	}
	recap["expected_updated_at"] = stored.UpdatedAt
	corrected := committedWorkout(t, aaron.UpdateWorkout(t, rec.ID, recap))
	if diff := cmp.Diff([]float64{8, 8, 7}, values(corrected.Record.Performances[2].Sets)); diff != "" || corrected.Record.CreatedAt != stored.CreatedAt {
		t.Errorf("corrected bench (-want +got):\n%s created %s → %s", diff, stored.CreatedAt, corrected.Record.CreatedAt)
	}
	// Its effects say what changed and nothing else: the swap, the drop and the bodyweight stay as they were.
	if diff := cmp.Diff([]string{"Updates workout " + rec.ID + ": Week 1 Day 1 on " + stored.PerformedOn + " at City Gym",
		"Changes slot 3 Flat BB Bench Press: set 3 8 → 7", "Keeps bodyweight 82.5 kg"}, corrected.Effects); diff != "" {
		t.Errorf("correction effects (-want +got):\n%s", diff)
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

	// Off-plan (QA part 7). The user keeps a freestyled session as Push: a one-day rotation that replaces
	// the program, then the workout against it, its first run. Push is next again, in pass 2.
	push := "# Freestyle\n\n## Day 1 — Push\n| Exercise | Sets × Reps |\n|---|---|\n" +
		"| Flat BB Bench Press | 3 × 7–8 |\n| Standing BB Shoulder Press | 3 × 9 |\n"
	aaron.ImportProgram(t, map[string]any{"markdown": push})
	monday := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().Ordinal(1).
		Done(1, hewntest.Reps(80, 8, 8, 7)).Done(2, hewntest.Sets(3, 9, 40)).Build()))
	if p := monday.Position; p.Next == nil || p.Next.Ordinal != 1 || p.Pass == nil || *p.Pass != 2 {
		t.Errorf("after keeping Push: %+v", p)
	}

	// Pull joins the rotation: the document fetched, a day appended, imported again, and the workout against it.
	var view programView
	aaron.Decode(t, "get_program", map[string]any{"include_source_document": true}, &view)
	aaron.ImportProgram(t, map[string]any{"markdown": *view.SourceDocument +
		"\n## Day 2 — Pull\n| Exercise | Sets × Reps |\n|---|---|\n| Pull Up | 3 × 5–8 |\n"})
	aaron.RecordWorkout(t, hewntest.Workout().Ordinal(2).Done(1, hewntest.Sets(3, 6, 0)).Build())

	// What's next is Push. The user skips it this week, which finishes the pass: Push again, in pass 2.
	aaron.Decode(t, "get_next_session", nil, &read)
	if read.Session == nil || read.Session.Ordinal != 1 || deref(read.Session.Title) != "Push" {
		t.Fatalf("next in the rotation = %+v", read.Session)
	}
	decode(t, aaron.Call(t, "skip_session", map[string]any{"session": map[string]any{"ordinal": 1}}), &skip)
	if !slices.Contains(skip.Effects, "Starts pass 2: next session becomes Session 1") {
		t.Errorf("skip effects = %q", skip.Effects)
	}
	// Undoing it, before anything else happens, returns to pass 1; skipping again finishes it once more.
	var unskip skipCommitted
	decode(t, aaron.Call(t, "skip_session", map[string]any{"session": map[string]any{"ordinal": 1}, "skipped": false}), &unskip)
	if !slices.Contains(unskip.Effects, "Returns to pass 1: next session becomes Session 1") {
		t.Errorf("unskip effects = %q", unskip.Effects)
	}
	decode(t, aaron.Call(t, "skip_session", map[string]any{"session": map[string]any{"ordinal": 1}}), &skip)

	// The leg day built in chat is logged as a one-off: no session, and the rotation stays where it was.
	legs := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().
		Did(hewntest.Movement().Name("Barbell RDL"), hewntest.Sets(3, 10, 60)).
		Did(hewntest.Movement().Name("RFE DB Split Squat"), hewntest.Sets(3, 10, 16).PerSide()).Build()))
	if p := legs.Position; legs.Record.Session != nil || p.Next == nil || p.Next.Ordinal != 1 || p.Pass == nil || *p.Pass != 2 {
		t.Errorf("one-off leg day: session %+v, position %+v", legs.Record.Session, p)
	}

	// Keeping the leg day later: the rotation imported again with Legs appended, and the one-off not recorded
	// again. Its history is already on the movements.
	aaron.Decode(t, "get_program", map[string]any{"include_source_document": true}, &view)
	kept := aaron.ImportProgram(t, map[string]any{"markdown": *view.SourceDocument +
		"\n## Day 3 — Legs\n| Exercise | Sets × Reps |\n|---|---|\n| Barbell RDL | 3 × 10 |\n| RFE DB Split Squat | 3 × 10 each side |\n"})
	var withLegs importCommitted
	if err := json.Unmarshal(kept.Output, &withLegs); err != nil {
		t.Fatal(err)
	}
	if withLegs.Record.Sessions != 3 || withLegs.Record.Replaces == nil {
		t.Errorf("keeping the leg day: %+v", withLegs.Record)
	}
	var rdl progression
	aaron.Decode(t, "get_progression", map[string]any{"name": "Barbell RDL"}, &rdl)
	if len(rdl.Performances) != 1 || rdl.Performances[0].WorkoutID != legs.Record.ID {
		t.Errorf("RDL history = %+v, want only the one-off", rdl.Performances)
	}

	// A recap with things left out (QA part 12): the bench done with no numbers, the presses dropped, no reason said.
	vague := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().Ordinal(1).Done(1, nil).Dropped(2, "").Build()))
	if !slices.Contains(vague.Effects, "Records slot 1 Flat BB Bench Press as done, sets not recorded") ||
		!slices.Contains(vague.Effects, "Drops slot 2 Standing BB Shoulder Press") {
		t.Errorf("vague recap effects = %q", vague.Effects)
	}
	// The bench's progression has it, while the session read goes by the last one with numbers.
	var benched progression
	aaron.Decode(t, "get_progression", map[string]any{"name": "Flat BB Bench Press"}, &benched)
	if len(benched.Performances) == 0 || benched.Performances[0].WorkoutID != vague.Record.ID || len(benched.Performances[0].Sets) != 0 {
		t.Errorf("bench progression = %+v, want the vague recap first, with no sets", benched.Performances)
	}
	aaron.Decode(t, "get_next_session", map[string]any{"session": map[string]any{"ordinal": 1}}, &read)
	if last := read.Session.Slots[0].LastPerformances; len(last) == 0 || last[0].WorkoutID != monday.Record.ID {
		t.Errorf("bench history = %+v, want Monday's first", last)
	}
}
