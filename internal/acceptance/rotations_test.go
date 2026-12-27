package acceptance

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/hewntest"
)

// pushPullLegs is a three-day rotation with no weeks.
func pushPullLegs() *hewntest.ProgramBuilder {
	return hewntest.Program().Title("Freestyle").
		Day(1, "Push").Slot("Flat BB Bench Press", "3 × 7–8").
		Day(2, "Pull").Slot("Pull Up", "3 × 5–8").
		Day(3, "Legs").Slot("Barbell RDL", "3 × 6–8")
}

// rotationAt is where a rotation stands: next, pass and completed sessions.
type rotationAt struct{ Next, Pass, Completed int }

func at(t *testing.T, p position) rotationAt {
	t.Helper()
	if p.Next == nil || p.Pass == nil || p.ProgramComplete {
		t.Fatalf("a rotation's position = %+v: want a next session and a pass, never complete", p)
	}
	return rotationAt{p.Next.Ordinal, *p.Pass, p.CompletedSessions}
}

// statuses is get_program's status for each session, in order.
func statuses(t *testing.T, u *hewntest.User) []string {
	t.Helper()
	var view programView
	u.Decode(t, "get_program", nil, &view)
	var out []string
	for _, w := range view.Weeks {
		for _, s := range w.Sessions {
			out = append(out, s.Status)
		}
	}
	return out
}

func TestA50_ARotationRepeatsInPasses(t *testing.T) {
	t.Parallel()
	// Given a user who imported Push, Pull, Legs as a rotation
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": pushPullLegs().Markdown()})
	record := func(ordinal int) (string, workoutCommitted) {
		clk.advance(time.Minute)
		rec := aaron.RecordWorkout(t, hewntest.Workout().Ordinal(ordinal).Done(1, hewntest.Sets(3, 8, 60)).Build())
		return rec.ID, committedWorkout(t, rec)
	}

	// When they do Push: Pull is next, in pass 1
	_, c := record(1)
	if got := at(t, c.Position); got != (rotationAt{Next: 2, Pass: 1, Completed: 1}) {
		t.Errorf("after Push: %+v", got)
	}
	if diff := cmp.Diff([]string{"Records Session 1 on 2026-10-12 at Home", "Completes Session 1", "Next session becomes Session 2"}, c.Effects); diff != "" {
		t.Errorf("Push effects (-want +got):\n%s", diff)
	}

	// When they do Legs, out of order: Pull stays next
	_, c = record(3)
	if got := at(t, c.Position); got != (rotationAt{Next: 2, Pass: 1, Completed: 2}) {
		t.Errorf("after Legs: %+v", got)
	}

	// When they do Pull: the pass is done, and pass 2 starts at Push
	pull, c := record(2)
	if got := at(t, c.Position); got != (rotationAt{Next: 1, Pass: 2, Completed: 0}) {
		t.Errorf("after Pull: %+v", got)
	}
	if !slices.Contains(c.Effects, "Starts pass 2: next session becomes Session 1") {
		t.Errorf("Pull effects = %q", c.Effects)
	}
	// And every session is pending again in pass 2
	if diff := cmp.Diff([]string{"pending", "pending", "pending"}, statuses(t, aaron)); diff != "" {
		t.Errorf("pass 2 statuses (-want +got):\n%s", diff)
	}

	// When they do Push in pass 2, then Push again
	push, _ := record(1)
	_, c = record(1)
	// Then the second Push is a repeat in this pass (and, all being today, a possible duplicate), and Pull is next
	if diff := cmp.Diff([]string{
		"Session 1 is already done in pass 2, so this one is a repeat",
		"there are already 2 workouts for Session 1 on 2026-10-12 (the latest " + push + "); this may be a duplicate",
	}, c.Warnings); diff != "" {
		t.Errorf("repeat warnings (-want +got):\n%s", diff)
	}
	if !slices.Contains(c.Effects, "Repeats Session 1") || at(t, c.Position) != (rotationAt{Next: 2, Pass: 2, Completed: 1}) {
		t.Errorf("repeat effects %q, position %+v", c.Effects, c.Position)
	}

	// When they delete pass 1's Pull
	var deleted workoutCommitted
	if err := json.Unmarshal(aaron.DeleteWorkout(t, pull).Output, &deleted); err != nil {
		t.Fatal(err)
	}
	// Then the walk is recomputed: pass 1 is not done, and Pull is next in it
	if got := at(t, deleted.Position); got != (rotationAt{Next: 2, Pass: 1, Completed: 2}) {
		t.Errorf("after the delete: %+v", got)
	}
	if !slices.Contains(deleted.Effects, "Returns to pass 1: next session becomes Session 2") {
		t.Errorf("delete effects = %q", deleted.Effects)
	}
	if diff := cmp.Diff([]string{"completed", "pending", "completed"}, statuses(t, aaron)); diff != "" {
		t.Errorf("pass 1 statuses (-want +got):\n%s", diff)
	}
}

