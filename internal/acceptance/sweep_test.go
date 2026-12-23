package acceptance

// The sweep: rules that hold for every tool, checked over the list the
// server actually serves, so a tool added later without a case here fails
// the build instead of slipping past.

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/thompson-ad/hewn/internal/hewntest"
)

const writeSentence = "Commits a write. preview_write takes the same name and arguments and returns the normalised record " +
	"and effects without writing, so the user can confirm first. The result echoes what was stored."

// servedTool is a tool as tools/list serves it.
type servedTool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Annotations struct {
		ReadOnlyHint   bool `json:"readOnlyHint"`
		IdempotentHint bool `json:"idempotentHint"`
	} `json:"annotations"`
	InputSchema  map[string]any `json:"inputSchema"`
	OutputSchema map[string]any `json:"outputSchema"`
}

func servedTools(t *testing.T, u *hewntest.User) map[string]servedTool {
	t.Helper()
	out := map[string]servedTool{}
	for _, raw := range u.Tools(t) {
		var tool servedTool
		if err := json.Unmarshal(raw, &tool); err != nil {
			t.Fatal(err)
		}
		out[tool.Name] = tool
	}
	return out
}

// writeTools are the tools preview_write can preview, from its schema.
func writeTools(t *testing.T, tools map[string]servedTool) []string {
	t.Helper()
	props, _ := tools["preview_write"].InputSchema["properties"].(map[string]any)
	tool, _ := props["tool"].(map[string]any)
	var names []string
	for _, v := range tool["enum"].([]any) {
		names = append(names, v.(string))
	}
	return names
}

// everything is a user with the reference program, two recorded workouts
// (the second with a bodyweight), and the ids a sweep needs.
type everything struct {
	user                            *hewntest.User
	program, workout, secondWorkout string
	pullUp, unlinked                string
}

func withEverything(t *testing.T, srv *hewntest.Server, name string) everything {
	t.Helper()
	u := srv.User(t, name)
	imp := u.ImportFixtureProgram(t)
	first := u.RecordWorkout(t, hewntest.Week1Day1().On("2026-10-01").Build())
	second := u.RecordWorkout(t, hewntest.Week1Day2().Bodyweight(82).On("2026-10-02").
		Added(hewntest.Movement().Create("Sled Push").RepUnit("reps").Laterality("bilateral"), "other", hewntest.Sets(2, 20, 100)).Build())
	return everything{user: u, program: imp.ProgramID, workout: first.ID, secondWorkout: second.ID,
		pullUp: movementNamed(t, u, "Pull Up").ID, unlinked: movementNamed(t, u, "Sled Push").ID}
}

// writeOrder is an order in which writeArgs can all be committed, one after
// another: the import, which replaces the program, comes last.
var writeOrder = []string{"update_workout", "link_movement", "update_profile", "skip_session", "record_workout", "delete_workout", "import_program"}

// writeArgs are arguments each write tool would accept for e's user.
func writeArgs(e everything) map[string]map[string]any {
	update := hewntest.Week1Day1().Done(3, hewntest.Reps(80, 8, 8, 7)).On("2026-10-01").Build()
	update["workout_id"] = e.workout
	return map[string]map[string]any{
		"import_program": {"markdown": hewntest.Program().Week(1).Day(1, "New").Slot("Pull Up", "3 × 5").Slot("Mystery Lift", "3 × 8").Markdown()},
		"skip_session":   {"session": map[string]any{"week": 1, "day": 3}, "reason": "travel"},
		"record_workout": hewntest.Week1Day3().Bodyweight(81).
			Added(hewntest.Movement().Create("Sled Pull").RepUnit("reps").Laterality("bilateral"), "other", hewntest.Sets(1, 20, 60)).Build(),
		"update_workout": update,
		"delete_workout": {"workout_id": e.secondWorkout},
		"link_movement":  {"movement_id": e.unlinked, "library_id": "barbell-floor-press"},
		"update_profile": {"mode": "append", "body": "Home gym: rack, barbell, dumbbells.", "units": "lb", "timezone": "Europe/London"},
	}
}

