package acceptance

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/hewntest"
)

// pastPerformance is a PastPerformance as the scenarios read it.
type pastPerformance struct {
	WorkoutID   string   `json:"workout_id"`
	PerformedOn string   `json:"performed_on"`
	Gym         string   `json:"gym"`
	ProgramID   *string  `json:"program_id"`
	Session     *session `json:"session"`
	Status      string   `json:"status"`
	Movement    struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"movement"`
	Prescribed *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"prescribed"`
	Reason *string  `json:"reason"`
	Sets   []setOut `json:"sets"`
	Notes  *string  `json:"notes"`
}

type sessionRead struct {
	Status  string `json:"status"`
	Program *struct {
		ID             string `json:"id"`
		Title          string `json:"title"`
		LibraryVersion string `json:"library_version"`
	} `json:"program"`
	Position *position `json:"position"`
	Session  *struct {
		Ordinal        int     `json:"ordinal"`
		Week           *int    `json:"week"`
		Day            *int    `json:"day"`
		Title          *string `json:"title"`
		Notes          *string `json:"notes"`
		WeekTitle      *string `json:"week_title"`
		WeekNotes      *string `json:"week_notes"`
		Completed      bool    `json:"completed"`
		TimesCompleted int     `json:"times_completed"`
		Slots          []struct {
			Position     int           `json:"position"`
			DocumentName string        `json:"document_name"`
			Movement     movementBrief `json:"movement"`
			Prescription struct {
				Sets int    `json:"sets"`
				Min  int    `json:"min"`
				Max  int    `json:"max"`
				Unit string `json:"unit"`
			} `json:"prescription"`
			LastPerformances []pastPerformance `json:"last_performances"`
		} `json:"slots"`
	} `json:"session"`
	Bodyweight *struct {
		Value      float64 `json:"value"`
		Unit       string  `json:"unit"`
		MeasuredOn string  `json:"measured_on"`
	} `json:"bodyweight"`
	Profile *profileOut `json:"profile"`
	Manual  *struct {
		Version string `json:"version"`
		Text    string `json:"text"`
	} `json:"manual"`
}

func manualFile(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../mcpserver/manual.md")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestA10_TheSessionReadReturnsTheNextSessionWhole(t *testing.T) {
	t.Parallel()
	// Given a user at the start of the reference program
	aaron := hewntest.Start(t).User(t, "Aaron")
	imp := aaron.ImportFixtureProgram(t)

	// When they ask for the next session
	var read sessionRead
	aaron.Decode(t, "get_next_session", nil, &read)

	// Then it is Week 1 Day 1 of the active program, with its week's title and notes
	if read.Status != "ok" || read.Program == nil || read.Program.ID != imp.ProgramID || read.Program.LibraryVersion != "1.2.0+2026-10-25" {
		t.Fatalf("status %q, program %+v", read.Status, read.Program)
	}
	if p := read.Position; p == nil || p.Next == nil || p.Next.Ordinal != 1 || p.CompletedSessions != 0 || p.TotalSessions != 90 {
		t.Errorf("position = %+v", read.Position)
	}
	s := read.Session
	if s == nil {
		t.Fatal("no session")
	}
	if s.Ordinal != 1 || *s.Week != 1 || *s.Day != 1 || deref(s.Title) != "Push / Pull · Barbell bench & overhead press" ||
		deref(s.WeekTitle) != "Week 1" || s.Completed || s.TimesCompleted != 0 {
		t.Errorf("session = ordinal %d, week %v, day %v, title %s, week title %s, completed %v (%d)",
			s.Ordinal, s.Week, s.Day, deref(s.Title), deref(s.WeekTitle), s.Completed, s.TimesCompleted)
	}
	if deref(s.WeekNotes) != "Perform in the order listed. Rest 2–3 min after the big lifts, ~90 s after everything else." {
		t.Errorf("week notes = %s", deref(s.WeekNotes))
	}
	// And its six slots in order, each with its prescription and library brief, and no history yet
	var names []string
	for i, sl := range s.Slots {
		names = append(names, sl.DocumentName)
		if sl.Position != i+1 || sl.LastPerformances == nil || len(sl.LastPerformances) != 0 {
			t.Errorf("slot %d = %+v", i+1, sl)
		}
	}
	want := []string{"Pull Up", "BB Bent Over Row", "Flat BB Bench Press", "Standing BB Shoulder Press", "Cable Face Pulls", "EZ Bar Preacher Curl"}
	if diff := cmp.Diff(want, names); diff != "" {
		t.Errorf("slots (-want +got):\n%s", diff)
	}
	pullUp := s.Slots[0]
	if p := pullUp.Prescription; p.Sets != 3 || p.Min != 5 || p.Max != 8 || p.Unit != "reps" {
		t.Errorf("Pull Up prescription = %+v", p)
	}
	if m := pullUp.Movement; m.Name != "Pull Up" || m.ID == "" || m.Library == nil || m.Library.ID != "pull-up" || m.Library.Family == "" {
		t.Errorf("Pull Up movement = %+v", m)
	}
	var brief struct {
		Session struct {
			Slots []struct {
				Movement struct {
					Library map[string]any `json:"library"`
				} `json:"movement"`
			} `json:"slots"`
		} `json:"session"`
	}
	r := aaron.Call(t, "get_next_session", nil)
	decode(t, r, &brief)
	lib := brief.Session.Slots[0].Movement.Library
	if lib["demo_url"] != "https://www.youtube.com/watch?v=hsk9Uk3OgOU" || lib["equipment"] == nil || lib["family"] == nil {
		t.Errorf("Pull Up library brief = %v", lib)
	}
	// And the profile and the manual, and no bodyweight yet
	if read.Profile == nil || read.Profile.Units != "kg" || read.Profile.Timezone != "UTC" {
		t.Errorf("profile = %+v", read.Profile)
	}
	if read.Manual == nil || !strings.HasPrefix(read.Manual.Version, "v3.") || read.Manual.Text != manualFile(t) {
		t.Errorf("manual = %+v", read.Manual)
	}
	if read.Bodyweight != nil {
		t.Errorf("bodyweight = %+v, want null", read.Bodyweight)
	}
}