func TestA50_ABackdatedWorkoutLandsInItsDatesPass(t *testing.T) {
	t.Parallel()
	// Given a user on a Push, Pull rotation who did Push on the 10th and Push again on the 11th
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": hewntest.Program().
		Day(1, "Push").Slot("Flat BB Bench Press", "3 × 7–8").
		Day(2, "Pull").Slot("Pull Up", "3 × 5–8").Markdown()})
	record := func(ordinal int, on string) workoutCommitted {
		clk.advance(time.Minute)
		return committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().Ordinal(ordinal).On(on).Done(1, hewntest.Sets(3, 8, 60)).Build()))
	}
	record(1, "2026-10-10")
	if c := record(1, "2026-10-11"); at(t, c.Position) != (rotationAt{Next: 2, Pass: 1, Completed: 1}) {
		t.Fatalf("after two Pushes: %+v", c.Position)
	}

	// When they log a forgotten Pull, dated the 9th
	c := record(2, "2026-10-09")

	// Then it counts on its date, before both Pushes: Pull and the first Push finish pass 1,
	// so the second Push is pass 2's, and Pull is next
	if got := at(t, c.Position); got != (rotationAt{Next: 2, Pass: 2, Completed: 1}) {
		t.Errorf("after the backdated Pull: %+v", got)
	}
}

func TestA50_ACorrectionCanFinishARotationsPass(t *testing.T) {
	t.Parallel()
	// Given a user on Push, Pull, Legs who finished pass 1, and in pass 2 did Push and Pull, then recorded Legs as Pull by mistake
	clk := &clock{t: time.Date(2026, 10, 15, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": pushPullLegs().Markdown()})
	recap := func(ordinal int) *hewntest.WorkoutBuilder {
		return hewntest.Workout().Ordinal(ordinal).Done(1, hewntest.Sets(3, 8, 60))
	}
	var last hewntest.Recorded
	for _, ordinal := range []int{1, 2, 3, 1, 2, 2} {
		last = aaron.RecordWorkout(t, recap(ordinal).Build())
		clk.advance(24 * time.Hour)
	}
	if got := at(t, committedWorkout(t, last).Position); got != (rotationAt{Next: 3, Pass: 2, Completed: 2}) {
		t.Fatalf("before the correction: %+v", got)
	}

	// When they correct the last one to Legs
	c := committedWorkout(t, aaron.UpdateWorkout(t, last.ID, recap(3).Build()))

	// Then the preview and the commit say it completes Legs, which with pass 2's Push and Pull starts pass 3
	want := []string{
		"Updates workout " + last.ID + ": Session 3 on 2026-10-20 at Home",
		"Moves it from Session 2 to Session 3",
		"Completes Session 3",
		"Starts pass 3: next session becomes Session 1",
	}
	if diff := cmp.Diff(want, c.Effects); diff != "" || len(c.Warnings) != 0 {
		t.Errorf("effects (-want +got):\n%s\nwarnings %q", diff, c.Warnings)
	}
	if got := at(t, c.Position); got != (rotationAt{Next: 1, Pass: 3, Completed: 0}) {
		t.Errorf("after the correction: %+v", got)
	}
}

func TestA50_AResumePointCountsInTheFirstPassOnly(t *testing.T) {
	t.Parallel()
	// Given a user who imported the rotation resuming at Legs
	aaron := hewntest.Start(t).User(t, "Aaron")
	var com importCommitted
	if err := json.Unmarshal(aaron.ImportProgram(t, map[string]any{"markdown": pushPullLegs().Markdown(), "resume_at": map[string]any{"ordinal": 3}}).Output, &com); err != nil {
		t.Fatal(err)
	}

	// Then Push and Pull count as done in pass 1, and Legs is next
	if got := at(t, com.Position); got != (rotationAt{Next: 3, Pass: 1, Completed: 2}) {
		t.Errorf("after the import: %+v", got)
	}
	if diff := cmp.Diff([]string{"before_resume", "before_resume", "pending"}, statuses(t, aaron)); diff != "" {
		t.Errorf("pass 1 statuses (-want +got):\n%s", diff)
	}

	// When they do Legs
	c := committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().Ordinal(3).Done(1, hewntest.Sets(3, 8, 60)).Build()))

	// Then pass 2 starts at Push, and the resume point no longer counts
	if got := at(t, c.Position); got != (rotationAt{Next: 1, Pass: 2, Completed: 0}) {
		t.Errorf("after Legs: %+v", got)
	}
	if diff := cmp.Diff([]string{"pending", "pending", "pending"}, statuses(t, aaron)); diff != "" {
		t.Errorf("pass 2 statuses (-want +got):\n%s", diff)
	}
}