func TestA24_PreviewWritesNothingForEveryWriteTool(t *testing.T) {
	t.Parallel()
	// Given a user with a program, workouts, a bodyweight and an unlinked movement
	srv := hewntest.Start(t)
	e := withEverything(t, srv, "Aaron")
	tools := servedTools(t, e.user)
	args := writeArgs(e)
	if diff := cmp.Diff(slices.Sorted(maps.Keys(args)), writeTools(t, tools)); diff != "" {
		t.Fatalf("the sweep's write tools differ from preview_write's (-sweep +served):\n%s", diff)
	}

	for _, tool := range writeTools(t, tools) {
		// When they preview a write that would change something
		before := srv.RowCounts(t)
		res := e.user.Preview(t, tool, args[tool])

		// Then the preview succeeds, says what it would do, and no row anywhere changed
		var p struct {
			Mode    string   `json:"mode"`
			Tool    string   `json:"tool"`
			Effects []string `json:"effects"`
		}
		decode(t, res, &p)
		if p.Mode != "preview" || p.Tool != tool || len(p.Effects) == 0 {
			t.Errorf("%s: preview = %+v", tool, p)
		}
		if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
			t.Errorf("%s: preview_write changed row counts (-before +after):\n%s", tool, diff)
		}
	}

	// And each write, committed with the same arguments, succeeds; those that add or remove rows change the counts
	// (link, profile and update rewrite rows in place), so the previews above had something to not do
	for _, tool := range writeOrder {
		before := srv.RowCounts(t)
		var c struct {
			Mode string `json:"mode"`
		}
		decode(t, e.user.Call(t, tool, args[tool]), &c)
		if c.Mode != "committed" {
			t.Errorf("%s: mode %q", tool, c.Mode)
		}
		if !slices.Contains([]string{"link_movement", "update_profile", "update_workout"}, tool) && cmp.Equal(before, srv.RowCounts(t)) {
			t.Errorf("%s: the commit changed no row counts", tool)
		}
	}
}