func TestA11_LastPerformancesAreNewestFirstPerSideWithTheirGym(t *testing.T) {
	t.Parallel()
	// Given a user who did Week 1 Day 3, all unilateral, three times at two gyms, the oldest recorded last
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	middle := aaron.RecordWorkout(t, hewntest.Week1Day3().Gym("City Gym").On("2026-10-03").Build())
	newest := aaron.RecordWorkout(t, hewntest.Week1Day3().Done(1, hewntest.Reps(22, 8, 7).PerSide()).On("2026-10-05").Build())
	oldest := aaron.RecordWorkout(t, hewntest.Week1Day3().On("2026-10-01").Build())

	// When they read Week 1 Day 3 with the default history
	var read sessionRead
	aaron.Decode(t, "get_next_session", map[string]any{"session": map[string]any{"week": 1, "day": 3}}, &read)

	// Then each slot has the two newest performances of its movement, with their dates and gyms
	rdl := read.Session.Slots[0]
	var got []string
	for _, p := range rdl.LastPerformances {
		got = append(got, p.WorkoutID+" "+p.PerformedOn+" "+p.Gym)
	}
	want := []string{newest.ID + " 2026-10-05 Home", middle.ID + " 2026-10-03 City Gym"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("last performances (-want +got):\n%s", diff)
	}
	// And each one per side, with its loads, status, movement and session
	last := rdl.LastPerformances[0]
	if diff := cmp.Diff([]string{"left", "right", "left", "right"}, sides(last.Sets)); diff != "" {
		t.Errorf("sides (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]float64{8, 8, 7, 7}, values(last.Sets)); diff != "" {
		t.Errorf("values (-want +got):\n%s", diff)
	}
	if last.Status != "done" || last.Movement.ID != rdl.Movement.ID || last.Movement.Name != "Single Leg Dumbbell RDL" ||
		last.Session == nil || last.Session.Ordinal != 3 || last.ProgramID == nil || *last.Sets[0].Load != 22 {
		t.Errorf("last performance = %+v", last)
	}
	for _, sl := range read.Session.Slots {
		if len(sl.LastPerformances) != 2 {
			t.Errorf("slot %d has %d last performances, want 2", sl.Position, len(sl.LastPerformances))
		}
	}

	// When they ask for one, or for three
	aaron.Decode(t, "get_next_session", map[string]any{"session": map[string]any{"ordinal": 3}, "history": 1}, &read)
	if p := read.Session.Slots[5].LastPerformances; len(p) != 1 || p[0].WorkoutID != newest.ID || p[0].Sets[0].Unit != "seconds" {
		t.Errorf("history 1: side plank = %+v", p)
	}
	aaron.Decode(t, "get_next_session", map[string]any{"session": map[string]any{"ordinal": 3}, "history": 3}, &read)
	if p := read.Session.Slots[0].LastPerformances; len(p) != 3 || p[2].WorkoutID != oldest.ID {
		t.Errorf("history 3 = %+v", p)
	}
	// Then they get that many; and history outside 1–5 is invalid
	for _, h := range []int{6, -1} {
		if r := aaron.Call(t, "get_next_session", map[string]any{"history": h}); !r.IsError || !strings.HasPrefix(r.Text, "invalid_input: history:") {
			t.Errorf("history %d = %+v", h, r)
		}
	}
}

func TestA45_HistorySaysWhatASwapReplacedAndWhy(t *testing.T) {
	t.Parallel()
	// Given a user who swapped the pull-up for chin-ups (bar busy) and added planks in Week 1 Day 1,
	// then did Week 1 Day 1 again as written
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	swapped := aaron.RecordWorkout(t, hewntest.Week1Day1().
		Swapped(1, hewntest.Movement().Name("Chin Up"), "equipment_busy", hewntest.Sets(3, 8, 0)).
		Added(hewntest.Movement().Name("Plank"), "preference", hewntest.Holds(2, 60)).
		On("2026-10-01").Build())
	aaron.RecordWorkout(t, hewntest.Week1Day1().On("2026-10-03").Build())
	pullUp, chinUp := movementNamed(t, aaron, "Pull Up"), movementNamed(t, aaron, "Chin Up")

	// When they read Week 22 Day 1, whose first slot is the chin-up
	var read sessionRead
	aaron.Decode(t, "get_next_session", map[string]any{"session": map[string]any{"week": 22, "day": 1}}, &read)

	// Then its last performance says it was done in place of the pull-up, and why
	chins := read.Session.Slots[0]
	if chins.Movement.ID != chinUp.ID || len(chins.LastPerformances) != 1 {
		t.Fatalf("Week 22 Day 1 slot 1 = %+v", chins)
	}
	got := chins.LastPerformances[0]
	if got.WorkoutID != swapped.ID || got.Status != "swapped" || got.Prescribed == nil || got.Prescribed.ID != pullUp.ID ||
		got.Prescribed.Name != "Pull Up" || deref(got.Reason) != "equipment_busy" {
		t.Errorf("chin-up history = %+v (prescribed %+v, reason %s)", got, got.Prescribed, deref(got.Reason))
	}

	// When they read Week 1 Day 1
	aaron.Decode(t, "get_next_session", map[string]any{"session": map[string]any{"week": 1, "day": 1}}, &read)
	// Then the pull-up's history is the time it was done as written: nothing replaced, no reason
	if p := read.Session.Slots[0].LastPerformances; len(p) != 1 || p[0].Status != "done" || p[0].Prescribed != nil || p[0].Reason != nil {
		t.Errorf("pull-up history = %+v", p)
	}

	// When they ask for the chin-up's and the plank's progressions
	var prog progression
	aaron.Decode(t, "get_progression", map[string]any{"movement_id": chinUp.ID}, &prog)
	// Then the swap says the same there
	if p := prog.Performances; len(p) != 1 || p[0].Prescribed == nil || p[0].Prescribed.ID != pullUp.ID || deref(p[0].Reason) != "equipment_busy" {
		t.Errorf("chin-up progression = %+v", p)
	}
	// And the added plank says why it was added, and replaced nothing
	r := aaron.Decode(t, "get_progression", map[string]any{"name": "plank"}, &prog)
	if p := prog.Performances; len(p) != 1 || p[0].Status != "added" || p[0].Prescribed != nil || deref(p[0].Reason) != "preference" {
		t.Errorf("plank progression = %+v", p)
	}
	// And both fields are always there, null when they say nothing
	var raw struct {
		Performances []map[string]json.RawMessage `json:"performances"`
	}
	if err := json.Unmarshal(r.Structured, &raw); err != nil {
		t.Fatal(err)
	}
	if p := raw.Performances[0]; string(p["prescribed"]) != "null" || string(p["reason"]) != `"preference"` {
		t.Errorf("plank performance = %s", r.Structured)
	}
}

func TestA13_ARequestedCompletedSessionSaysSoAndHowOften(t *testing.T) {
	t.Parallel()
	// Given a user who did Week 1 Day 1 twice
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	aaron.RecordWorkout(t, hewntest.Week1Day1().On("2026-10-01").Build())
	aaron.RecordWorkout(t, hewntest.Week1Day1().On("2026-10-04").Build())

	// When they ask for it by ordinal
	var read sessionRead
	aaron.Decode(t, "get_next_session", map[string]any{"session": map[string]any{"ordinal": 1}}, &read)

	// Then it says it is completed, twice, and the position still says Day 2 is next
	if read.Status != "ok" || read.Session.Ordinal != 1 || !read.Session.Completed || read.Session.TimesCompleted != 2 {
		t.Errorf("status %q, session %d completed %v times %d", read.Status, read.Session.Ordinal, read.Session.Completed, read.Session.TimesCompleted)
	}
	if n := read.Position.Next; n == nil || n.Ordinal != 2 {
		t.Errorf("next = %+v", n)
	}
	// And without the parameter they get Day 2, not yet completed
	aaron.Decode(t, "get_next_session", nil, &read)
	if read.Session.Ordinal != 2 || read.Session.Completed || read.Session.TimesCompleted != 0 {
		t.Errorf("next session = %d completed %v", read.Session.Ordinal, read.Session.Completed)
	}
	// And a session the program lacks is not_found; a malformed ref is invalid
	if r := aaron.Call(t, "get_next_session", map[string]any{"session": map[string]any{"week": 31, "day": 1}}); !r.IsError ||
		!strings.HasPrefix(r.Text, "not_found: session: there is no Week 31 Day 1") {
		t.Errorf("Week 31 = %+v", r)
	}
	if r := aaron.Call(t, "get_next_session", map[string]any{"session": map[string]any{"ordinal": 1, "week": 1}}); !r.IsError ||
		!strings.HasPrefix(r.Text, "invalid_input: session:") {
		t.Errorf("both forms = %+v", r)
	}
}

func TestA14_TheSessionReadSaysNoActiveProgramThenProgramComplete(t *testing.T) {
	t.Parallel()
	// Given a user who has imported nothing
	aaron := hewntest.Start(t).User(t, "Aaron")

	// When they ask for the next session
	var read sessionRead
	aaron.Decode(t, "get_next_session", nil, &read)

	// Then the status says there is no program, and the profile and manual still come back
	if read.Status != "no_active_program" || read.Program != nil || read.Position != nil || read.Session != nil {
		t.Errorf("before import = %+v", read)
	}
	if read.Profile == nil || read.Manual == nil || read.Manual.Text == "" {
		t.Errorf("profile %+v, manual %+v", read.Profile, read.Manual)
	}
	// And a requested session is the same, not an error
	aaron.Decode(t, "get_next_session", map[string]any{"session": map[string]any{"ordinal": 1}}, &read)
	if read.Status != "no_active_program" || read.Session != nil {
		t.Errorf("requested before import = %+v", read)
	}

	// Given a one-session program, done
	aaron.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Week(1).Day(1, "").Slot("Pull Up", "3 × 5–8").Markdown()})
	aaron.RecordWorkout(t, hewntest.Workout().Session(1, 1).Done(1, hewntest.Sets(3, 6, 0)).Build())

	// When they ask for the next session
	aaron.Decode(t, "get_next_session", nil, &read)

	// Then the program is complete and no session is returned
	if read.Status != "program_complete" || read.Session != nil || read.Program == nil || read.Position == nil ||
		!read.Position.ProgramComplete || read.Position.Next != nil {
		t.Errorf("complete = %+v", read)
	}
	// But the done session can still be read by name
	aaron.Decode(t, "get_next_session", map[string]any{"session": map[string]any{"week": 1, "day": 1}}, &read)
	if read.Status != "ok" || read.Session == nil || !read.Session.Completed || len(read.Session.Slots[0].LastPerformances) != 1 {
		t.Errorf("requested in a complete program = %+v", read)
	}
}