func TestA52_KeepingAFreestyledSessionStartsARotation(t *testing.T) {
	t.Parallel()
	// Given a user on the reference program
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	fixture := aaron.ImportFixtureProgram(t)

	// When they keep Monday's freestyled session as Push: a one-day rotation
	push := hewntest.Program().Title("Freestyle").Day(1, "Push").
		Slot("Flat BB Bench Press", "3 × 7–8").Slot("Standing BB Shoulder Press", "3 × 8–10").Markdown()
	var pre importPreview
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": push}), &pre)
	// Then the preview says it replaces the reference program
	if pre.Record.Replaces == nil || pre.Record.Replaces.ID != fixture.ProgramID || !pre.Record.Repeats {
		t.Fatalf("plan = %+v", pre.Record)
	}
	aaron.ImportProgram(t, map[string]any{"markdown": push})

	// When they record Monday's workout against it: the session's first run
	monday := aaron.RecordWorkout(t, hewntest.Workout().Ordinal(1).
		Done(1, hewntest.Reps(80, 8, 8, 7)).Done(2, hewntest.Sets(3, 9, 40)).Build())
	c := committedWorkout(t, monday)

	// Then Push is next again, in pass 2
	if got := at(t, c.Position); got != (rotationAt{Next: 1, Pass: 2, Completed: 0}) {
		t.Errorf("after Monday: %+v", got)
	}

	// When on Wednesday they keep another session as Pull: the rotation imported again with a day appended
	clk.advance(48 * time.Hour)
	var view programView
	aaron.Decode(t, "get_program", map[string]any{"include_source_document": true}, &view)
	if view.SourceDocument == nil {
		t.Fatal("no source document")
	}
	pushPull := *view.SourceDocument + "\n## Day 2 — Pull\n\n| Exercise | Sets × Reps |\n|---|---|\n| Pull Up | 3 × 5–8 |\n"
	// And the preview says how far the rotation it replaces had got
	decode(t, aaron.Preview(t, "import_program", map[string]any{"markdown": pushPull}), &pre)
	if !slices.Contains(pre.Effects, `Replaces the active program "Freestyle" (a rotation in pass 2, 1 workout); its workouts stay in your history`) {
		t.Errorf("re-import effects = %q", pre.Effects)
	}
	aaron.ImportProgram(t, map[string]any{"markdown": pushPull})
	wednesday := aaron.RecordWorkout(t, hewntest.Workout().Ordinal(2).Done(1, hewntest.Sets(3, 6, 0)).Build())

	// Then the new rotation has two sessions, and Push is next
	c = committedWorkout(t, wednesday)
	if c.Position.TotalSessions != 2 || at(t, c.Position) != (rotationAt{Next: 1, Pass: 1, Completed: 1}) {
		t.Errorf("after Wednesday: %+v", c.Position)
	}

	// And Monday's bench press is still the Push slot's last performance: history stays with the movement
	var read sessionRead
	aaron.Decode(t, "get_next_session", nil, &read)
	if read.Session == nil || len(read.Session.Slots) != 2 {
		t.Fatalf("session read = %+v", read.Session)
	}
	if last := read.Session.Slots[0].LastPerformances; len(last) != 1 || last[0].WorkoutID != monday.ID || last[0].Session == nil || last[0].Session.Ordinal != 1 {
		t.Errorf("bench last performances = %+v", last)
	}
}