func TestA37_AnotherUsersDataIsInvisibleToEveryTool(t *testing.T) {
	t.Parallel()
	// Given Aaron with a program, workouts and movements, and Bea, who has nothing
	srv := hewntest.Start(t)
	a := withEverything(t, srv, "Aaron")
	bea := srv.User(t, "Bea")
	notFound := func(tool string, args map[string]any, field string) {
		t.Helper()
		r := bea.Call(t, tool, args)
		if !r.IsError || !strings.HasPrefix(r.Text, "not_found: "+field+":") {
			t.Errorf("%s(%v) as Bea = %+v, want not_found on %s", tool, args, r, field)
		}
		if pr := bea.Preview(t, tool, args); tool != "get_workout" && tool != "get_progression" && (!pr.IsError || !strings.HasPrefix(pr.Text, "not_found: "+field+":")) {
			t.Errorf("preview %s(%v) as Bea = %+v, want not_found on %s", tool, args, pr, field)
		}
	}
	update := hewntest.Week1Day1().Build()
	update["workout_id"] = a.workout

	cases := map[string]func(){
		// By id, Aaron's things do not exist for Bea.
		"get_workout":    func() { notFound("get_workout", map[string]any{"workout_id": a.workout}, "workout_id") },
		"update_workout": func() { notFound("update_workout", update, "workout_id") },
		"delete_workout": func() { notFound("delete_workout", map[string]any{"workout_id": a.workout}, "workout_id") },
		"link_movement": func() {
			notFound("link_movement", map[string]any{"movement_id": a.pullUp, "library_id": nil}, "movement_id")
		},
		"get_progression": func() { notFound("get_progression", map[string]any{"movement_id": a.pullUp}, "movement_id") },
		"preview_write": func() {
			if r := bea.Preview(t, "delete_workout", map[string]any{"workout_id": a.workout}); !r.IsError || !strings.HasPrefix(r.Text, "not_found:") {
				t.Errorf("preview_write as Bea = %+v", r)
			}
		},
		// Without ids, Bea sees only her own (empty) world.
		"get_profile": func() {
			var p profileOut
			bea.Decode(t, "get_profile", nil, &p)
			if p.Body != "" || p.Units != "kg" {
				t.Errorf("Bea's profile = %+v", p)
			}
		},
		"get_program": func() {
			var v programView
			bea.Decode(t, "get_program", nil, &v)
			if v.Status != "no_active_program" || len(v.PreviousPrograms) != 0 {
				t.Errorf("Bea's program = %+v", v)
			}
		},
		"get_next_session": func() {
			var r sessionRead
			bea.Decode(t, "get_next_session", nil, &r)
			if r.Status != "no_active_program" || r.Bodyweight != nil {
				t.Errorf("Bea's session read = %+v", r)
			}
		},
		"list_recent_workouts": func() {
			var l struct {
				Total int `json:"total"`
			}
			bea.Decode(t, "list_recent_workouts", nil, &l)
			if l.Total != 0 {
				t.Errorf("Bea's recent workouts = %+v", l)
			}
		},
		"list_movements": func() {
			var l movementList
			bea.Decode(t, "list_movements", nil, &l)
			if l.Total != 0 || len(l.Movements) != 0 {
				t.Errorf("Bea's movements = %+v", l)
			}
		},
		"search_library": func() {
			var s librarySearch
			bea.Decode(t, "search_library", map[string]any{"query": "pull up"}, &s)
			for _, r := range s.Results {
				if len(r.UserMovements) != 0 {
					t.Errorf("Bea sees %s linked to %+v", r.ID, r.UserMovements)
				}
			}
		},
		"skip_session": func() {
			if r := bea.Call(t, "skip_session", map[string]any{"session": map[string]any{"ordinal": 3}}); !r.IsError || !strings.HasPrefix(r.Text, "no_active_program:") {
				t.Errorf("Bea skipping = %+v", r)
			}
		},
		"record_workout": func() {
			if r := bea.Call(t, "record_workout", hewntest.Week1Day3().Build()); !r.IsError || !strings.HasPrefix(r.Text, "no_active_program:") {
				t.Errorf("Bea recording = %+v", r)
			}
		},
		"import_program": func() {
			// Bea's import resolves against her own movements and the library, never Aaron's.
			var p importPreview
			decode(t, bea.Preview(t, "import_program", map[string]any{"markdown": hewntest.FixtureProgram(t)}), &p)
			if p.Record.Resolved.LibraryNew != 105 || p.Record.Resolved.Alias != 0 || p.Record.Replaces != nil {
				t.Errorf("Bea's import plan = %+v", p.Record)
			}
			bea.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Week(1).Day(1, "").Slot("Pull Up", "3 × 5").Markdown()})
			// And a recap of hers cannot name Aaron's movement
			r := bea.Call(t, "record_workout", hewntest.Workout().Session(1, 1).
				Swapped(1, hewntest.Movement().ID(a.unlinked), "preference", hewntest.Sets(1, 5, 0)).Build())
			if !r.IsError || !strings.HasPrefix(r.Text, "not_found: performances[0].movement.id:") {
				t.Errorf("Bea naming Aaron's movement = %+v", r)
			}
		},
		"update_profile": func() {
			bea.Call(t, "update_profile", map[string]any{"mode": "replace", "body": "Bea's gym"})
			var p profileOut
			a.user.Decode(t, "get_profile", nil, &p)
			if p.Body != "" {
				t.Errorf("Bea's update reached Aaron: %+v", p)
			}
		},
	}
	tools := servedTools(t, bea)
	if diff := cmp.Diff(slices.Sorted(maps.Keys(tools)), slices.Sorted(maps.Keys(cases))); diff != "" {
		t.Fatalf("the sweep's tools differ from the served ones (-served +sweep):\n%s", diff)
	}
	// Bea's own import comes last: until then she has nothing at all.
	for _, name := range slices.Sorted(maps.Keys(cases)) {
		if name != "import_program" {
			cases[name]()
		}
	}
	cases["import_program"]()

	// And Aaron's data is as it was
	var recent struct {
		Total int `json:"total"`
	}
	a.user.Decode(t, "list_recent_workouts", nil, &recent)
	if recent.Total != 2 {
		t.Errorf("Aaron's workouts = %d, want 2", recent.Total)
	}
}