func TestA20_TheSessionReadReturnsTheLatestBodyweight(t *testing.T) {
	t.Parallel()
	// Given a user who weighed in with two recaps, then backdated a third
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	aaron.RecordWorkout(t, hewntest.Week1Day1().Bodyweight(82.4).On("2026-10-01").Build())
	latest := aaron.RecordWorkout(t, hewntest.Week1Day2().Bodyweight(180, "lb").On("2026-10-03").Build())
	aaron.RecordWorkout(t, hewntest.Week1Day3().Bodyweight(83).On("2026-10-02").Build())

	// When they read the next session
	var read sessionRead
	aaron.Decode(t, "get_next_session", nil, &read)

	// Then the bodyweight is the one measured latest, in its own unit
	if b := read.Bodyweight; b == nil || b.Value != 180 || b.Unit != "lb" || b.MeasuredOn != "2026-10-03" {
		t.Errorf("bodyweight = %+v", read.Bodyweight)
	}
	// And once that workout is deleted, the next latest
	aaron.DeleteWorkout(t, latest.ID)
	aaron.Decode(t, "get_next_session", nil, &read)
	if b := read.Bodyweight; b == nil || b.Value != 83 || b.Unit != "kg" || b.MeasuredOn != "2026-10-02" {
		t.Errorf("after delete, bodyweight = %+v", read.Bodyweight)
	}
}