func TestA51_ARotationSkipCountsForOnePass(t *testing.T) {
	t.Parallel()
	// Given a user on Push, Pull, Legs who did Push
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": pushPullLegs().Markdown()})
	record := func(ordinal int) workoutCommitted {
		clk.advance(time.Minute)
		return committedWorkout(t, aaron.RecordWorkout(t, hewntest.Workout().Ordinal(ordinal).Done(1, hewntest.Sets(3, 8, 60)).Build()))
	}
	skip := func(ordinal int, skipped bool, reason string) hewntest.Result {
		clk.advance(time.Minute)
		args := map[string]any{"session": map[string]any{"ordinal": ordinal}, "skipped": skipped}
		if reason != "" {
			args["reason"] = reason
		}
		return aaron.Call(t, "skip_session", args)
	}
	record(1)

	// When they skip Pull this week
	args := map[string]any{"session": map[string]any{"ordinal": 2}, "reason": "not feeling it"}
	var preview, skipped skipCommitted
	decode(t, aaron.Preview(t, "skip_session", args), &preview)
	decode(t, skip(2, true, "not feeling it"), &skipped)

	// Then Pull is skipped for this pass, and Legs is next, still in pass 1
	if skipped.Record.Status != "skipped" || at(t, skipped.Position) != (rotationAt{Next: 3, Pass: 1, Completed: 2}) {
		t.Errorf("after the skip: %+v", skipped)
	}
	want := []string{"Skips Session 2 (not feeling it)", "Next session becomes Session 3"}
	if diff := cmp.Diff(want, skipped.Effects); diff != "" || !slices.Equal(preview.Effects, skipped.Effects) {
		t.Errorf("effects (-want +got):\n%s\npreview %q", diff, preview.Effects)
	}

	// When they skip it again this pass, or skip Push, which they did this pass
	for ordinal, want := range map[int]string{
		2: "conflict: session: Session 2 is already skipped this pass",
		1: "conflict: session: Session 1 is already done this pass",
	} {
		// Then it is a conflict
		if res := skip(ordinal, true, ""); !res.IsError || !strings.HasPrefix(res.Text, want) {
			t.Errorf("skip %d = %+v, want %s", ordinal, res, want)
		}
	}

	// When they change their mind and unskip Pull
	var unskipped skipCommitted
	decode(t, skip(2, false, ""), &unskipped)
	// Then it is pending, and next again
	if diff := cmp.Diff([]string{"Unskips Session 2", "Next session becomes Session 2"}, unskipped.Effects); diff != "" || unskipped.Record.Status != "pending" {
		t.Errorf("unskip effects (-want +got):\n%s\nstatus %s", diff, unskipped.Record.Status)
	}
	// And unskipping it again finds no skip in this pass
	if res := skip(2, false, ""); !res.IsError || !strings.HasPrefix(res.Text, "not_found: session: Session 2 is not skipped this pass") {
		t.Errorf("second unskip = %+v", res)
	}

	// When they skip Pull after all, and do Legs
	decode(t, skip(2, true, ""), &skipped)
	c := record(3)
	// Then Push, the skip and Legs finish pass 1, and pass 2 starts at Push
	if got := at(t, c.Position); got != (rotationAt{Next: 1, Pass: 2, Completed: 0}) {
		t.Errorf("after Legs: %+v", got)
	}
	if !slices.Contains(c.Effects, "Starts pass 2: next session becomes Session 1") {
		t.Errorf("Legs effects = %q", c.Effects)
	}

	// And Pull comes round again: after Push in pass 2, Pull is next and pending
	if got := at(t, record(1).Position); got != (rotationAt{Next: 2, Pass: 2, Completed: 1}) {
		t.Errorf("after Push in pass 2: %+v", got)
	}
	if diff := cmp.Diff([]string{"completed", "pending", "pending"}, statuses(t, aaron)); diff != "" {
		t.Errorf("pass 2 statuses (-want +got):\n%s", diff)
	}
}