func TestA40_EveryWriteToolCarriesTheWriteSentence(t *testing.T) {
	t.Parallel()
	// Given the tools a client sees
	aaron := hewntest.Start(t).User(t, "Aaron")
	tools := servedTools(t, aaron)

	// Then the seven write tools are exactly the ones preview_write lists, and every one ends with the WRITE sentence
	var writes []string
	for _, tool := range tools {
		if !tool.Annotations.ReadOnlyHint {
			writes = append(writes, tool.Name)
			if !strings.HasSuffix(tool.Description, " "+writeSentence) {
				t.Errorf("%s does not end with the WRITE sentence: %q", tool.Name, tool.Description)
			}
		} else if strings.Contains(tool.Description, "Commits a write") {
			t.Errorf("read tool %s carries the WRITE sentence", tool.Name)
		}
	}
	slices.Sort(writes)
	want := []string{"delete_workout", "import_program", "link_movement", "record_workout", "skip_session", "update_profile", "update_workout"}
	if diff := cmp.Diff(want, writes); diff != "" {
		t.Errorf("write tools (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(want, writeTools(t, tools)); diff != "" {
		t.Errorf("preview_write's tools (-want +got):\n%s", diff)
	}
	if len(tools) != 16 {
		t.Errorf("%d tools, want 16", len(tools))
	}
}

func TestA41_EveryToolsTextIsItsStructuredContent(t *testing.T) {
	t.Parallel()
	// Given a user with everything, and a successful call of every tool
	srv := hewntest.Start(t)
	e := withEverything(t, srv, "Aaron")
	reads := map[string]map[string]any{
		"get_profile":          nil,
		"get_program":          {"week": 1, "include_source_document": true},
		"get_next_session":     {"history": 5},
		"get_workout":          {"workout_id": e.workout},
		"list_recent_workouts": nil,
		"get_progression":      {"family": "pull_up"},
		"list_movements":       nil,
		"search_library":       {"query": "split squat"},
		"preview_write":        {"tool": "skip_session", "arguments": map[string]any{"session": map[string]any{"ordinal": 3}}},
	}
	calls := maps.Clone(reads)
	maps.Copy(calls, writeArgs(e))
	tools := servedTools(t, e.user)
	if diff := cmp.Diff(slices.Sorted(maps.Keys(tools)), slices.Sorted(maps.Keys(calls))); diff != "" {
		t.Fatalf("the sweep's tools differ from the served ones (-served +sweep):\n%s", diff)
	}

	// (reads first, then the writes in an order that lets each succeed)
	for _, name := range append(slices.Sorted(maps.Keys(reads)), writeOrder...) {
		// When it is called
		res := e.user.Call(t, name, calls[name])
		if res.IsError {
			t.Errorf("%s: %s", name, res.Text)
			continue
		}
		// Then content[0].text decodes to exactly the structured content (which passed the output schema)
		var fromText, structured any
		if err := json.Unmarshal([]byte(res.Text), &fromText); err != nil {
			t.Errorf("%s: content[0].text is not JSON: %v", name, err)
			continue
		}
		if err := json.Unmarshal(res.Structured, &structured); err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(structured, fromText); diff != "" {
			t.Errorf("%s: text and structuredContent differ (-structured +text):\n%s", name, diff)
		}
	}
}

func TestA12_NoReadReturnsATargetOrASuggestion(t *testing.T) {
	t.Parallel()
	// Given a user with history
	srv := hewntest.Start(t)
	e := withEverything(t, srv, "Aaron")
	tools := servedTools(t, e.user)

	// Then no tool's output schema has a field that sounds like advice
	for name, tool := range tools {
		b, err := json.Marshal(tool.OutputSchema)
		if err != nil {
			t.Fatal(err)
		}
		if bad := adviceKeys(t, propertyNames(t, b)); len(bad) > 0 {
			t.Errorf("%s output schema has advice-like fields: %v", name, bad)
		}
	}
	// And no read, made with history in place, returns one
	for _, call := range []struct {
		tool string
		args map[string]any
	}{
		{"get_next_session", map[string]any{"session": map[string]any{"week": 2, "day": 1}, "history": 5}},
		{"get_progression", map[string]any{"movement_id": e.pullUp}},
		{"get_program", map[string]any{"week": 2}},
		{"get_workout", map[string]any{"workout_id": e.workout}},
		{"list_recent_workouts", nil},
		{"list_movements", nil},
		{"search_library", map[string]any{"family": "pull_up"}},
		{"get_profile", nil},
	} {
		r := e.user.Call(t, call.tool, call.args)
		if r.IsError {
			t.Fatalf("%s: %s", call.tool, r.Text)
		}
		if bad := adviceKeys(t, r.Structured); len(bad) > 0 {
			t.Errorf("%s returned advice-like keys: %v", call.tool, bad)
		}
	}
}

// propertyNames turns a JSON schema into an object whose keys are every
// property name in it, at any depth, so adviceKeys can read them.
func propertyNames(t *testing.T, schema []byte) json.RawMessage {
	t.Helper()
	var s any
	if err := json.Unmarshal(schema, &s); err != nil {
		t.Fatal(err)
	}
	names := map[string]any{}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if props, ok := v["properties"].(map[string]any); ok {
				for k := range props {
					names[k] = true
				}
			}
			for _, e := range v {
				walk(e)
			}
		case []any:
			for _, e := range v {
				walk(e)
			}
		}
	}
	walk(s)
	b, err := json.Marshal(names)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestA46_EveryToolNamesAnUnknownFieldAndTheFieldsItHas(t *testing.T) {
	t.Parallel()
	// Given an enabled user
	aaron := hewntest.Start(t).User(t, "Aaron")
	tools := servedTools(t, aaron)
	writes := writeTools(t, tools)

	for name, tool := range tools {
		// When they call the tool with a field it does not have
		args := map[string]any{"colour": "red"}
		res := aaron.Call(t, name, args)

		// Then it is invalid_input on that field, naming the tool and every field it does have, and a write says nothing was changed
		props, _ := tool.InputSchema["properties"].(map[string]any)
		want := "invalid_input: colour: is not a field of " + name
		if slices.Contains(writes, name) {
			want += ". " + nothingChanged
		}
		if !res.IsError || !strings.HasPrefix(res.Text, want+" Next: ") ||
			!containsAll(res.Text, slices.Collect(maps.Keys(props))...) {
			t.Errorf("%s: %+v, want invalid_input on colour listing %v", name, res, slices.Sorted(maps.Keys(props)))
		}
		// And previewing a write with the same arguments says the same
		if slices.Contains(writes, name) {
			if pr := aaron.Preview(t, name, args); !pr.IsError || pr.Text != res.Text {
				t.Errorf("%s: preview_write = %+v\nwant the direct call's %q", name, pr, res.Text)
			}
		}
	}
}