func TestA06_HistorySurvivesADifferentProgram(t *testing.T) {
	t.Parallel()
	// Given a user who did a pull-up session in a first program
	aaron := hewntest.Start(t).User(t, "Aaron")
	first := aaron.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Week(1).Day(1, "Pull").
		Slot("Pull Up", "3 × 5–8").Slot("Deadlift", "3 × 3–5").Markdown()})
	done := aaron.RecordWorkout(t, hewntest.Workout().Session(1, 1).Gym("City Gym").On("2026-09-20").
		Done(1, hewntest.Reps(10, 8, 7, 6)).Done(2, hewntest.Sets(3, 5, 140)).Build())

	// When they import a different program that also prescribes pull-ups
	second := aaron.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Week(1).Day(1, "Upper").
		Slot("Flat BB Bench Press", "3 × 5–8").Slot("Pull Up", "4 × 6–10").Markdown()})

	// Then the new program's session read shows the pull-ups from the first
	var read sessionRead
	aaron.Decode(t, "get_next_session", nil, &read)
	if read.Program.ID != second.ProgramID || read.Session.Ordinal != 1 {
		t.Fatalf("read = %+v", read)
	}
	if p := read.Session.Slots[0].LastPerformances; len(p) != 0 {
		t.Errorf("bench has history %+v", p)
	}
	p := read.Session.Slots[1].LastPerformances
	if len(p) != 1 {
		t.Fatalf("pull-up history = %+v", p)
	}
	if p[0].WorkoutID != done.ID || p[0].ProgramID == nil || *p[0].ProgramID != first.ProgramID || p[0].Gym != "City Gym" ||
		p[0].Session == nil || deref(p[0].Session.Title) != "Pull" {
		t.Errorf("pull-up history = %+v", p[0])
	}
	if diff := cmp.Diff([]float64{8, 7, 6}, values(p[0].Sets)); diff != "" {
		t.Errorf("reps (-want +got):\n%s", diff)
	}
	// And so does the movement's progression
	var prog struct {
		Total        int               `json:"total"`
		Performances []pastPerformance `json:"performances"`
	}
	aaron.Decode(t, "get_progression", map[string]any{"movement_id": read.Session.Slots[1].Movement.ID}, &prog)
	if prog.Total != 1 || prog.Performances[0].WorkoutID != done.ID || *prog.Performances[0].ProgramID != first.ProgramID {
		t.Errorf("progression = %+v", prog)
	}
}