func TestA51_UnskippingTheSkipThatFinishedAPassReturnsToIt(t *testing.T) {
	t.Parallel()
	// Given a user on a one-day rotation, who skipped Push this week: that skip finished pass 1
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Day(1, "Push").Slot("Flat BB Bench Press", "3 × 7–8").Markdown()})
	var skipped skipCommitted
	decode(t, aaron.Call(t, "skip_session", map[string]any{"session": map[string]any{"ordinal": 1}}), &skipped)
	if at(t, skipped.Position) != (rotationAt{Next: 1, Pass: 2, Completed: 0}) || skipped.Record.Status != "skipped" {
		t.Fatalf("after the skip: %+v", skipped)
	}

	// When they change their mind and unskip it
	var unskipped skipCommitted
	decode(t, aaron.Call(t, "skip_session", map[string]any{"session": map[string]any{"ordinal": 1}, "skipped": false}), &unskipped)

	// Then the skip is gone and the rotation is back in pass 1, with Push next and pending
	if at(t, unskipped.Position) != (rotationAt{Next: 1, Pass: 1, Completed: 0}) || unskipped.Record.Status != "pending" {
		t.Errorf("after the unskip: %+v", unskipped)
	}
	if diff := cmp.Diff([]string{"Unskips Session 1", "Returns to pass 1: next session becomes Session 1"}, unskipped.Effects); diff != "" {
		t.Errorf("unskip effects (-want +got):\n%s", diff)
	}
}

func TestA51_ASkipAfterTheTimezoneMovesWestCountsForTheCurrentPass(t *testing.T) {
	t.Parallel()
	// Given a user who finished pass 1 of Push, Pull, Legs on 13 October in UTC
	clk := &clock{t: time.Date(2026, 10, 13, 3, 0, 0, 0, time.UTC)}
	aaron := hewntest.Start(t, hewntest.WithClock(clk.now)).User(t, "Aaron")
	aaron.ImportProgram(t, map[string]any{"markdown": pushPullLegs().Markdown()})
	for ordinal := 1; ordinal <= 3; ordinal++ {
		clk.advance(time.Minute)
		aaron.RecordWorkout(t, hewntest.Workout().Ordinal(ordinal).On("2026-10-13").Done(1, hewntest.Sets(3, 8, 60)).Build())
	}
	// And who then moved to Los Angeles, where today is still 12 October
	decode(t, aaron.Call(t, "update_profile", map[string]any{"mode": "append", "timezone": "America/Los_Angeles"}), &profileCommitted{})
	skip := func(skipped bool) hewntest.Result {
		clk.advance(time.Minute)
		return aaron.Call(t, "skip_session", map[string]any{"session": map[string]any{"ordinal": 1}, "skipped": skipped})
	}

	// When they skip Push
	var skipped skipCommitted
	decode(t, skip(true), &skipped)
	// Then the skip counts for pass 2, and Pull is next
	if got := at(t, skipped.Position); got != (rotationAt{Next: 2, Pass: 2, Completed: 1}) {
		t.Errorf("after the skip: %+v", got)
	}
	if diff := cmp.Diff([]string{"Skips Session 1", "Next session becomes Session 2"}, skipped.Effects); diff != "" {
		t.Errorf("skip effects (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"skipped", "pending", "pending"}, statuses(t, aaron)); diff != "" {
		t.Errorf("pass 2 statuses (-want +got):\n%s", diff)
	}

	// When they skip it again
	// Then it is a conflict
	if res := skip(true); !res.IsError || !strings.HasPrefix(res.Text, "conflict: session: Session 1 is already skipped this pass") {
		t.Errorf("second skip = %+v", res)
	}

	// When they change their mind and unskip it
	var unskipped skipCommitted
	decode(t, skip(false), &unskipped)
	// Then Push is pending, and next again, still in pass 2
	if got := at(t, unskipped.Position); got != (rotationAt{Next: 1, Pass: 2, Completed: 0}) || unskipped.Record.Status != "pending" {
		t.Errorf("after the unskip: %+v, status %s", got, unskipped.Record.Status)
	}
	if diff := cmp.Diff([]string{"Unskips Session 1", "Next session becomes Session 1"}, unskipped.Effects); diff != "" {
		t.Errorf("unskip effects (-want +got):\n%s", diff)
	}
}