// nothingChanged is the sentence every write's error carries (design §7.2).
const nothingChanged = "Nothing was changed."

// saysNothingChanged reports whether an error says nothing was changed once,
// as the last sentence of its message, before any Next: hint.
func saysNothingChanged(text string) bool {
	message, _, _ := strings.Cut(text, " Next: ")
	return strings.Count(text, nothingChanged) == 1 && strings.HasSuffix(message, ". "+nothingChanged)
}

func TestA57_EveryWriteToolsErrorSaysNothingWasChanged(t *testing.T) {
	t.Parallel()
	// Given a user with a program, workouts, a bodyweight and an unlinked movement
	srv := hewntest.Start(t)
	e := withEverything(t, srv, "Aaron")
	tools := servedTools(t, e.user)
	good := writeArgs(e)
	// refused are arguments each write's schema accepts and its rules refuse
	future := maps.Clone(good["update_workout"])
	future["performed_on"] = "2999-01-01"
	refused := map[string]map[string]any{
		"import_program": {"markdown": hewntest.Program().Week(1).Day(1, "New").Slot("Pull Up", "lots").Markdown()},
		"skip_session":   {"session": map[string]any{"ordinal": 999}},
		"record_workout": hewntest.Week1Day3().On("2999-01-01").Build(),
		"update_workout": future,
		"delete_workout": {"workout_id": e.program},
		"link_movement":  {"movement_id": e.unlinked, "library_id": "no-such-entry"},
		"update_profile": {"mode": "replace"},
	}
	if diff := cmp.Diff(slices.Sorted(maps.Keys(refused)), writeTools(t, tools)); diff != "" {
		t.Fatalf("the sweep's write tools differ from preview_write's (-sweep +served):\n%s", diff)
	}

	for _, tool := range writeTools(t, tools) {
		unknownField := maps.Clone(good[tool])
		unknownField["colour"] = "red"
		for by, args := range map[string]map[string]any{"its schema": unknownField, "its rules": refused[tool]} {
			// When they call it with arguments that its schema, or its rules, refuse
			before := srv.RowCounts(t)
			res := e.user.Call(t, tool, args)

			// Then the error says nothing was changed, once, as the last sentence of its message
			if !res.IsError || !saysNothingChanged(res.Text) {
				t.Errorf("%s, refused by %s: %+v\nwant %q once, ending the message", tool, by, res, nothingChanged)
			}
			// And its _meta says so too, and that the same call would only be refused again (A74)
			if m := errorMeta(t, res); m["changed"] != false || m["retryable"] != false {
				t.Errorf("%s, refused by %s: _meta[me.hewn/error] = %v, want changed and retryable false", tool, by, m)
			}
			// And it says what to do next (A75)
			if !strings.Contains(res.Text, " Next: ") {
				t.Errorf("%s, refused by %s: %q has no Next: hint", tool, by, res.Text)
			}
			// And it is true: no row changed
			if diff := cmp.Diff(before, srv.RowCounts(t)); diff != "" {
				t.Errorf("%s, refused by %s: row counts changed (-before +after):\n%s", tool, by, diff)
			}
			// And previewing it with the same arguments says the same
			if pr := e.user.Preview(t, tool, args); !pr.IsError || pr.Text != res.Text {
				t.Errorf("%s, refused by %s: preview_write = %+v\nwant the direct call's %q", tool, by, pr, res.Text)
			}
		}
	}

	// And a read's error, or preview_write's refusal of its own arguments, does not say it: neither was a write
	for name, res := range map[string]hewntest.Result{
		"get_workout":   e.user.Call(t, "get_workout", map[string]any{"workout_id": e.program}),
		"preview_write": e.user.Call(t, "preview_write", map[string]any{"tool": "get_workout", "arguments": map[string]any{}}),
	} {
		if !res.IsError || strings.Contains(res.Text, nothingChanged) {
			t.Errorf("%s: %+v, want an error without %q", name, res, nothingChanged)
		}
		// And its _meta doesn't say whether anything changed
		if m := errorMeta(t, res); m == nil || m["changed"] != nil {
			t.Errorf("%s: _meta[me.hewn/error] = %v, want one without changed", name, m)
		}
	}
}