func TestA12_TheSessionReadHasNoTargetOrSuggestion(t *testing.T) {
	t.Parallel()
	// Given a user with history on every slot of the next session
	aaron := hewntest.Start(t).User(t, "Aaron")
	aaron.ImportFixtureProgram(t)
	aaron.RecordWorkout(t, hewntest.Week1Day1().Bodyweight(82).Build())

	// When they read Week 2 Day 1, which repeats Week 1 Day 1
	r := aaron.Call(t, "get_next_session", map[string]any{"session": map[string]any{"week": 2, "day": 1}})
	var read sessionRead
	decode(t, r, &read)
	if len(read.Session.Slots[2].LastPerformances) != 1 {
		t.Fatalf("setup: bench history = %+v", read.Session.Slots[2].LastPerformances)
	}

	// Then no key anywhere in the output names a target, a suggestion or a recommendation
	if bad := adviceKeys(t, r.Structured); len(bad) > 0 {
		t.Errorf("advice-like keys: %v", bad)
	}
}

// adviceKeys lists every object key in doc that sounds like advice.
func adviceKeys(t *testing.T, doc json.RawMessage) []string {
	t.Helper()
	var v any
	if err := json.Unmarshal(doc, &v); err != nil {
		t.Fatal(err)
	}
	var bad []string
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, e := range v {
				for _, word := range []string{"target", "suggest", "recommend", "advice", "goal", "next_load"} {
					if strings.Contains(strings.ToLower(k), word) {
						bad = append(bad, k)
					}
				}
				walk(e)
			}
		case []any:
			for _, e := range v {
				walk(e)
			}
		}
	}
	walk(v)
	return bad
}

func TestA40_TheSessionReadCarriesTheManual(t *testing.T) {
	t.Parallel()
	// Given an enabled user
	aaron := hewntest.Start(t).User(t, "Aaron")

	// When they read a session
	var read sessionRead
	aaron.Decode(t, "get_next_session", nil, &read)

	// Then the manual comes with it, word for word, as the server instructions do
	if read.Manual == nil || read.Manual.Text != manualFile(t) || read.Manual.Text != aaron.Instructions() {
		t.Errorf("manual = %+v", read.Manual)
	}
}