// bookkeeping is what a repeated correction changes besides the record: when
// it was last corrected, and its performances' ids, which no tool takes.
var bookkeeping = regexp.MustCompile(`"updated_at":"[^"]*"|prf_[0-9a-z]{26}`)

// readEverything is everything e's user can read that a write could change.
func readEverything(t *testing.T, srv *hewntest.Server, e everything) map[string]any {
	t.Helper()
	out := map[string]any{"rows": srv.RowCounts(t)}
	for name, args := range map[string]map[string]any{
		"get_program":          nil,
		"get_profile":          nil,
		"list_movements":       nil,
		"list_recent_workouts": nil,
		"get_workout":          {"workout_id": e.workout},
	} {
		out[name] = bookkeeping.ReplaceAllString(e.user.Call(t, name, args).Text, "…")
	}
	return out
}

func TestA58_TheWritesThatSayTheyAreIdempotentAreSafeToRepeat(t *testing.T) {
	t.Parallel()
	// Given a user with a program, workouts, a bodyweight and an unlinked movement
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now))
	e := withEverything(t, srv, "Aaron")
	tools := servedTools(t, e.user)
	args := writeArgs(e)
	// A recap that creates no movement, whose name its repeat would find taken
	args["record_workout"] = hewntest.Week1Day3().Bodyweight(81).Build()

	// Then exactly update_workout, delete_workout and link_movement say they are idempotent
	idempotent := []string{"delete_workout", "link_movement", "update_workout"}
	var says []string
	for _, tool := range writeTools(t, tools) {
		if tools[tool].Annotations.IdempotentHint {
			says = append(says, tool)
		}
	}
	if diff := cmp.Diff(idempotent, says); diff != "" {
		t.Errorf("write tools with idempotentHint (-want +served):\n%s", diff)
	}

	for _, tool := range writeOrder {
		// When a write is committed, and then sent again with the same arguments, as a client re-sends a request whose answer it lost
		if res := e.user.Call(t, tool, args[tool]); res.IsError {
			t.Fatalf("%s: %s", tool, res.Text)
		}
		before := readEverything(t, srv, e)
		clk.advance(time.Minute)
		again := e.user.Call(t, tool, args[tool])
		diff := cmp.Diff(before, readEverything(t, srv, e))

		// Then an idempotent write's repeat changed nothing further (a correction's bookkeeping aside)
		if slices.Contains(idempotent, tool) && diff != "" {
			t.Errorf("%s: the repeat changed what the user reads (-first +repeat):\n%s", tool, diff)
		}
		// And the other writes' repeats wrote again (skip_session's only in a rotation, below)
		if !slices.Contains(idempotent, tool) && tool != "skip_session" && diff == "" {
			t.Errorf("%s: the repeat changed nothing: %+v", tool, again)
		}
		// And a repeated delete says the workout may already be deleted
		if tool == "delete_workout" && (!again.IsError ||
			!strings.HasPrefix(again.Text, "not_found: workout_id: you have no workout with that id; it may have been deleted. "+nothingChanged)) {
			t.Errorf("the repeated delete = %+v", again)
		}
	}

	// And skip_session does not say it, because in a rotation a repeat skips again: given a one-day rotation,
	// the skip that finished pass 1, sent again, skips the session in pass 2 too
	bea := srv.User(t, "Bea")
	bea.ImportProgram(t, map[string]any{"markdown": hewntest.Program().Day(1, "Push").Slot("Flat BB Bench Press", "3 × 7–8").Markdown()})
	skip := map[string]any{"session": map[string]any{"ordinal": 1}}
	var first, repeat skipCommitted
	decode(t, bea.Call(t, "skip_session", skip), &first)
	decode(t, bea.Call(t, "skip_session", skip), &repeat)
	if at(t, first.Position) != (rotationAt{Next: 1, Pass: 2}) || at(t, repeat.Position) != (rotationAt{Next: 1, Pass: 3}) {
		t.Errorf("after the skip: %+v; after its repeat: %+v", first.Position, repeat.Position)
	}
}

// replays is the warning a write sent again with its idempotency key carries.
func replays(at, key string) string {
	return "this replays the result of the call made at " + at + " with idempotency_key " + key + "; nothing new was changed"
}

// previewKey is the idempotency_key a preview returned.
func previewKey(t *testing.T, res hewntest.Result) string {
	t.Helper()
	var pre struct {
		IdempotencyKey string `json:"idempotency_key"`
	}
	decode(t, res, &pre)
	return pre.IdempotencyKey
}

func TestA76_EveryWriteSentAgainWithItsKeyReplaysItsResult(t *testing.T) {
	t.Parallel()
	// Given a user with a program, workouts, a bodyweight and an unlinked movement, at 18:00
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now))
	e := withEverything(t, srv, "Aaron")
	tools := servedTools(t, e.user)
	args := writeArgs(e)
	if diff := cmp.Diff(slices.Sorted(slices.Values(writeOrder)), writeTools(t, tools)); diff != "" {
		t.Fatalf("the sweep's write tools differ from preview_write's (-sweep +served):\n%s", diff)
	}

	ik := regexp.MustCompile(`^ik_[0-9a-z]{26}$`)
	keys := map[string]bool{}
	for _, tool := range writeOrder {
		// When a write is previewed, the preview returns a fresh key, and previewing it again with the key added returns another
		key := previewKey(t, e.user.Preview(t, tool, args[tool]))
		keyed := maps.Clone(args[tool])
		keyed["idempotency_key"] = key
		again := previewKey(t, e.user.Preview(t, tool, keyed))
		for _, k := range []string{key, again} {
			if !ik.MatchString(k) || keys[k] {
				t.Errorf("%s: preview key %q, want a fresh ik_ and 26 characters (seen %v)", tool, k, keys)
			}
			keys[k] = true
		}

		// And the write is committed with the first preview's key
		first := e.user.Call(t, tool, keyed)
		if first.IsError {
			t.Fatalf("%s: %s", tool, first.Text)
		}
		before := readEverything(t, srv, e)
		at := clk.now().Format(time.RFC3339)
		clk.advance(time.Minute)

		// And sent again with the same key and arguments, as a client re-sends a request whose answer it lost
		replay := e.user.Call(t, tool, keyed)

		// Then nothing a user reads changed, and no row was added
		if diff := cmp.Diff(before, readEverything(t, srv, e)); diff != "" {
			t.Errorf("%s: the replay changed what the user reads (-first +replay):\n%s", tool, diff)
		}
		// And the replay is the first call's result, with a warning that says so
		var want, got map[string]any
		decode(t, first, &want)
		decode(t, replay, &got)
		want["warnings"] = append(want["warnings"].([]any), replays(at, key))
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("%s: the replay's result (-first with the warning +replay):\n%s", tool, diff)
		}
	}
}

func TestA84_EveryWritesCommitEchoesItsPreview(t *testing.T) {
	t.Parallel()
	// Given a user with a program, workouts, a bodyweight and an unlinked movement
	clk := &clock{t: time.Date(2026, 10, 12, 18, 0, 0, 0, time.UTC)}
	srv := hewntest.Start(t, hewntest.WithClock(clk.now))
	e := withEverything(t, srv, "Aaron")
	args := writeArgs(e)
	if diff := cmp.Diff(slices.Sorted(slices.Values(writeOrder)), writeTools(t, servedTools(t, e.user))); diff != "" {
		t.Fatalf("the sweep's write tools differ from preview_write's (-sweep +served):\n%s", diff)
	}

	type result struct {
		Record   map[string]any `json:"record"`
		Effects  []string       `json:"effects"`
		Warnings []string       `json:"warnings"`
	}
	for _, tool := range writeOrder {
		// When a write is previewed, and then committed with the same arguments
		var previewed, committed result
		decode(t, e.user.Preview(t, tool, args[tool]), &previewed)
		decode(t, e.user.Call(t, tool, args[tool]), &committed)

		// Then the commit's effects and warnings are the preview's
		if diff := cmp.Diff(previewed.Effects, committed.Effects); diff != "" {
			t.Errorf("%s: effects (-preview +commit):\n%s", tool, diff)
		}
		if diff := cmp.Diff(previewed.Warnings, committed.Warnings); diff != "" {
			t.Errorf("%s: warnings (-preview +commit):\n%s", tool, diff)
		}
		// And its record has everything the preview's has, and may have more
		if len(previewed.Record) == 0 {
			t.Errorf("%s: the preview has no record", tool)
		}
		for _, d := range notEchoed("record", previewed.Record, committed.Record) {
			t.Errorf("%s: %s", tool, d)
		}
	}
}

// notEchoed lists where a commit's value lacks or changes what the preview's
// has, at any depth: fields only the commit has are fine, and so are the ids
// and times that only storing gives.
func notEchoed(path string, previewed, committed any) []string {
	var diffs []string
	switch p := previewed.(type) {
	case map[string]any:
		c, ok := committed.(map[string]any)
		if !ok {
			break
		}
		for _, k := range slices.Sorted(maps.Keys(p)) {
			if k == "id" || k == "created_at" || k == "updated_at" {
				continue
			}
			if v, ok := c[k]; ok {
				diffs = append(diffs, notEchoed(path+"."+k, p[k], v)...)
			} else {
				diffs = append(diffs, fmt.Sprintf("%s.%s is %v in the preview and absent from the commit", path, k, p[k]))
			}
		}
		return diffs
	case []any:
		c, ok := committed.([]any)
		if !ok || len(c) != len(p) {
			break
		}
		for i := range p {
			diffs = append(diffs, notEchoed(fmt.Sprintf("%s[%d]", path, i), p[i], c[i])...)
		}
		return diffs
	}
	if !cmp.Equal(previewed, committed) {
		diffs = append(diffs, fmt.Sprintf("%s is %v in the preview and %v in the commit", path, previewed, committed))
	}
	return diffs
}
